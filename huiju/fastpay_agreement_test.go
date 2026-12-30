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

type agreementCap struct {
	Method, Path string
	FaceTrxNo    string
	SignOK       bool
	Dec          map[string]string // AES 解出的敏感字段明文
}

// agreementTestServer 模拟汇聚网关:验商户签名、解 sec_key、AES 解所有已知敏感字段,回平台签名响应。
func agreementTestServer(t *testing.T) (*httptest.Server, *FastpayClient, *agreementCap) {
	t.Helper()
	mk, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("商户密钥: %v", err)
	}
	pk, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("平台密钥: %v", err)
	}
	cap := &agreementCap{Dec: map[string]string{}}
	sensitive := []string{"payer_name", "id_no", "bank_card_no", "mobile_no", "sign_no", "expire_date", "cvv"}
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
		cap.SignOK = RsaVerifyMD5(FastpaySignString(f), m["sign"], &mk.PublicKey)
		var data map[string]string
		_ = json.Unmarshal([]byte(m["data"]), &data)
		cap.FaceTrxNo = data["face_trx_no"]
		if m["sec_key"] != "" {
			if aesKey, e := RsaDecryptPKCS1(m["sec_key"], pk); e == nil {
				for _, k := range sensitive {
					if data[k] != "" {
						if pt, e2 := AesECBDecrypt(data[k], aesKey); e2 == nil {
							cap.Dec[k] = pt
						}
					}
				}
			}
		}
		var receipt string
		switch m["method"] {
		case "fastPay.agreement.signSms":
			receipt = `{"mch_order_no":"O1","jp_order_no":"JP1","order_status":"P1000"}`
		case "fastPay.agreement.smsSign":
			receipt = `{"mch_order_no":"O1","jp_order_no":"JP1","order_status":"P1000","sign_no":"SN123"}`
		case "fastPay.agreement.qrySign":
			receipt = `{"mch_order_no":"O1","jp_order_no":"JP1","create_time":"2026-06-27 10:00:00","op_type":"01","status":"02","sign_no":"SN123"}`
		case "fastPay.agreement.gwSign":
			receipt = `{"mch_order_no":"O2","jp_order_no":"JP2","redirect_url":"https://bank.invalid/sign"}`
		case "fastPay.agreement.pay", "fastPay.agreement.paySms":
			receipt = `{"mch_order_no":"O3","jp_order_no":"JP3","order_amount":"0.10","order_desc":"教程","order_status":"P1000"}`
		case "fastPay.agreement.smsPay":
			receipt = `{"mch_order_no":"O3","jp_order_no":"JP3","order_status":"P3000"}`
		case "fastPay.agreement.unSign":
			receipt = `{"mch_order_no":"O4","jp_order_no":"JP4","order_status":"P1000"}`
		default:
			t.Error("unexpected agreement operation")
		}
		respFields := map[string]string{
			"resp_code": "SUCCESS", "biz_code": "JS000000", "biz_msg": "成功",
			"data":     receipt,
			"rand_str": "RR", "sign_type": "2", "mch_no": m["mch_no"],
		}
		sign, _ := RsaSignMD5(FastpaySignString(respFields), pk)
		rm := map[string]string{}
		for k, v := range respFields {
			rm[k] = v
		}
		rm["sign"] = sign
		out, _ := json.Marshal(rm)
		_, _ = w.Write(out)
	}))
	c := &FastpayClient{MchNo: "FIXTURE_MERCHANT_D", priv: mk, platformPub: &pk.PublicKey, baseURL: srv.URL, httpClient: srv.Client()}
	return srv, c, cap
}

