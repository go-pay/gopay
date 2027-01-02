package huiju

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestAggregateDetailOriginal(t *testing.T) {
	c := New("M", "fixture-secret", true)
	original := AggregateOrder{OrderNo: "O", TrxNo: "TX", FrpCode: "ALIPAY_NATIVE", Amount: "1.00"}
	var body string
	calls := 0
	c.SetHTTPClient(&http.Client{Transport: queryFixtureTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.ParseForm() != nil || len(r.PostForm) != 4 || r.PostForm.Get("p2_OrderNo") != "O" {
			t.Fatal("unexpected query fields")
		}
		return &http.Response{StatusCode: 200, Request: r, Body: io.NopCloser(strings.NewReader(body))}, nil
	})})
	wire := func(status, code, amount, tx, product, fee, settlement string, notice bool) string {
		data := map[string]string{"r0_Version": "2.6", "r1_MerchantNo": "M", "r2_OrderNo": "O", "r3_Amount": amount, "ro_SettleAmount": settlement}
		source := "2.6MO" + amount
		if notice {
			data["r4_Cur"], data["r6_Status"], data["r7_TrxNo"], data["rj_Fee"], data["rk_FrpCode"] = "1", status, tx, fee, product
			source += "1" + status + tx + fee + product
		} else {
			data["r5_TrxNo"], data["r7_Fee"], data["r8_FrpCode"], data["ra_Status"], data["rb_Code"] = tx, fee, product, status, code
			source += tx + fee + product + status + code
		}
		data["hmac"] = unionFixtureSign(source + settlement)
		b, _ := json.Marshal(data)
		return string(b)
	}
	for _, tc := range []struct {
		status, amount, tx, product, fee, settlement string
		query, notice                                bool
	}{
		{"100", "1.00", "TX", "ALIPAY_NATIVE", "0.02", "0.98", true, true},
		{"101", "1.0", "TX", "ALIPAY_NATIVE", "", "", true, true},
		{"102", "1.00", "TX", "ALIPAY_NATIVE", "", "", true, false},
		{"105", "1.00", "TX", "ALIPAY_NATIVE", "", "", true, false},
		{"999", "1.00", "TX", "ALIPAY_NATIVE", "", "", false, false},
		{"100", "1.01", "TX", "ALIPAY_NATIVE", "", "", false, false},
		{"100", "1.00", "OTHER", "ALIPAY_NATIVE", "", "", false, false},
		{"100", "1.00", "TX", "WEIXIN_NATIVE", "", "", false, false},
		{"100", "1.00", "TX", "ALIPAY_NATIVE", "-1", "", false, false},
		{"100", "1.00", "TX", "ALIPAY_NATIVE", "0.001", "", false, false},
		{"100", "1.00", "TX", "ALIPAY_NATIVE", "0.01", "1.01", false, false},
	} {
		response := func(notice bool) string {
			return wire(tc.status, "100", tc.amount, tc.tx, tc.product, tc.fee, tc.settlement, notice)
		}
		body = response(false)
		r, err := c.AggregateQueryDetail(t.Context(), original)
		if (err == nil) != tc.query || (r != nil) != tc.query {
			t.Error("query mismatch", tc.status, err)
		}
		r, err = c.VerifyPaymentNotifyDetail(t.Context(), []byte(response(true)), original)
		if (err == nil) != tc.notice || (r != nil) != tc.notice {
			t.Error("notification mismatch", tc.status, err)
		}
	}
	body = wire("", "110", "", "", "", "", "", false)
	var problem *AggregateError
	if r, err := c.AggregateQueryDetail(t.Context(), original); r != nil || !errors.As(err, &problem) || problem.Code != "110" {
		t.Error("lost signed business response")
	}
	before := calls
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.AggregateQueryDetail(ctx, original); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	for _, bad := range []AggregateOrder{{OrderNo: "O", Amount: "0.00"}, {OrderNo: "O", Amount: "1.00", TrxNo: strings.Repeat("t", 61)}, {OrderNo: "O", Amount: "1.00", FrpCode: "bad value"}} {
		if _, err := c.AggregateQueryDetail(t.Context(), bad); !errors.Is(err, ErrInput) {
			t.Error(err)
		}
		if _, err := c.VerifyPaymentNotifyDetail(t.Context(), nil, bad); !errors.Is(err, ErrInput) {
			t.Error(err)
		}
	}
	if calls != before {
		t.Error("failed preflight reached gateway")
	}
}
