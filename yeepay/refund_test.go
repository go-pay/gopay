package yeepay

import (
	"errors"
	"net/http"
	"strings"
	"testing"
)

func TestRefundOriginalSelectors(t *testing.T) {
	m, p := testKeys(t)
	const result = `{"result":{"merchantNo":"M","orderId":"O","uniqueOrderNo":"Y","bankOrderId":"B","refundRequestId":"R","refundAmount":"0.11","status":"PROCESSING","code":"OPR00000"}}`
	for _, tc := range []struct{ merchant, platform, bank, selector string }{
		{"O", "Y", "B", "orderId"}, {"", "Y", "B", "uniqueOrderNo"}, {"", "", "B", "bankOrderId"},
	} {
		c := signedYOPFixture(t, m, p, result)
		rt := c.httpClient.Transport
		calls := 0
		c.SetHttpClient(&http.Client{Transport: yeepayRoundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls++
			if r.Method != "POST" || r.URL.Path != "/yop-center"+refundPath || r.ParseForm() != nil || r.Form.Get("refundRequestId") != "R" || r.Form.Get("refundAmount") != "0.11" {
				t.Fatal("wrong refund request")
			}
			for k, v := range map[string]string{"orderId": "O", "uniqueOrderNo": "Y", "bankOrderId": "B"} {
				if r.Form.Has(k) != (k == tc.selector) || k == tc.selector && r.Form.Get(k) != v {
					t.Error("wrong locator", k)
				}
			}
			return rt.RoundTrip(r)
		})})
		req := RefundRequest{OrderID: tc.merchant, UniqueOrderNo: tc.platform, BankOrderID: tc.bank, RefundRequestID: "R", Amount: "0.11"}
		if r, err := c.Refund(t.Context(), req); len(r) == 0 || err != nil || calls != 1 {
			t.Fatal("refund selector", err)
		}
	}
	all := RefundRequest{OrderID: "O", UniqueOrderNo: "Y", BankOrderID: "B", RefundRequestID: "R", Amount: "0.11"}
	for _, tc := range [][2]string{{`"B"`, `"OTHER"`}, {`"Y"`, `"OTHER"`}, {`"O"`, `null`}, {"PROCESSING", "PAID"}, {"bankOrderId", "BANKORDERID"}} {
		c := signedYOPFixture(t, m, p, strings.Replace(result, tc[0], tc[1], 1))
		if r, err := c.Refund(t.Context(), all); r != nil || err == nil {
			t.Error("wrong refund evidence", tc[0])
		}
	}
	all.BankOrderID = strings.Repeat("1", 65)
	if !errors.Is(all.Validate(), ErrInput) {
		t.Error("oversized auxiliary bank order ID accepted")
	}
}

func TestRefundAmountBounds(t *testing.T) {
	for _, tc := range []struct {
		total, previous, amount string
		ok                      bool
	}{
		{"1.00", "0.99", "0.01", true}, {"1.0", "0.99", "0.02", false},
		{"1.00", "1.01", "0.01", false}, {"1.00", "", "1.00", true},
		{"1.00", "", "1.01", false}, {"0.30", "0.20", "0.10", true},
		{"1.00", "0.00", "0.001", false}, {"1.00", "1e0", "1.00", false},
		{"-1.00", "", "0.01", false}, {"0.00", "0", "0.01", false},
		{"9999999999999999.99", "9999999999999999.98", "0.01", true},
		{"9999999999999999.99", "9999999999999999.98", "0.02", false},
	} {
		r := RefundRequest{OrderID: "M", RefundRequestID: "R", Amount: tc.amount}
		if (r.ValidateAmount(tc.total, tc.previous) == nil) != tc.ok {
			t.Errorf("wrong integer cent result %s %s %s", tc.total, tc.previous, tc.amount)
		}
	}
}
