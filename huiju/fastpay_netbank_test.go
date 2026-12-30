package huiju

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"testing"
)

// TestNetbankPrePayParams 网银预下单:返回已加签表单参数 + 网关URL,无 sec_key,pay_way_code 在 data 内,自洽验签通过。
func TestNetbankPrePayParams(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("生成密钥: %v", err)
	}
	c := &FastpayClient{MchNo: "FIXTURE_MERCHANT_B", priv: key, platformPub: &key.PublicKey, baseURL: FastpayBaseURL}
	res, err := c.NetbankPrePayParams(NetbankPrePayReq{
		OrderNo: "ORD1", ReqTime: "2026-06-27 10:00:00", Amount: "1.00",
		PayWayCode: "NET_B2C", CallbackURL: "https://callback.fixture.invalid/pay", OrderDesc: "网银测试", PageURL: "https://page.fixture.invalid/",
	})
	if err != nil {
		t.Fatalf("NetbankPrePayParams: %v", err)
	}
	if res.GatewayURL != FastpayBaseURL+"/netpay" {
		t.Fatalf("网关URL=%s", res.GatewayURL)
	}
	if res.Params["method"] != MethodNetbankPrePay {
		t.Fatalf("method=%s", res.Params["method"])
	}
	if _, ok := res.Params["sec_key"]; ok {
		t.Fatal("网银无敏感字段、不应带 sec_key")
	}
	if !RsaVerifyMD5(FastpaySignString(res.Params), res.Params["sign"], &key.PublicKey) {
		t.Fatal("网银预下单参数自洽验签应通过(joinpay 侧能验过)")
	}
	var d map[string]string
	if err := json.Unmarshal([]byte(res.Params["data"]), &d); err != nil {
		t.Fatalf("data 非 JSON: %v", err)
	}
	if d["pay_way_code"] != "NET_B2C" || d["page_url"] != "https://page.fixture.invalid/" {
		t.Fatalf("data 字段不符: %+v", d)
	}
}

// TestNetbankQuery 网银订单查询走 server-to-server,path=/query、method=netPay.query、签名自洽。
func TestNetbankQuery(t *testing.T) {
	srv, c, cap := fastpayTestServer(t)
	defer srv.Close()
	if _, err := c.NetbankQuery(NetbankQueryReq{OrderNo: "ORD1", OrgReqTime: "2026-06-27 10:00:00"}); err != nil {
		t.Fatalf("NetbankQuery: %v", err)
	}
	if cap.Path != "/query" || cap.Method != MethodNetbankQuery || !cap.SignOK {
		t.Fatalf("query path=%s method=%s signOK=%v", cap.Path, cap.Method, cap.SignOK)
	}
}
