package huiju

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"testing"

	"github.com/go-pay/gopay/internal/paywire"
)

func TestLegacyHTTPBoundary(t *testing.T) {
	for _, pair := range [][2]string{{"", "key"}, {"M", " "}, {" M", "key"}, {"M", "key "}} {
		if v, err := NewClient(pair[0], pair[1], true); v != nil || err == nil {
			t.Error("bad merchant configuration accepted")
		}
	}
	var empty *JoinClient
	if empty.WithContext(t.Context()) != nil {
		t.Fatal("nil client acquired a context")
	}
	if _, err := empty.send("", "", nil); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	if _, err := empty.UniPayApi(nil); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	c := New("M", "fixture-secret", false)
	if _, err := c.WithHTTPClient(nil); err == nil {
		t.Fatal("nil HTTP client accepted")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.WithContext(ctx).send("", "", nil); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	if _, err := c.send(":invalid", "", nil); err == nil {
		t.Error("invalid URL accepted")
	}
	if _, err := c.OnlinePay(BodyMap{"x": "y"}); !errors.Is(err, ErrInput) {
		t.Error("test client used live gateway", err)
	}
	if _, err := c.LegacyClose(t.Context(), "ORDER", "ALIPAY_H5", ""); !errors.Is(err, paywire.ErrEndpoint) {
		t.Error(err)
	}
	c.SetBaseURL("http://untrusted.invalid")
	if _, err := c.OnlinePay(BodyMap{"x": "y"}); !errors.Is(err, paywire.ErrEndpoint) {
		t.Error(err)
	}
	if _, err := c.postJSON("https://example.invalid", BodyMap{"bad": func() {}}); err == nil {
		t.Error("unsupported JSON value accepted")
	}
	if _, err := c.legacyFormWithSigner("bad", BodyMap{"a": "b"}, nil, nil); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	for _, bad := range []BodyMap{nil, {"hmac": "forged"}, {"p1_MerchantNo": "other"}, {"p3_Amount": 1.01}} {
		if v, err := c.OnlinePay(bad); v != nil || err == nil {
			t.Error("invalid form accepted")
		}
	}
	if _, err := c.QueryOrder(nil); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	if _, err := c.QueryRefund(nil); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	if _, err := c.Refund(BodyMap{"p2_OrderNo": "O", "p3_RefundOrderNo": "R", "p4_RefundAmount": "0.00"}); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	for _, bad := range []string{" T", "T\nX", strings.Repeat("x", 51)} {
		if err := ValidateLegacyClose("O", "ALIPAY_H5", bad); !errors.Is(err, ErrInput) {
			t.Error(err)
		}
	}
	if _, err := empty.LegacyClose(t.Context(), "O", "ALIPAY_H5", ""); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
}

func TestLegacyLaunchAndStatusErrors(t *testing.T) {
	c := New("M", "fixture-secret", false)
	c.SetBaseURL("https://merchant.invalid/")
	var logs bytes.Buffer
	c.logf("disabled")
	c.SetLogger(log.New(&logs, "", 0))
	c.logf("enabled")
	calls := 0
	c.SetHTTPClient(&http.Client{Transport: queryFixtureTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Host != "merchant.invalid" || r.Method != http.MethodPost || r.ParseForm() != nil || r.PostForm.Get("p1_MerchantNo") != "M" {
			t.Fatal("wrong test endpoint or form")
		}
		status, body := http.StatusServiceUnavailable, "private bank message"
		if r.URL.Path == "/gateway/gateway_init.action" {
			if !strings.EqualFold(r.PostForm.Get("hmac"), unionFixtureSign("MORDER")) {
				t.Fatal("wrong gateway signature")
			}
			status, body = http.StatusOK, "<form></form>"
		}
		return &http.Response{StatusCode: status, Request: r, Body: io.NopCloser(strings.NewReader(body))}, nil
	})})
	input := BodyMap{"p2_OrderNo": "ORDER"}
	if page, err := c.OnlinePay(input); err != nil || string(page) != "<form></form>" || len(input) != 1 {
		t.Fatal("launch form changed", err)
	}
	var gateway *GatewayHTTPError
	if _, err := c.Refund(BodyMap{"p2_OrderNo": "ORDER", "p3_RefundOrderNo": "R", "p4_RefundAmount": "0.01"}); !errors.As(err, &gateway) || gateway.StatusCode != 503 || strings.Contains(err.Error(), "private") {
		t.Fatal("unexpected HTTP failure", err)
	}
	if _, err := c.LegacyClose(t.Context(), "ORDER", "ALIPAY_H5", ""); !errors.As(err, &gateway) {
		t.Error(err)
	}
	if calls != 3 || logs.String() != "enabled\n" {
		t.Fatal("unexpected retry or sensitive logs")
	}
}

func TestLegacySignedOriginalMismatches(t *testing.T) {
	for _, field := range []string{"r2_OrderNo", "r3_Amount", "r4_Cur", "r6_FrpCode", "r4_RefundAmount"} {
		t.Run(field, func(t *testing.T) {
			c := New("M", "fixture-secret", true)
			form := prepayFixture(TradeType_Ali_H5)
			c.SetHTTPClient(&http.Client{Transport: queryFixtureTransport(func(r *http.Request) (*http.Response, error) {
				values := map[string]string{"r0_Version": "2.6", "r1_MerchantNo": "M", "r2_OrderNo": form.Get("p2_OrderNo"), "r3_Amount": form.Get("p3_Amount"), "r4_Cur": "1", "r5_Mp": form.Get("p7_Mp"), "r6_FrpCode": TradeType_Ali_H5, "r7_TrxNo": "P", "ra_Code": "100"}
				fields := unionPrepayFields
				if field == "r4_RefundAmount" {
					fields = legacyRefundResponseFields
					values = map[string]string{"r0_Version": "2.3", "r1_MerchantNo": "M", "r2_OrderNo": "ORDER", "r3_RefundOrderNo": "R", "ra_Status": "100", "rb_Code": "100"}
				}
				values[field] = "9999.99"
				return &http.Response{StatusCode: 200, Request: r, Body: io.NopCloser(strings.NewReader(legacyResponseBody(fields, values)))}, nil
			})})
			if field == "r4_RefundAmount" {
				if v, err := c.Refund(BodyMap{"p2_OrderNo": "ORDER", "p3_RefundOrderNo": "R", "p4_RefundAmount": "0.01"}); v != nil || !errors.Is(err, ErrIdentity) {
					t.Error("foreign refund accepted", err)
				}
			} else if v, err := c.UniPayApi(form); v != nil || !errors.Is(err, ErrIdentity) {
				t.Error("foreign prepay accepted", err)
			}
		})
	}
}
