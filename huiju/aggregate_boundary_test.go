package huiju

import (
	"errors"
	"maps"
	"net/http"
	"testing"
)

func TestAggregateDoesNotMutateOrForwardUnboundFields(t *testing.T) {
	c := New("merchant", "fixture", true)
	calls := 0
	c.SetHTTPClient(&http.Client{Transport: queryFixtureTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		return nil, errors.New("synthetic timeout")
	})})
	valid := BodyMap{"p2_OrderNo": "ORDER", "p3_Amount": "1.00", "p4_Cur": "1", "p5_ProductName": "A B", "q1_FrpCode": "UNIONPAY_APP", "qa_TradeMerchantNo": "registered"}
	for _, prepay := range []func(BodyMap) error{
		func(v BodyMap) error { _, e := c.AggregatePrepay(t.Context(), v); return e },
		func(v BodyMap) error { _, e := c.UnionAppPrepay(t.Context(), v); return e },
	} {
		v := maps.Clone(valid)
		calls = 0
		if prepay(v) == nil || calls != 1 || !maps.Equal(v, valid) {
			t.Error("prepay mutated input or retried")
		}
		for key, value := range map[string]any{"p0_Version": "1.0", "p1_MerchantNo": "other", "p2_OrderNo": " ORDER ", "unknown": true, "hmac": "external", "p3_Amount": 1.20, "p5_ProductName": "", "qa_TradeMerchantNo": ""} {
			v := maps.Clone(valid)
			v[key] = value
			calls = 0
			if prepay(v) == nil || calls != 0 {
				t.Errorf("%s reached transport", key)
			}
		}
	}
}
