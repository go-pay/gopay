package huiju

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestQueryFundsStateAndOriginalOrder(t *testing.T) {
	c := New("M", "fixture-secret", true)
	var raw string
	calls := 0
	c.SetHTTPClient(&http.Client{Transport: queryFixtureTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Path != "/tradeRt/queryFundsControlOrder" || r.ParseForm() != nil || len(r.PostForm) != 4 || r.PostForm.Get("p0_Version") != "1.0" || !strings.EqualFold(r.PostForm.Get("hmac"), unionFixtureSign("1.0MO")) {
			t.Fatal("wrong funds query")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(raw)), Request: r}, nil
	})})
	for _, tc := range []struct {
		amount, refund, unfrozen, when, status, code string
		ok                                           bool
	}{
		{"1.00", "0.10", "0.89", "2026-12-01 12:00:00", "100", "100", true},
		{"1.00", "", "", "", "101", "100", true},
		{"1.00", "0.00", "0.00", "", "101", "100", true},
		{"1.01", "", "", "", "101", "100", false},
		{"1.00", "1.01", "", "", "101", "100", false},
		{"1.00", "", "2.00", "2026-12-01 12:00:00", "100", "100", false},
		{"1.00", "0.00", "0.99", "2026-12-01 12:00:00", "101", "100", false},
		{"1.00", "", "0.99", "2026-02-29 12:00:00", "100", "100", false},
		{"1.00", "", "", "", "102", "100", false},
		{"1.00", "", "", "", "101", "0", false},
		{"", "", "", "", "101", "100", false},
	} {
		values := map[string]string{
			"r0_Version": "1.0", "r1_MerchantNo": "M", "r2_OrderNo": "O", "r3_TrxNo": "TX", "r4_OrderAmount": tc.amount,
			"r5_Fee": "0.01", "r6_FreezeAmount": "0.99", "r7_RefundAmount": tc.refund, "r8_UnfreezeAmount": tc.unfrozen,
			"r9_UnfreezeTime": tc.when, "ra_Status": tc.status, "rb_Code": tc.code, "rd_BankTrxNo": "BANK",
		}
		values["hmac"] = unionFixtureSign("1.0MOTX" + tc.amount + "0.010.99" + tc.refund + tc.unfrozen + tc.when + tc.status + tc.code + "BANK")
		b, _ := json.Marshal(values)
		raw = string(b)
		v, err := c.QueryFundsDetail(t.Context(), "O", "1.00", "TX")
		if (err == nil) != tc.ok || (v != nil) != tc.ok {
			t.Error("incorrect funds evidence", tc.status, err)
		}
	}
	before := calls
	if _, err := c.QueryFundsDetail(t.Context(), "O", "0", "TX"); !errors.Is(err, ErrInput) || calls != before {
		t.Error("invalid original amount reached gateway")
	}
}

func TestUnfreezeNoticeRequiresOrderAndSignedAmounts(t *testing.T) {
	c := New("M", "fixture-secret", true)
	form := url.Values{
		"r1_MerchantNo": {"M"}, "r2_OrderNo": {"O"}, "r3_TrxNo": {"TX"}, "r4_OrderAmount": {"1.00"}, "r5_Fee": {"0.01"}, "r6_FreezeAmount": {"0.99"},
		"r7_RefundAmount": {"0.10"}, "r8_UnfreezeAmount": {"0.89"}, "r9_UnfreezeTime": {"2026-12-01 12:00:00"},
	}
	wire := func() []byte {
		form.Set("hmac", unionFixtureSign("MOTX1.00"+form.Get("r5_Fee")+form.Get("r6_FreezeAmount")+form.Get("r7_RefundAmount")+form.Get("r8_UnfreezeAmount")+form.Get("r9_UnfreezeTime")))
		return []byte(form.Encode())
	}
	if n, err := c.VerifyUnfreezeNotifyDetail(t.Context(), wire(), "O", "1.0", "TX"); err != nil || n["r8_UnfreezeAmount"] != "0.89" {
		t.Fatal(err)
	}
	for _, expected := range [][3]string{{"OTHER", "1.00", "TX"}, {"O", "0.89", "TX"}, {"O", "1.00", "X"}, {"O", "1.00", ""}} {
		if n, err := c.VerifyUnfreezeNotifyDetail(t.Context(), wire(), expected[0], expected[1], expected[2]); err == nil || n != nil {
			t.Error("wrong unfreeze binding")
		}
	}
	for _, change := range [][2]string{{"r5_Fee", ""}, {"r5_Fee", "-0.01"}, {"r6_FreezeAmount", ""}, {"r8_UnfreezeAmount", "1.01"}, {"r7_RefundAmount", "-0.01"}, {"r9_UnfreezeTime", "bad"}} {
		k := change[0]
		old := form.Get(k)
		form.Set(k, change[1])
		if n, err := c.VerifyUnfreezeNotify(t.Context(), wire()); err == nil || n != nil {
			t.Error("invalid signed unfreeze", k)
		}
		form.Set(k, old)
	}
	raw := strings.Replace(string(wire()), "+", "%2520", 1)
	if _, err := c.VerifyUnfreezeNotify(t.Context(), []byte(raw)); err == nil {
		t.Error("double decoded time")
	}
}

func TestPlatformRefundNotificationUsesFundsState(t *testing.T) {
	c := New("M", "fixture-secret", true)
	expected := PlatformRefund{OrderNo: "O", RefundNo: "REF", OrderAmount: "1.00", RefundAmount: "0.10"}
	for _, tc := range []struct {
		amount, when, status string
		ok                   bool
	}{
		{"0.10", "2026-12-01 11:12:13", "100", true},
		{"0.10", "2026-12-01 11:12:13", "101", true},
		{"0.10", "2026-12-01 11:12:13", "102", false},
		{"0.11", "2026-12-01 11:12:13", "100", false},
		{"1.01", "2026-12-01 11:12:13", "100", false},
		{"0.10", "", "101", false}, {"0.10", "bad", "101", false},
	} {
		n := map[string]string{"r0_Version": "1.0", "r1_MerchantNo": "M", "r2_OrderNo": "O", "r3_RefundOrderNo": "REF",
			"r4_OrderAmount": "1.00", "r5_RefundAmount": tc.amount, "r6_RefundTime": tc.when, "r7_OrderStatus": tc.status}
		n["hmac"] = unionFixtureSign("1.0MOREF1.00" + tc.amount + tc.when + tc.status)
		wire, _ := json.Marshal(n)
		got, err := c.VerifyPlatformRefundNotifyDetail(t.Context(), wire, expected)
		if tc.ok != (err == nil) || tc.ok != (got != nil) {
			t.Error("wrong platform refund classification", err)
		}
		if tc.ok {
			for _, bad := range []PlatformRefund{{OrderNo: "OTHER", RefundNo: "REF", OrderAmount: "1.00", RefundAmount: "0.10"}, {OrderNo: "O", RefundNo: "OTHER", OrderAmount: "1.00", RefundAmount: "0.10"}} {
				if _, err := c.VerifyPlatformRefundNotifyDetail(t.Context(), wire, bad); err == nil {
					t.Error("wrong refund order accepted")
				}
			}
		}
	}
}
