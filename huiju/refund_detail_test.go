package huiju

import (
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"testing"
)

func TestRefundUnconfirmedCodeIsNotFailure(t *testing.T) {
	for _, code := range []string{"0", "4", "102", "110", "10080000", "20090004", "20090012", "CR000007"} {
		if validRefundState("101", code) {
			t.Error("ambiguous code classified as terminal failure", code)
		}
	}
}

func TestAggregateRefundDetail(t *testing.T) {
	c := New("M", "fixture-secret", true)
	const completed = "2026-12-05 10:11:12"
	for _, version := range []string{"2.3", "2.4"} {
		orig := AggregateRefundOrder{Version: version, OrderNo: "O", RefundNo: "R", Amount: "1.20", TrxNo: "TX", FundsAccount: "ADVANCE"}
		for i, tc := range []struct {
			number, tx, amount, status, code, done, way, fund, discount string
			ok                                                          bool
		}{
			{"R", "TX", "1.20", "100", "100", completed, "ORIGINAL", "ADVANCE", "0.05", true},
			{"R", "TX", "1.2", "101", "20090020", "", "", "ADVANCE", "", true},
			{"R", "TX", "1.20", "102", "100", "", "", "ADVANCE", "", true},
			{"R", "TX", "1.20", "101", "110", "", "", "ADVANCE", "", false},
			{"R", "TX", "1.20", "101", "20090012", "", "", "ADVANCE", "", false},
			{"R", "TX", "1.20", "102", "100", completed, "", "ADVANCE", "", false},
			{"OTHER", "TX", "1.20", "100", "100", completed, "ORIGINAL", "ADVANCE", "", false},
			{"R", "OTHER", "1.20", "100", "100", completed, "ORIGINAL", "ADVANCE", "", false},
			{"R", "TX", "1.21", "100", "100", completed, "ORIGINAL", "ADVANCE", "", false},
			{"R", "TX", "1.20", "100", "100", "bad time", "ORIGINAL", "ADVANCE", "", false},
			{"R", "TX", "1.20", "100", "100", completed, "OTHER", "ADVANCE", "", false},
			{"R", "TX", "1.20", "100", "100", completed, "ORIGINAL", "SETTLED", "", false},
			{"R", "TX", "1.20", "100", "100", completed, "ORIGINAL", "ADVANCE", "0.123", false},
			{"R", "", "1.20", "100", "100", completed, "ORIGINAL", "ADVANCE", "", false},
		} {
			if version == "2.3" && tc.discount != "" && !tc.ok {
				continue
			}
			lookup := map[string]string{"r0_Version": version, "r1_MerchantNo": "M", "r2_RefundOrderNo": tc.number, "r3_RefundAmount": tc.amount,
				"r4_RefundTrxNo": tc.tx, "r5_RefundCompleteTime": tc.done, "r8_RefundWay": tc.way, "r9_ReceiveAccountNo": "Bank 1+2", "ra_Status": tc.status,
				"rb_Code": tc.code, "rd_MarketRefAmount": "0.00", "re_FundsAccount": tc.fund}
			src := version + "M" + tc.number + tc.amount + tc.tx + tc.done + tc.way + "Bank 1+2" + tc.status + tc.code + "0.00" + tc.fund
			if version == "2.4" {
				lookup["rf_RefundDiscountAmount"] = tc.discount
				src += tc.discount
			}
			lookup["hmac"] = unionFixtureSign(src)
			raw, _ := json.Marshal(lookup)
			mockRefund(t, c, "queryRefund", version, unionFixtureSign(version+"MR"), string(raw))
			result, err := c.AggregateRefundQueryDetail(t.Context(), orig)
			if (result != nil) != tc.ok || (err == nil) != tc.ok {
				t.Errorf("query %s/%d: %v", version, i, err)
			}
			if result != nil && (result.OrderNo != "" || result.RefundNo != "R" || result.TrxNo != "TX" || result.FundsAccount != "ADVANCE" || result.Amount != tc.amount || result.CompleteTime != tc.done) {
				t.Error("invented field or lost refund evidence")
			}
			form := url.Values{"r0_Version": {version}, "r1_MerchantNo": {"M"}, "r2_OrderNo": {"O"}, "r3_RefundOrderNo": {tc.number}, "r4_RefundAmount": {tc.amount},
				"r5_RefundTrxNo": {tc.tx}, "r6_RefundCompleteTime": {tc.done}, "r7_RefundWay": {tc.way}, "r8_ReceiveAccountNo": {"Bank 1+2"}, "ra_Status": {tc.status}, "rb_Code": {tc.code}}
			canonical := version + "MO" + tc.number + tc.amount + tc.tx + tc.done + tc.way + "Bank 1+2" + tc.status + tc.code
			saved := orig
			if version == "2.4" {
				form.Set("rd_MarketRefAmount", "0.00")
				form.Set("re_FundsAccount", tc.fund)
				form.Set("rf_RefundDiscountAmount", tc.discount)
				canonical += "0.00" + tc.fund + tc.discount
			} else {
				saved.FundsAccount = ""
			}
			form.Set("hmac", unionFixtureSign(canonical))
			n, err := c.VerifyRefundNotifyDetail(t.Context(), []byte(form.Encode()), saved)
			notifyOK := tc.ok && tc.status != "102"
			if version == "2.3" && tc.fund == "SETTLED" {
				notifyOK = true
			}
			if (err == nil) != notifyOK || (n != nil) != notifyOK {
				t.Errorf("notice %s/%d: %v", version, i, err)
			}
			if n != nil {
				if n.OrderNo != "O" || n.RefundNo != "R" || n.TrxNo != "TX" || n.Amount != tc.amount || version == "2.4" && tc.discount != n.DiscountAmount {
					t.Error("lost original fields")
				}
				saved.OrderNo = "OTHER"
				if got, err := c.VerifyRefundNotifyDetail(t.Context(), []byte(form.Encode()), saved); got != nil || !errors.Is(err, ErrIdentity) {
					t.Error("wrong payment accepted")
				}
			}
		}
	}
}

