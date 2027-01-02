package yeepay

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/go-pay/gopay/internal/paywire"
)

func TestOrderQueryAmounts(t *testing.T) {
	m, p := testKeys(t)
	const valid = `{"result":{"code":"OPR00000","merchantNo":"M","parentMerchantNo":"P","orderId":"O","uniqueOrderNo":"Y","status":"SUCCESS","orderAmount":1.20,"payAmount":"1.10","realPayAmount":1.00,"totalRefundAmount":0.00,"currency":"CNY","channelTrxId":"W","bankOrderId":"B"}}`
	out, err := signedYOPFixture(t, m, p, valid).QueryOrderDetail(t.Context(), "O", "1.2")
	if err != nil || out.OrderAmount != "1.20" || out.PayAmount != "1.10" || out.RealPayAmount != "1.00" || out.TotalRefundAmount != "0.00" || out.ChannelTrxID != "W" || out.BankOrderID != "B" || out.Currency != "CNY" {
		t.Fatal("lost original amount, type or reference", err)
	}
	for _, tc := range []struct {
		from, to string
		want     error
	}{
		{`"orderAmount":1.20,`, "", ErrIdentity}, {"1.20", "1.10", ErrIdentity}, {"1.20", "120", ErrIdentity},
		{`"Y"`, `""`, ErrIdentity}, {"SUCCESS", "future", paywire.ErrMessage}, {"0.00", "-1", paywire.ErrMessage},
		{"1.10", "1e1", paywire.ErrMessage}, {`"O"`, `"O2"`, ErrIdentity}, {`"P"`, `"P2"`, ErrIdentity},
	} {
		c := signedYOPFixture(t, m, p, strings.Replace(valid, tc.from, tc.to, 1))
		if got, err := c.QueryOrderDetail(t.Context(), "O", "1.20"); got != nil || !errors.Is(err, tc.want) {
			t.Errorf("wrong outcome with %s: %v", tc.from, err)
		}
	}
}

func TestRefundQueryAmounts(t *testing.T) {
	m, p := testKeys(t)
	var orig = RefundRequest{OrderID: "O", UniqueOrderNo: "Y", RefundRequestID: "R", Amount: "0.50", Reason: "private"}
	const raw = `{"result":{"code":"OPR00000","merchantNo":"M","parentMerchantNo":"P","orderId":"O","uniqueOrderNo":"Y","refundRequestId":"R","uniqueRefundNo":"RF","status":"SUCCESS","refundAmount":"0.50","realRefundAmount":0.55}}`
	c := signedYOPFixture(t, m, p, raw)
	rt := c.httpClient.Transport
	c.SetHttpClient(&http.Client{Transport: yeepayRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.URL.Path != "/yop-center/rest/v1.0/trade/refund/query" || r.URL.RawQuery != "merchantNo=M&orderId=O&refundRequestId=R" {
			t.Fatal("incorrect query or leaked original details")
		}
		return rt.RoundTrip(r)
	})})
	r, err := c.QueryRefundDetail(t.Context(), orig)
	if err != nil || r.RealRefundAmount != "0.55" || r.RefundAmount != "0.50" || r.UniqueRefundNo != "RF" {
		t.Fatal("lost refund fields", err)
	}
	for _, status := range []string{"PROCESSING", "SUSPEND", "CANCEL", "FAILED"} {
		c := signedYOPFixture(t, m, p, strings.Replace(raw, "SUCCESS", status, 1))
		if v, err := c.QueryRefundDetail(t.Context(), orig); err != nil || v.Status != status {
			t.Errorf("lost %s status", status)
		}
	}
	for _, pair := range [][2]string{{`"R"`, `"X"`}, {`"Y"`, `"X"`}, {`"RF"`, `""`}, {"0.50", "50.00"}, {"0.55", "0.555"}, {"SUCCESS", "PAID"}, {`"M"`, `"N"`}} {
		c := signedYOPFixture(t, m, p, strings.Replace(raw, pair[0], pair[1], 1))
		if v, err := c.QueryRefundDetail(t.Context(), orig); v != nil || err == nil {
			t.Errorf("accepted wrong field %s", pair[0])
		}
	}
	for _, k := range []string{"O", "R", "Y", "0.50"} {
		c := signedYOPFixture(t, m, p, strings.Replace(raw, `"`+k+`"`, `"X"`, 1))
		if v, err := c.Refund(t.Context(), orig); v != nil || err == nil {
			t.Errorf("accepted mismatched refund %s", k)
		}
	}
}

func TestRefundProductLimits(t *testing.T) {
	var service offlineService
	c, err := NewClientWithSecurity(Config{AppKey: "a", MerchantNo: "m"}, &service)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*RefundRequest){
		func(r *RefundRequest) { r.Reason = strings.Repeat("退", 86) },
		func(r *RefundRequest) { r.NotifyURL = "https://example.invalid/" + strings.Repeat("x", 180) },
		func(r *RefundRequest) { r.Amount = "1.1" },
		func(r *RefundRequest) { r.Amount = "1000000000.00" },
		func(r *RefundRequest) { r.UniqueOrderNo = strings.Repeat("x", 33) },
	} {
		var r = RefundRequest{OrderID: "O", RefundRequestID: "R", Amount: "1.00"}
		change(&r)
		if _, err := c.Refund(t.Context(), r); !errors.Is(err, ErrInput) {
			t.Fatal("invalid refund submitted")
		}
	}
	if _, err = c.QueryOrderDetail(t.Context(), "O", "0.00"); err == nil {
		t.Error("zero amount")
	}
	if _, err = c.QueryRefundDetail(t.Context(), RefundRequest{}); err == nil || service.called != 0 {
		t.Fatal("invalid query signed")
	}
}
