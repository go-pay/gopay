package gopaycli

import (
	"net/http"
	"strings"
	"testing"
)

func TestAggregateRefundCommands(t *testing.T) {
	t.Setenv("GOPAY_HUIJU_API_KEY", "fixture-secret")
	const submit = "huiju refund-submit --merchant-no M --order-no O --refund-no R --amount 0.10"
	a := strings.Fields(submit + " --original-amount 1.00 --refunded-amount 0.90")
	plan := invoke(t, runner{}, a, "", 0)
	if plan.OriginalReference != "O" || plan.Reference != "R" || plan.OriginalAmount != "1.00" || plan.RefundedAmount != "0.90" || plan.Amount != "0.10" {
		t.Error("missing review details")
	}
	for _, suffix := range []string{" --refunded-amount 0.90", " --original-amount 0.09", " --original-amount 1.00 --refunded-amount 0.91", " --original-amount 1.00 --refunded-amount 0.001"} {
		invoke(t, runner{}, strings.Fields(submit+suffix), "", 2)
	}
	for _, tc := range []struct {
		status, code, want string
		exit               int
	}{
		{"100", "100", "accepted", 0}, {"102", "100", "accepted", 0}, {"101", "20090020", "failed", 3},
		{"101", "110", "unknown", 4}, {"101", "20090012", "unknown", 4}, {"101", "0", "unknown", 4},
	} {
		got := online(t, a, "", func(r *http.Request) *http.Response {
			if r.ParseForm() != nil || len(r.PostForm) != 6 || r.PostForm.Get("p4_RefundAmount") != "0.10" || r.PostForm.Get("p2_OrderNo") != "O" {
				t.Error("sent local limits to gateway")
			}
			raw := `{"r0_Version":"2.3","r1_MerchantNo":"M","r2_OrderNo":"O","r3_RefundOrderNo":"R","r4_RefundAmount":"0.10","r5_RefundTrxNo":"TX","ra_Status":"` + tc.status + `","rb_Code":"` + tc.code + `"}`
			return reply(r, joinReply(t, raw, "2.3MOR0.10TX"+tc.status+tc.code))
		}, tc.exit)
		if got.Outcome != tc.want || got.Unknown != (tc.exit == 4) || got.Accepted != (tc.exit == 0) {
			t.Error("wrong status", tc.code, got.Outcome)
		}
	}
	const query = "huiju refund-query --merchant-no M --refund-no R --amount 0.10 --transaction TX --funds-account SETTLED"
	const notify = "huiju refund-notify --merchant-no M --order-no O --refund-no R --amount 0.10 --transaction TX --funds-account SETTLED --request-file -"
	for _, account := range []string{"SETTLED", "ADVANCE"} {
		exit := 0
		if account != "SETTLED" {
			exit = 4
		}
		queried := online(t, strings.Fields(query), "", func(r *http.Request) *http.Response {
			if r.ParseForm() != nil || len(r.PostForm) != 4 || r.PostForm.Get("p2_RefundOrderNo") != "R" {
				t.Error("wrong refund locator")
			}
			raw := `{"r0_Version":"2.4","r1_MerchantNo":"M","r2_RefundOrderNo":"R","r3_RefundAmount":"0.10","r4_RefundTrxNo":"TX","r8_RefundWay":"ORIGINAL","r9_ReceiveAccountNo":"private-account","ra_Status":"100","rb_Code":"100","re_FundsAccount":"` + account + `","rf_RefundDiscountAmount":"0.01"}`
			return reply(r, joinReply(t, raw, "2.4MR0.10TXORIGINALprivate-account100100"+account+"0.01"))
		}, exit)
		raw := `{"r0_Version":"2.4","r1_MerchantNo":"M","r2_OrderNo":"O","r3_RefundOrderNo":"R","r4_RefundAmount":"0.10","r5_RefundTrxNo":"TX","r7_RefundWay":"ORIGINAL","r8_ReceiveAccountNo":"private-account","ra_Status":"100","rb_Code":"100","re_FundsAccount":"` + account + `","rf_RefundDiscountAmount":"0.01"}`
		notice := invoke(t, runner{}, strings.Fields(notify), joinReply(t, raw, "2.4MOR0.10TXORIGINALprivate-account100100"+account+"0.01"), exit)
		for _, v := range []result{queried, notice} {
			if exit == 0 && (v.RefundWay != "ORIGINAL" || v.FundsAccount != "SETTLED" || v.RefundDiscount != "0.01" || v.Outcome != "succeeded") {
				t.Error("lost signed refund fields")
			}
			if exit == 4 && (v.RefundWay != "" || v.FundsAccount != "" || v.RefundDiscount != "") {
				t.Error("exposed foreign result")
			}
		}
	}
	invoke(t, runner{}, strings.Fields(notify+" --version 2.3"), "{}", 2)
}