func TestAggregateRefundInputs(t *testing.T) {
	c := New("M", "fixture-secret", false)
	r := AggregateRefundOrder{Version: "2.4", OrderNo: "O", RefundNo: "R", Amount: "1.20"}
	for _, change := range []func(*AggregateRefundOrder){
		func(r *AggregateRefundOrder) { r.Version = "" }, func(r *AggregateRefundOrder) { r.RefundNo = "" }, func(r *AggregateRefundOrder) { r.OrderNo = "R" },
		func(r *AggregateRefundOrder) { r.Amount = "0" }, func(r *AggregateRefundOrder) { r.TrxNo = strings.Repeat("x", 51) }, func(r *AggregateRefundOrder) { r.FundsAccount = "OTHER" },
	} {
		x := r
		change(&x)
		if _, err := c.AggregateRefundQueryDetail(t.Context(), x); !errors.Is(err, ErrInput) {
			t.Error("unvalidated query", err)
		}
		if _, err := c.VerifyRefundNotifyDetail(t.Context(), []byte("invalid"), x); !errors.Is(err, ErrInput) {
			t.Error("unvalidated callback", err)
		}
	}
	r.Version, r.FundsAccount = "2.3", "SETTLED"
	if _, err := c.VerifyRefundNotifyDetail(t.Context(), []byte(notify23), r); !errors.Is(err, ErrInput) {
		t.Error("v2.3 notice cannot prove account")
	}
	for _, tc := range []struct {
		refund, amount, prior string
		ok                    bool
	}{
		{"0.01", "1.00", "0.99", true}, {"0.01", "1.00", "1.00", false}, {"0.10", "0.10", "", true},
		{"0.10", "0.09", "", false}, {"0.10", "1.00", "1.01", false}, {"0.10", "1.00", "0.901", false},
		{"0.00", "1.00", "", false}, {"1.00", "", "", false}, {"1.00", "1e1", "", false},
		{"0.01", "99999999999999.99", "99999999999999.98", true},
	} {
		req := RefundRequest{Amount: tc.refund}
		if (req.ValidateAmount(tc.amount, tc.prior) == nil) != tc.ok {
			t.Error("incorrect remaining amount", tc.refund, tc.amount)
		}
	}
}
