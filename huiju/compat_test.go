package huiju_test

import (
	"testing"

	"github.com/go-pay/gopay/huiju"
)

func TestLegacyPayoutNames(t *testing.T) {
	client := huiju.New("M", "fixture", true)
	var parse func([]byte) (*huiju.O代付Notify, error) = client.VerifyLegacyPayoutNotify
	var old *huiju.O代付Notify = &huiju.LegacyPayoutNotify{UserNo: "M", MerchantOrderNo: "ORDER"}
	var response huiju.Response = old
	if parse == nil || response.BuildVerifyString() != "MORDER" || huiju.O朝夕付 != huiju.ProductCodeDailyOrder ||
		huiju.O货款 != huiju.RemitUseGoodsPayment || huiju.O复核 != huiju.ReviewRequired {
		t.Fatal("legacy payout compatibility changed")
	}
}
