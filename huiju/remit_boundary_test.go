package huiju

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestRemitReceiptEvidence(t *testing.T) {
	f := newFixtureGateway(t)
	x := RemitRequest{OrderNo: "O", AccountNo: "fixture-account", Name: "fixture-holder", Amount: "1.00", AccountType: "201", Use: "209", Description: "fixture"}
	for _, tc := range []struct {
		code, biz, data string
		hasData         bool
	}{
		{"SUCCESS", "JS000000", `{"merchant_order_no":"O","status":"201"}`, true},
		{"FAIL", "JS100006", "", false},
		{"FAIL", "JS100006", "null", false},
		{"FAIL", "JS100006", "{}", false},
		{"FAIL", "JS100006", `{"merchant_order_no":"O","status":"201"}`, true},
		{"UNKNOWN", "JS200000", `{"other":"data"}`, true},
	} {
		raw := f.sign(t, tc.data, map[string]string{"resp_code": tc.code, "biz_code": tc.biz, "version": "2.0", "biz_msg": "private-message"})
		expected := fmt.Sprintf("%x", sha256.Sum256(raw))
		c, err := f.client.WithTransport(queryFixtureTransport(func(req *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Request: req, Body: io.NopCloser(strings.NewReader(string(raw)))}, nil
		}))
		if err != nil {
			t.Fatal(err)
		}
		r, err := c.SubmitRemit(t.Context(), x)
		if tc.code == "SUCCESS" {
			if err != nil || r == nil || r.ResponseSHA256 != expected || r.Status != "201" {
				t.Fatal("receipt evidence", err)
			}
		} else {
			var refusal *RemitError
			if !errors.As(err, &refusal) || r != nil || refusal.ResponseSHA256 != expected || refusal.HasData != tc.hasData ||
				refusal.ResponseCode != tc.code || refusal.BusinessCode != tc.biz || strings.Contains(err.Error(), "private-message") {
				t.Fatal("lost signed refusal context", err)
			}
		}
		b, err := json.Marshal([]any{r, err})
		if err != nil || strings.Contains(string(b), expected) || strings.Contains(string(b), "private-message") || strings.Contains(string(b), "HasData") {
			t.Fatal("sensitive receipt escaped")
		}
	}
}

func TestRemitResultBoundaries(t *testing.T) {
	f := newFixtureGateway(t)
	c := f.client
	x := RemitRequest{OrderNo: "O", AccountNo: "fixture-account", Name: "fixture-holder", Amount: "1.00", AccountType: "201", Use: "209", Description: "fixture"}
	for _, invalid := range []func(*RemitRequest){
		func(v *RemitRequest) { v.CallbackURL = "https://fixture.invalid/q?unsafe=1" },
		func(v *RemitRequest) { v.Use = "999" },
	} {
		bad := x
		invalid(&bad)
		if r, err := c.QueryRemit(t.Context(), bad); r != nil || !errors.Is(err, ErrInput) {
			t.Error("invalid query sent", err)
		}
		if r, err := c.VerifyRemitNotify(t.Context(), nil, bad); r != nil || !errors.Is(err, ErrInput) {
			t.Error("invalid instruction", err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.QueryRemit(ctx, x); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	if r, err := c.VerifyRemitNotify(t.Context(), []byte("{}"), x); r != nil || err == nil {
		t.Error("unsigned notification accepted")
	}
	if _, err := c.remitResult(t.Context(), nil, MethodRemit, x); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	if _, err := c.remitResult(t.Context(), &FastpayResp{Raw: "{}", Method: MethodRemitQuery}, MethodRemit, x); !errors.Is(err, ErrIdentity) {
		t.Error(err)
	}
	for _, meta := range []map[string]string{{"version": "1.0"}, {"method": MethodRemitQuery}, {"resp_code": "SUCCESS"}} {
		if v, err := c.VerifyRemitNotify(t.Context(), f.sign(t, `{"merchant_order_no":"O","status":"205"}`, meta), x); v != nil || !errors.Is(err, ErrIdentity) {
			t.Error("invalid envelope", err)
		}
	}
	for _, data := range []string{`{"merchant_order_no":"O","status":"214"}`, `{"merchant_order_no":"O","status":"204","err_code":"300002015"}`} {
		if v, err := c.VerifyRemitNotify(t.Context(), f.sign(t, data, nil), x); v != nil || err == nil {
			t.Error("ambiguous status accepted")
		}
	}
	r := &FastpayResp{Raw: "{}", RespCode: "SUCCESS", BizCode: "JS000000", Data: map[string]any{"merchant_order_no": "O"}, DataRaw: `{"merchant_order_no":"O","status":"205","paid_amount":"1.00","fee":"0.00","platform_serial_no":"JP","complete_time":"2026-10-11 12:13:14"}`}
	if _, err := c.remitResult(ctx, r, MethodRemitQuery, x); !errors.Is(err, context.Canceled) {
		t.Error("recipient verification ignored cancellation", err)
	}
}
