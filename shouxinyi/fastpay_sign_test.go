package shouxinyi

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"strings"
	"testing"

	"github.com/go-pay/gopay/shouxinyi/utils"
)

// 首信易「银行卡快捷支付(BANK_CARD-EXPRESS)」请求 = 统一收单 PayOrder + Payer 卡信息。
// 验证带卡信息的 PayOrder 走 signJSON(Marshal→字段排序→SHA1→RSA私钥签名) 能签出，
// 且签名用公钥可验通过(往返一致)；篡改金额后验签必失败(签名确实保护金额+卡信息)。
// CI 安全：测试内现生成 RSA 密钥，无需真商户证书(满足"无 key 也能跑通")。
func TestShouxinyiCardPayOrderSignRoundTrip(t *testing.T) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("生成测试 RSA 密钥失败: %v", err)
	}
	c := &Client{}
	c.New("M0001", "P0001", priv, &priv.PublicKey)

	order := &PayOrder{
		MerchantId:      "M0001",
		OrderAmount:     "100",
		OrderCurrency:   "CNY",
		PaymentModeCode: "BANK_CARD-EXPRESS_DEBIT",
		RequestId:       "RC20260627001",
		PartnerId:       "P0001",
		Payer: Payer{
			Name:        "张三",
			PhoneNum:    "TEST_PHONE",
			IdType:      "IDCARD",
			IdNum:       "TEST_ID",
			BankCardNum: "TEST_CARD_123",
		},
	}

	encoded, err := json.Marshal(order)
	if err != nil {
		t.Fatal(err)
	}
	hmac, err := c.signJSON(encoded)
	if err != nil {
		t.Fatalf("签名失败: %v", err)
	}
	if hmac == "" {
		t.Fatalf("签名结果为空")
	}

	// 复现签名数据并验签：Marshal → 排序(与 signJSON 同一 GetMapSortJson) → SHA1 → 公钥验签
	raw, err := json.Marshal(order)
	if err != nil {
		t.Fatalf("序列化失败: %v", err)
	}
	sorted, err := utils.GetMapSortJson(string(raw))
	if err != nil {
		t.Fatalf("字段排序失败: %v", err)
	}
	if !strings.Contains(sorted, "TEST_CARD_123") {
		t.Fatalf("签名串未包含银行卡号——卡信息没进签名保护范围: %s", sorted)
	}
	if err := utils.VerifySign(utils.Sha1(sorted), &priv.PublicKey, hmac); err != nil {
		t.Fatalf("公钥验签应通过却失败: %v", err)
	}

	// 篡改金额 → 验签必须失败（证明金额被签名保护，防中途改价）
	tampered := strings.Replace(sorted, "100#", "1#", 1)
	if tampered == sorted {
		t.Fatalf("用例自检：未替换到金额，断言无效")
	}
	if err := utils.VerifySign(utils.Sha1(tampered), &priv.PublicKey, hmac); err == nil {
		t.Fatalf("篡改金额后验签应失败却通过——签名未保护金额")
	}
}
