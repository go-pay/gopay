package huiju

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"testing"
)

// TestFastpayBuildRequestSignSelfConsistent 请求自洽:我加签的串,joinpay 侧用商户公钥能验过;
// 且 data 中文原样保留、sec_key 不参与签名。
func TestFastpayBuildRequestSignSelfConsistent(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("生成密钥: %v", err)
	}
	c := &FastpayClient{MchNo: "FIXTURE_MERCHANT_C", priv: key, platformPub: &key.PublicKey, baseURL: FastpayBaseURL}

	biz := map[string]interface{}{"mch_order_no": "ORD123", "order_amount": "0.10", "order_desc": "教材测试"}
	body, err := c.buildRequestBody("fastPay.direct.paySms", "1.0", biz, "")
	if err != nil {
		t.Fatalf("构造请求: %v", err)
	}
	var m map[string]string
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("请求非 JSON: %v", err)
	}
	// 模拟 joinpay:用商户公钥按收到字段验签(排除 sign/sec_key 由 FastpaySignString 处理)
	fields := map[string]string{}
	for k, v := range m {
		fields[k] = v
	}
	if !RsaVerifyMD5(FastpaySignString(fields), m["sign"], &key.PublicKey) {
		t.Fatal("请求自洽验签应通过(joinpay 侧能验过我的请求)")
	}
	// data 中文原样(未被转义成 \u)
	var dm map[string]interface{}
	if err := json.Unmarshal([]byte(m["data"]), &dm); err != nil {
		t.Fatalf("data 非 JSON: %v", err)
	}
	if dm["order_desc"] != "教材测试" {
		t.Fatalf("data 中文未原样保留: %v", dm["order_desc"])
	}

	// 带敏感字段(sec_key):sec_key 应存在且【不参与签名】(去掉 sec_key 后仍验得过)
	body2, err := c.buildRequestBody("fastPay.direct.paySms", "1.0", biz, "0123456789abcdef")
	if err != nil {
		t.Fatalf("构造带sec_key请求: %v", err)
	}
	var m2 map[string]string
	_ = json.Unmarshal(body2, &m2)
	if m2["sec_key"] == "" {
		t.Fatal("应带 sec_key")
	}
	f2 := map[string]string{}
	for k, v := range m2 {
		f2[k] = v
	}
	if !RsaVerifyMD5(FastpaySignString(f2), m2["sign"], &key.PublicKey) {
		t.Fatal("带 sec_key 时验签仍应通过(sec_key 不参与签名)")
	}
}

// TestFastpayParseAndVerifyResponse 响应验签+解析:用平台私钥造签名响应→客户端用平台公钥验过并解出 data;篡改→失败。
func TestFastpayParseAndVerifyResponse(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("生成密钥: %v", err)
	}
	c := &FastpayClient{MchNo: "888", platformPub: &key.PublicKey}

	dataInner := `{"mch_order_no":"ORD123","order_status":"P1000","jp_order_no":"JP999"}`
	respFields := map[string]string{
		"resp_code": "SUCCESS", "biz_code": "JS000000", "biz_msg": "成功",
		"data": dataInner, "rand_str": "R", "sign_type": "2", "mch_no": "888",
	}
	sign, err := RsaSignMD5(FastpaySignString(respFields), key) // joinpay 用平台私钥加签
	if err != nil {
		t.Fatalf("造响应签名: %v", err)
	}
	respMap := map[string]string{}
	for k, v := range respFields {
		respMap[k] = v
	}
	respMap["sign"] = sign
	respBytes, _ := json.Marshal(respMap)

	got, err := c.parseAndVerify(respBytes)
	if err != nil {
		t.Fatalf("验签解析: %v", err)
	}
	if got.RespCode != "SUCCESS" || got.BizCode != "JS000000" || got.BizMsg != "成功" {
		t.Fatalf("响应字段解析错: %+v", got)
	}
	if got.Data == nil || got.Data["order_status"] != "P1000" {
		t.Fatalf("data 解析错: %+v", got.Data)
	}

	// 篡改 biz_msg → 验签失败
	respMap["biz_msg"] = "被篡改"
	tampered, _ := json.Marshal(respMap)
	if _, err := c.parseAndVerify(tampered); err == nil {
		t.Fatal("篡改后应验签失败")
	}
}
