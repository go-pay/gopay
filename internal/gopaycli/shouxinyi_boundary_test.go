package gopaycli

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/go-pay/gopay/shouxinyi"
)

func TestShouxinyiFailureBeforeNetwork(t *testing.T) {
	gatewayKeys(t, "SHOUXINYI")
	t.Setenv("GOPAY_SHOUXINYI_ENCRYPT_KEY", "")
	for _, name := range []string{"withdraw-notify", "payment-notify"} {
		expectNoEvidence(t, exampleCall(t, "shouxinyi "+name))
	}
	t.Setenv("GOPAY_SHOUXINYI_ENCRYPT_KEY", "invalid")
	if _, err := (&call{}).shouxinyiNotice(nil); err == nil {
		t.Fatal("unknown notification accepted")
	}
	if _, err := (&call{}).shouxinyiClient(nil); err == nil {
		t.Fatal("missing merchant accepted")
	}
	c := exampleCall(t, "shouxinyi payment-query")
	c.name = "shouxinyi other"
	expectNoEvidence(t, c)
	w := exampleCall(t, "shouxinyi withdraw-query")
	w.kind = routed
	expectNoEvidence(t, w)
	t.Setenv("GOPAY_SHOUXINYI_PLATFORM_PUBLIC_KEY", "invalid")
	expectNoEvidence(t, exampleCall(t, "shouxinyi payment-query"))
	t.Setenv("GOPAY_SHOUXINYI_MERCHANT_PRIVATE_KEY", "invalid")
	expectNoEvidence(t, exampleCall(t, "shouxinyi payment-query"))
	t.Setenv("GOPAY_SHOUXINYI_MERCHANT_PRIVATE_KEY", "")
	expectNoEvidence(t, exampleCall(t, "shouxinyi balance-query"))
}

func TestShouxinyiUnexpectedProviderReplies(t *testing.T) {
	gatewayKeys(t, "SHOUXINYI")
	for _, cmd := range []string{"payment-submit", "payment-query", "payment-cancel", "refund-submit", "refund-query", "transfer-submit", "transfer-query", "withdraw-submit", "balance-query", "balance-snapshot", "transfer-balance-query"} {
		t.Run(cmd, func(t *testing.T) {
			c := exampleCall(t, "shouxinyi "+cmd)
			ev, err := executeFixture(t, c, func(r *http.Request) *http.Response {
				if r.URL.Scheme != "https" || r.URL.Host != c.host || r.Method != "POST" {
					t.Error("unexpected gateway")
				}
				return reply(r, `{"data":"not an authenticated reply"}`)
			})
			if err == nil || ev.Outcome != "" || ev.Transaction != "" {
				t.Error("unsigned result produced evidence")
			}
		})
	}
}

func TestShouxinyiCLIOriginalGuard(t *testing.T) {
	c := exampleCall(t, "shouxinyi payment-query")
	c.args["transaction"] = "bad id"
	if c.prepare(c) == nil {
		t.Error("invalid transaction accepted")
	}
	c = exampleCall(t, "shouxinyi balance-query")
	c.name = "unsupported"
	if c.prepare(c) == nil {
		t.Error("unknown balance operation")
	}
	c = exampleCall(t, "shouxinyi payment-submit")
	c.body = []byte(strings.Replace(string(c.body), "192.0.2.1", "127.0.0.1", 1))
	if err := c.prepare(c); !errors.Is(err, shouxinyi.ErrInput) {
		t.Error("invalid client IP", err)
	}
	if sameInput([]any{"one"}, []any{}) || sameInput([]any{}, "") {
		t.Error("array shape changed")
	}
	c = exampleCall(t, "shouxinyi withdraw-query")
	c.attachments["account-file"] = []byte(`{"unexpected":"field"}`)
	if c.prepare(c) == nil {
		t.Error("unknown account metadata")
	}
}
