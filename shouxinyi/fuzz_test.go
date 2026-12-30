package shouxinyi

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/go-pay/gopay/shouxinyi/utils"
)

func FuzzDecryptResponseDataNoPanic(f *testing.F) {
	for _, seed := range []string{"", "AAAA", strings.Repeat("A", 24), strings.Repeat("A", 32)} {
		f.Add(seed)
	}
	f.Fuzz(func(_ *testing.T, raw string) {
		_, _ = decryptResponseData(raw, strings.Repeat("a", 16))
	})
}

// FuzzPaymentNotice 在有效的加密和签名外层中变化业务字段，专门覆盖验签之后的判断。
func FuzzPaymentNotice(f *testing.F) {
	fixture := newMerchantFixture(f)
	for _, seed := range [][4]string{{"M", "100", "SUCCESS", "TX"}, {"OTHER", "100", "SUCCESS", "TX"}, {"M", "0", "SUCCESS", "TX"}, {"M", "100", "INIT", "TX"}, {"M", "2.00", "SUCCESS", ""}} {
		f.Add(seed[0], seed[1], seed[2], seed[3])
	}
	f.Fuzz(func(t *testing.T, merchant, amount, status, serial string) {
		if len(merchant)+len(amount)+len(status)+len(serial) > 16<<10 {
			return
		}
		fields := map[string]string{"merchantId": merchant, "partnerId": "P", "requestId": "Q", "orderAmount": amount, "orderCurrency": "CNY", "status": status, "serialNumber": serial}
		raw, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		source, err := utils.GetDelJson(string(raw), "hmac")
		if err != nil {
			t.Fatal(err)
		}
		b, key := fixture.reply(t, string(raw), source)
		got, err := fixture.client.VerifyCallback(b, key)
		if (err == nil) != (got != nil) {
			t.Fatal("inconsistent result")
		}
		if got != nil && (got.MerchantId != "M" || got.PartnerId != "P" || got.OrderCurrency != "CNY" || got.RequestId != "Q" || got.Status == "INIT" || got.OrderAmount == "0") {
			t.Fatal("unverified notification")
		}
	})
}
