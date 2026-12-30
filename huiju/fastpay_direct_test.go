package huiju

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// fastpayTestServer 起一个模拟汇聚网关:验商户请求签名、解 sec_key、AES 解敏感字段,回平台签名响应。
// 返回 (server, client, captured-ptr)。capturedCard/Mobile/Name 为 AES 解出的明文(验加密链路)。
func fastpayTestServer(t *testing.T) (*httptest.Server, *FastpayClient, *struct {
	Path, Method, Card, Mobile, Name string
	SignOK                           bool
}) {
	t.Helper()
	merchantKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("商户密钥: %v", err)
	}
	platformKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("平台密钥: %v", err)
	}
	cap := &struct {
		Path, Method, Card, Mobile, Name string
		SignOK                           bool
	}{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cap.Path = r.URL.Path
		body, _ := io.ReadAll(r.Body)
		var m map[string]string
		_ = json.Unmarshal(body, &m)
		cap.Method = m["method"]
		f := map[string]string{}
		for k, v := range m {
			f[k] = v
		}
		cap.SignOK = RsaVerifyMD5(FastpaySignString(f), m["sign"], &merchantKey.PublicKey)
		var data map[string]string
		_ = json.Unmarshal([]byte(m["data"]), &data)
		if m["sec_key"] != "" { // 有敏感字段:解 sec_key → AES 解卡信息
			if aesKey, e := RsaDecryptPKCS1(m["sec_key"], platformKey); e == nil {
				cap.Card, _ = AesECBDecrypt(data["bank_card_no"], aesKey)
				cap.Mobile, _ = AesECBDecrypt(data["mobile_no"], aesKey)
				cap.Name, _ = AesECBDecrypt(data["payer_name"], aesKey)
			}
		}
		receipt := `{"mch_order_no":"ORD1","order_status":"P1000","jp_order_no":"JP1"}`
		switch m["method"] {
		case "fastPay.direct.paySms":
			receipt = `{"mch_order_no":"ORD1","order_status":"P1000","jp_order_no":"JP1","order_amount":"0.10","order_desc":"教材"}`
		case "fastPay.query":
			receipt = `{"mch_order_no":"ORD1","order_status":"P1000","jp_order_no":"JP1","order_amount":"0.10","order_desc":"教材","bank_trx_no":"B1","org_mch_req_time":"2026-06-27 10:00:00","pay_success_time":"2026-06-27 10:01:00"}`
		case "netPay.query":
			receipt = `{"mch_order_no":"ORD1","order_status":"P1000","jp_order_no":"JP1","order_amount":"1.00","order_desc":"网银测试","bank_trx_no":"B1","bank_code":"ICBC","product_type":"NET_B2C","org_mch_req_time":"2026-06-27 10:00:00","pay_success_time":"2026-06-27 10:01:00"}`
		}
		respFields := map[string]string{
			"resp_code": "SUCCESS", "biz_code": "JS000000", "biz_msg": "成功",
			"data":     receipt,
			"rand_str": "RR", "sign_type": "2", "mch_no": m["mch_no"],
		}
		sign, _ := RsaSignMD5(FastpaySignString(respFields), platformKey)
		rm := map[string]string{}
		for k, v := range respFields {
			rm[k] = v
		}
		rm["sign"] = sign
		out, _ := json.Marshal(rm)
		_, _ = w.Write(out)
	}))
	c := &FastpayClient{
		MchNo: "FIXTURE_MERCHANT_C", priv: merchantKey, platformPub: &platformKey.PublicKey,
		baseURL: srv.URL, httpClient: srv.Client(),
	}
	return srv, c, cap
}

// TestDirectPaySmsEndToEnd 快捷直接短信接口端到端:加签→sec_key→AES 收卡 全链路,服务端能验签+解出卡号明文。
func TestDirectPaySmsEndToEnd(t *testing.T) {
	srv, c, cap := fastpayTestServer(t)
	defer srv.Close()

	resp, err := c.DirectPaySms(DirectPaySmsReq{
		OrderNo: "ORD1", Amount: "0.10", ReqTime: "2026-06-27 10:00:00", OrderDesc: "教材",
		CallbackURL: "https://callback.fixture.invalid/pay", PayerName: "张三", IDType: "1", IDNo: "FIXTURE_ID",
		BankCardNo: "FIXTURE_CARD_A", MobileNo: "FIXTURE_PHONE",
	})
	if err != nil {
		t.Fatalf("DirectPaySms: %v", err)
	}
	if cap.Path != "/fastpay" || cap.Method != MethodDirectPaySms {
		t.Fatalf("path=%s method=%s", cap.Path, cap.Method)
	}
	if !cap.SignOK {
		t.Fatal("服务端应能验过商户请求签名")
	}
	if cap.Card != "FIXTURE_CARD_A" || cap.Mobile != "FIXTURE_PHONE" || cap.Name != "张三" {
		t.Fatalf("敏感字段 AES 解密不符: card=%s mobile=%s name=%s", cap.Card, cap.Mobile, cap.Name)
	}
	if !resp.AcceptOK() || resp.Data["order_status"] != "P1000" {
		t.Fatalf("响应解析不符: %+v", resp)
	}
}

// TestDirectSmsPayAndQueryNoSecKey 短信支付确认/订单查询:无敏感字段、不应带 sec_key,签名仍自洽。
func TestDirectSmsPayAndQueryNoSecKey(t *testing.T) {
	srv, c, cap := fastpayTestServer(t)
	defer srv.Close()

	if _, err := c.DirectSmsPay(DirectSmsPayReq{OrderNo: "ORD1", ReqTime: "2026-06-27 10:00:00", SmsCode: "123456"}); err != nil {
		t.Fatalf("DirectSmsPay: %v", err)
	}
	if cap.Method != MethodDirectSmsPay || !cap.SignOK {
		t.Fatalf("smsPay method=%s signOK=%v", cap.Method, cap.SignOK)
	}

	if _, err := c.Query(FastpayQueryReq{OrderNo: "ORD1", OrgReqTime: "2026-06-27 10:00:00"}); err != nil {
		t.Fatalf("Query: %v", err)
	}
	if cap.Path != "/query" || cap.Method != MethodFastpayQuery || !cap.SignOK {
		t.Fatalf("query path=%s method=%s signOK=%v", cap.Path, cap.Method, cap.SignOK)
	}
}
