package gopaycli

import (
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/go-pay/gopay/yeepay"
)

func TestYeePayInvalidExamples(t *testing.T) {
	for _, name := range []string{"order-query", "yjzf-firstpay", "recharge-query", "trade-close", "account-balance-query"} {
		c := exampleCall(t, "yeepay "+name)
		c.args["app-key"] = "illegal app"
		if err := c.prepare(c); err == nil {
			t.Error("invalid YOP application", name)
		}
	}
	for _, name := range []string{"yjzf-firstpay", "yjzf-bindpay", "yjzf-sendsms", "yjzf-confirm"} {
		c := exampleCall(t, "yeepay "+name)
		c.body = []byte(`{"token":"demo"}`)
		if err := c.prepare(c); err == nil {
			t.Error("incomplete YJZF request", name)
		}
	}
	c := exampleCall(t, "yeepay yjzf-confirm")
	c.args["request-no"] = "OTHER"
	if c.prepare(c) == nil {
		t.Error("changed YJZF reference")
	}
	c = exampleCall(t, "yeepay order-query")
	c.args["transaction"] = "bad id"
	if c.prepare(c) == nil {
		t.Error("invalid transaction ID")
	}
	for _, tc := range []struct{ name, body string }{
		{"payout-submit", `{"comments":"incomplete"}`}, {"cashier-order", `{"unexpected":"x"}`}, {"cashier-order", `{"returnUrl":"http://shop.invalid"}`},
	} {
		v := exampleCall(t, "yeepay "+tc.name)
		v.body = []byte(tc.body)
		if v.prepare(v) == nil {
			t.Error("invalid order accepted", tc.name)
		}
	}
	for _, name := range []string{"trade-close", "yjzf-firstpay", "account-balance-query"} {
		v := exampleCall(t, "yeepay "+name)
		v.name = "unsupported"
		if v.prepare(v) == nil {
			t.Error("unsupported request", name)
		}
	}
	recharge := exampleCall(t, "yeepay recharge-query")
	recharge.kind = routed
	if recharge.prepare(recharge) == nil {
		t.Error("unsupported recharge operation")
	}
	if _, err := yeeYJZFEvidence([]byte(`{"code":"FAILED"}`), ""); !errors.Is(err, yeepay.ErrGateway) {
		t.Error(err)
	}
	if _, err := yeeYJZFEvidence([]byte(`{"code":"CAS00000","recordId":"OTHER"}`), "REQ"); !errors.Is(err, yeepay.ErrIdentity) {
		t.Error(err)
	}
}

func TestYeePayMissingProof(t *testing.T) {
	t.Setenv("GOPAY_YEEPAY_APP_KEY", "APP")
	t.Setenv("GOPAY_YEEPAY_MERCHANT_PRIVATE_KEY", "bad")
	t.Setenv("GOPAY_YEEPAY_PLATFORM_PUBLIC_KEY", "bad")
	for _, name := range []string{"order-query", "account-balance-query", "trade-close", "yjzf-firstpay"} {
		expectNoEvidence(t, exampleCall(t, "yeepay "+name))
	}
	gatewayKeys(t, "YEEPAY")
	for _, name := range []string{"order-notify", "refund-notify", "payout-notify"} {
		expectNoEvidence(t, exampleCall(t, "yeepay "+name))
	}
	unknown := exampleCall(t, "yeepay order-query")
	unknown.name = "unsupported"
	expectNoEvidence(t, unknown)
	for _, name := range []string{"payout-submit", "payout-query", "cashier-order", "aggregate-prepay", "refund-submit", "refund-query", "yjzf-firstpay"} {
		t.Run(name, func(t *testing.T) {
			c := exampleCall(t, "yeepay "+name)
			if ev, err := executeFixture(t, c, func(r *http.Request) *http.Response { return reply(r, "invalid") }); err == nil || ev.Outcome != "" {
				t.Error("unsigned reply", name)
			}
		})
	}
}

func TestYeePayOrderLaunchReceipt(t *testing.T) {
	for _, raw := range []string{
		`{"code":"00000","uniqueOrderNo":"Y","prePayTn":false}`,
		`{"code":"ERROR","uniqueOrderNo":"Y","cashierUrl":"https://cash.invalid"}`,
		`{"code":"00000","uniqueOrderNo":" ","cashierUrl":"https://cash.invalid"}`,
		`{"code":"00000","uniqueOrderNo":"Y","prePayTn":"private"}`,
	} {
		if ev, err := yeeOrderReceipt("yeepay cashier-order", []byte(raw)); !errors.Is(err, yeepay.ErrIdentity) || ev.Outcome != "" || ev.launch != nil {
			t.Error("malformed or cross-product receipt exposed a launch credential")
		}
	}
	raw := []byte(`{"code":"00000","uniqueOrderNo":"Y","prePayTn":"aggregate","cashierUrl":"https://cash.invalid"}`)
	for name, key := range map[string]string{"cashier-order": "cashierUrl", "aggregate-prepay": "prePayTn"} {
		ev, err := yeeOrderReceipt("yeepay "+name, raw)
		if err != nil || ev.Outcome != "accepted" || ev.Transaction != "Y" || len(ev.launch) != 1 || ev.launch[key] == "" {
			t.Error("wrong launch receipt", name)
		}
	}
}

func TestYeePaySignedOriginalMismatch(t *testing.T) {
	_, p := gatewayKeys(t, "YEEPAY")
	t.Setenv("GOPAY_YEEPAY_APP_KEY", "APP")
	for _, tc := range []struct{ name, result string }{
		{"order-query", `{"code":"OPR00000","status":"SUCCESS","merchantNo":"DEMO","orderId":"ORDER01","orderAmount":"0.01","uniqueOrderNo":"OTHER"}`},
		{"payout-submit", `{"returnCode":"UA00000","requestNo":"REQ01","orderNo":"Y","status":"REQUEST_ACCEPT","isReversed":true}`},
		{"cashier-order", `{"code":"00000","uniqueOrderNo":"Y","cashierUrl":"https://cash.yeepay.com/cashier/uc?token=demo","prePayTn":false}`},
		{"refund-submit", `{"code":"OPR00000","status":"SUCCESS","merchantNo":"DEMO","orderId":"ORDER01","refundRequestId":"REF01","refundAmount":"0.01","uniqueRefundNo":false}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := exampleCall(t, "yeepay "+tc.name)
			if tc.name == "order-query" {
				c.args["transaction"] = "OTHER_TX"
			}
			ev, err := executeFixture(t, c, func(req *http.Request) *http.Response {
				raw := `{"state":"SUCCESS","result":` + tc.result + `}`
				r := reply(req, raw)
				r.Header.Set("X-Yop-Sign", sign256(t, p, raw, base64.RawURLEncoding))
				return r
			})
			if err == nil || ev.Outcome != "" || strings.Contains(err.Error(), "token=") {
				t.Error("malformed signed response was accepted", tc.name)
			}
		})
	}
}