// TestAgreementSignAndGw 协议签约收卡 + 网关签约:敏感字段 AES 加密,服务端验签并解出明文。
func TestAgreementSignAndGw(t *testing.T) {
	srv, c, cap := agreementTestServer(t)
	defer srv.Close()

	if _, err := c.AgreementSignSms(AgreementSignSmsReq{
		OrderNo: "O1", Amount: "0.10", ReqTime: "2026-06-27 10:00:00", FaceTrxNo: "face-sign",
		PayerName: "李四", IDType: "1", IDNo: "110101", BankCardNo: "FIXTURE_CARD_A", MobileNo: "FIXTURE_PHONE",
	}); err != nil {
		t.Fatalf("SignSms: %v", err)
	}
	if cap.Method != MethodAgreementSignSms || !cap.SignOK || cap.FaceTrxNo != "face-sign" {
		t.Fatalf("signSms method=%s sign=%v", cap.Method, cap.SignOK)
	}
	if cap.Dec["bank_card_no"] != "FIXTURE_CARD_A" || cap.Dec["payer_name"] != "李四" || cap.Dec["mobile_no"] != "FIXTURE_PHONE" {
		t.Fatalf("signSms 敏感解密不符: %+v", cap.Dec)
	}

	cap.Dec = map[string]string{}
	if _, err := c.AgreementGwSign(AgreementGwSignReq{
		OrderNo: "O2", PayerName: "王五", IDType: "1", IDNo: "ID9", BankCardType: "1", BankCode: "CMBC", ReturnURL: "https://return.fixture.invalid/",
	}); err != nil {
		t.Fatalf("GwSign: %v", err)
	}
	if cap.Method != MethodAgreementGwSign || !cap.SignOK {
		t.Fatalf("gwSign method=%s sign=%v", cap.Method, cap.SignOK)
	}
	if cap.Dec["payer_name"] != "王五" || cap.Dec["id_no"] != "ID9" || cap.Dec["bank_card_no"] != "" {
		t.Fatalf("gwSign 应只加密 name/id、不收卡: %+v", cap.Dec)
	}
}

// TestAgreementPayUnsignAndQueries 无短/有短支付(sign_no AES)+解约 + 无 sec_key 的确认/查询,覆盖全 8 方法。
func TestAgreementPayUnsignAndQueries(t *testing.T) {
	srv, c, cap := agreementTestServer(t)
	defer srv.Close()

	payReq := AgreementPayReq{OrderNo: "O3", Amount: "0.10", ReqTime: "2026-06-27 10:00:00", OrderDesc: "教程", CallbackURL: "https://callback.fixture.invalid/pay", SignNo: "SN-bind-1"}
	if _, err := c.AgreementPay(payReq); err != nil {
		t.Fatalf("Pay: %v", err)
	}
	if cap.Method != MethodAgreementPay || !cap.SignOK || cap.Dec["sign_no"] != "SN-bind-1" {
		t.Fatalf("无短支付 method=%s sign=%v dec=%+v", cap.Method, cap.SignOK, cap.Dec)
	}

	payReq.FaceTrxNo = "face-payment"
	if _, err := c.AgreementPaySms(payReq); err != nil {
		t.Fatalf("PaySms: %v", err)
	}
	if cap.Method != MethodAgreementPaySms || !cap.SignOK || cap.FaceTrxNo != "face-payment" {
		t.Fatalf("有短发短信 method=%s", cap.Method)
	}

	cap.Dec = map[string]string{}
	if _, err := c.AgreementUnSign(AgreementUnSignReq{OrderNo: "O4", ReqTime: "2026-06-27 10:00:00", SignNo: "SN-bind-1"}); err != nil {
		t.Fatalf("UnSign: %v", err)
	}
	if cap.Method != MethodAgreementUnSign || cap.Dec["sign_no"] != "SN-bind-1" {
		t.Fatalf("解约 method=%s dec=%+v", cap.Method, cap.Dec)
	}

	// 无 sec_key 的确认/查询类:签名自洽、method/path 正确
	for _, tc := range []struct {
		call   func() (*FastpayResp, error)
		method string
	}{
		{func() (*FastpayResp, error) { return c.AgreementSmsSign("O1", "123456") }, MethodAgreementSmsSign},
		{func() (*FastpayResp, error) { return c.AgreementSmsPay("", "O3", "2026-06-27 10:00:00", "654321") }, MethodAgreementSmsPay},
		{func() (*FastpayResp, error) { return c.AgreementQuerySign("O1") }, MethodAgreementQrySign},
	} {
		if _, err := tc.call(); err != nil {
			t.Fatalf("%s: %v", tc.method, err)
		}
		if cap.Method != tc.method || !cap.SignOK {
			t.Fatalf("%s method=%s sign=%v", tc.method, cap.Method, cap.SignOK)
		}
	}
}
