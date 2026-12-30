package gopaycli

import (
	"net/http"
	"strings"
	"testing"
)

func TestFundsCommandsReportOnlyFundsState(t *testing.T) {
	t.Setenv("GOPAY_HUIJU_API_KEY", "fixture-secret")
	query := strings.Fields("huiju funds-query --merchant-no M --order-no O --amount 1.00 --transaction TX")
	for _, tc := range []struct {
		amount, state string
		exit          int
	}{{"1.00", "101", 0}, {"1.01", "101", 4}, {"1.00", "102", 4}} {
		res := online(t, query, "", func(r *http.Request) *http.Response {
			if r.URL.Path != "/tradeRt/queryFundsControlOrder" || r.ParseForm() != nil || r.PostForm.Get("p0_Version") != "1.0" || r.PostForm.Get("p2_OrderNo") != "O" || len(r.PostForm) != 4 {
				t.Fatal("wrong funds query")
			}
			body := `{"r0_Version":"1.0","r1_MerchantNo":"M","r2_OrderNo":"O","r3_TrxNo":"TX","r4_OrderAmount":"` + tc.amount + `","r6_FreezeAmount":"0.99","ra_Status":"` + tc.state + `","rb_Code":"100"}`
			return reply(r, joinReply(t, body, "1.0MOTX"+tc.amount+"0.99"+tc.state+"100"))
		}, tc.exit)
		if tc.exit == 0 && (res.Outcome != "observed" || res.Funds == nil || res.Funds.State != "frozen" || res.Funds.Frozen != "0.99" || res.Accepted) {
			t.Fatal("invalid funds state")
		}
	}
	unfreeze := joinReply(t, `{"r1_MerchantNo":"M","r2_OrderNo":"O","r3_TrxNo":"TX","r4_OrderAmount":"1.00","r5_Fee":"0.01","r6_FreezeAmount":"0.99","r8_UnfreezeAmount":"0.99","r9_UnfreezeTime":"2026-12-01 12:00:00"}`, "MOTX1.000.010.990.992026-12-01 12:00:00")
	args := strings.Fields("huiju unfreeze-notify --merchant-no M --order-no O --amount 1.00 --request-file - --transaction TX")
	res := invoke(t, runner{}, args, unfreeze, 0)
	if res.Sent || res.Funds.State != "unfrozen" || res.Funds.Fee != "0.01" || res.Funds.Unfrozen != "0.99" {
		t.Error("invalid unfreeze evidence")
	}
	args[len(args)-1] = "OTHER"
	invoke(t, runner{}, args, unfreeze, 4)
	invoke(t, runner{}, args[:len(args)-2], unfreeze, 2)

	refund := joinReply(t, `{"r0_Version":"1.0","r1_MerchantNo":"M","r2_OrderNo":"O","r3_RefundOrderNo":"REF","r4_OrderAmount":"1.00","r5_RefundAmount":"0.10","r6_RefundTime":"2026-12-01 12:00:00","r7_OrderStatus":"101"}`, "1.0MOREF1.000.102026-12-01 12:00:00101")
	args = strings.Fields("huiju platform-refund-notify --merchant-no M --order-no O --original-amount 1.00 --refund-no REF --request-file - --amount 0.10")
	res = invoke(t, runner{}, args, refund, 0)
	if res.Outcome != "observed" || res.Funds.State != "frozen" || res.OriginalReference != "O" || res.Reference != "REF" || res.Amount != "0.10" || res.OriginalAmount != "1.00" {
		t.Error("funds state treated as refund status")
	}
	invoke(t, runner{}, args, unfreeze, 4)
	args[len(args)-1] = "0.11"
	invoke(t, runner{}, args, refund, 4)
}
