package huiju

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
)

// 汇聚 105 号接口按金额原文参与验签。保留小数尾零，不能经过 float64 重建。
// 交易商户号 tradeMerchantNo 在 userNo 与 merchantOrderNo 之间，缺失时不补值。

const testAPIKey = "test-api-key-0123456789abcdef"

// signMD5 测试侧独立计算期望 hmac(不复用被测包的拼串/摘要函数,防同错互证)。
func signMD5(fields []string, key string) string {
	sum := md5.Sum([]byte(strings.Join(fields, "") + key))
	return strings.ToUpper(hex.EncodeToString(sum[:]))
}

func TestVerifySinglePayQueryTrailingZeros(t *testing.T) {
	// 按文档签名序手拼期望签名串(无 tradeMerchantNo;金额 590.00/1.00 保留尾零)
	hmac := signMD5([]string{
		"2001", "受理成功", "205", "", "", "FIXTURE_MERCHANT_A",
		"FIXTURE_ORDER_C", "FIXTURE_SERIAL_A", "FIXTURE_CARD_C", "汇聚支付",
		"590.00", "1.00",
	}, testAPIKey)
	resp := fmt.Sprintf(`{"data":{"status":"205","errorCode":"","errorDesc":"","userNo":"FIXTURE_MERCHANT_A",`+
		`"merchantOrderNo":"FIXTURE_ORDER_C","platformSerialNo":"FIXTURE_SERIAL_A",`+
		`"receiverAccountNoEnc":"FIXTURE_CARD_C","receiverNameEnc":"汇聚支付",`+
		`"paidAmount":590.00,"fee":1.00,"hmac":"%s"},"statusCode":2001,"message":"受理成功"}`, hmac)

	ok, calc, err := VerifySinglePayQuery([]byte(resp), testAPIKey)
	if err != nil {
		t.Fatalf("验签异常: %v", err)
	}
	if !ok {
		t.Errorf("验签失败!calc=%s expect=%s——极可能是数字被 float64 化丢了 590.00/1.00 的尾零字面量", calc, hmac)
	}
}

func TestVerifySinglePayQueryTradeMerchant(t *testing.T) {
	// 报备商户模式:tradeMerchantNo 参与签名,位置=userNo 之后、merchantOrderNo 之前(签名序7)
	hmac := signMD5([]string{
		"2001", "受理成功", "203", "", "", "FIXTURE_MERCHANT_A",
		"FIXTURE_TRADE_MERCHANT", // tradeMerchantNo
		"FIXTURE_ORDER_C", "FIXTURE_SERIAL_A", "FIXTURE_CARD_C", "汇聚支付",
		"1.00", "0.11",
	}, testAPIKey)
	resp := fmt.Sprintf(`{"statusCode":2001,"message":"受理成功","data":{"status":203,"errorCode":"","errorDesc":"",`+
		`"userNo":"FIXTURE_MERCHANT_A","tradeMerchantNo":"FIXTURE_TRADE_MERCHANT","merchantOrderNo":"FIXTURE_ORDER_C",`+
		`"platformSerialNo":"FIXTURE_SERIAL_A","receiverAccountNoEnc":"FIXTURE_CARD_C",`+
		`"receiverNameEnc":"汇聚支付","paidAmount":1.00,"fee":0.11,"hmac":"%s"}}`, hmac)

	ok, calc, err := VerifySinglePayQuery([]byte(resp), testAPIKey)
	if err != nil {
		t.Fatalf("验签异常: %v", err)
	}
	if !ok {
		t.Errorf("验签失败!calc=%s expect=%s——tradeMerchantNo(签名序7)未按文档参与拼串", calc, hmac)
	}
}

func TestVerifySinglePayQueryNotFound(t *testing.T) {
	// 文档第二示例形态:status 为字符串、errorCode/errorDesc 有值、无金额/流水字段
	hmac := signMD5([]string{
		"2001", "查询成功", "214", "300002014", "订单记录不存在", "FIXTURE_MERCHANT_A",
		"8800eee00000001",
	}, testAPIKey)
	resp := fmt.Sprintf(`{"statusCode":2001,"message":"查询成功","data":{"status":"214","errorCode":"300002014",`+
		`"errorDesc":"订单记录不存在","userNo":"FIXTURE_MERCHANT_A","merchantOrderNo":"8800eee00000001","hmac":"%s"}}`, hmac)

	ok, calc, err := VerifySinglePayQuery([]byte(resp), testAPIKey)
	if err != nil {
		t.Fatalf("验签异常: %v", err)
	}
	if !ok {
		t.Errorf("验签失败!calc=%s expect=%s——可选字段缺席时不应拼入", calc, hmac)
	}
}

func TestVerifySinglePayQueryTampering(t *testing.T) {
	// 金额被篡改(590.00→591.00)而 hmac 未变:必须验签失败,防伪造响应
	hmac := signMD5([]string{
		"2001", "受理成功", "205", "", "", "FIXTURE_MERCHANT_A",
		"FIXTURE_ORDER_C", "FIXTURE_SERIAL_A", "FIXTURE_CARD_C", "汇聚支付",
		"590.00", "1.00",
	}, testAPIKey)
	resp := fmt.Sprintf(`{"statusCode":2001,"message":"受理成功","data":{"status":"205","errorCode":"","errorDesc":"",`+
		`"userNo":"FIXTURE_MERCHANT_A","merchantOrderNo":"FIXTURE_ORDER_C","platformSerialNo":"FIXTURE_SERIAL_A",`+
		`"receiverAccountNoEnc":"FIXTURE_CARD_C","receiverNameEnc":"汇聚支付",`+
		`"paidAmount":591.00,"fee":1.00,"hmac":"%s"}}`, hmac)

	ok, _, err := VerifySinglePayQuery([]byte(resp), testAPIKey)
	if err != nil {
		t.Fatalf("验签异常: %v", err)
	}
	if ok {
		t.Error("金额被篡改仍验签通过——验签形同虚设")
	}
}
