package gopaycli

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/go-pay/gopay/huiju"
)

func TestJoinPayOriginalParameters(t *testing.T) {
	for _, tc := range []struct {
		name string
		args map[string]string
	}{
		{"aggregate-query", map[string]string{"sign-type": "unknown"}},
		{"aggregate-query", map[string]string{"sign-type": "RSA", "api-key-file": "api.key"}},
		{"aggregate-query", map[string]string{"sign-type": "MD5", "platform-public-key-file": "public.pem"}},
		{"aggregate-query", map[string]string{"product": "bad product"}},
		{"aggregate-query", map[string]string{"transaction": strings.Repeat("X", 61)}},
		{"refund-info", map[string]string{"version": "2.4"}},
		{"remit-query", map[string]string{"transaction": strings.Repeat("P", 31)}},
		{"fastpay-query", map[string]string{"transaction": "invalid id"}},
	} {
		c := exampleCall(t, "huiju "+tc.name)
		for k, v := range tc.args {
			c.args[k] = v
		}
		if c.prepare(c) == nil {
			t.Error("invalid original record", tc.name, tc.args)
		}
	}
	for _, name := range []string{"account-balance-query", "agreement-query", "direct-pay-sms", "direct-sms-pay"} {
		c := exampleCall(t, "huiju "+name)
		c.name = "huiju unsupported"
		if c.prepare(c) == nil {
			t.Error("unexpected command accepted", name)
		}
	}
}

func TestJoinPaySigningProfiles(t *testing.T) {
	t.Setenv("GOPAY_HUIJU_API_KEY", "")
	t.Setenv("GOPAY_HUIJU_MERCHANT_PRIVATE_KEY", "")
	t.Setenv("GOPAY_HUIJU_PLATFORM_PUBLIC_KEY", "")
	for _, name := range []string{"alipay-h5-form", "netbank-prepay"} {
		c := exampleCall(t, "huiju "+name)
		if err := c.prepare(c); err != nil {
			t.Fatal(name, err)
		}
		if data, err := c.issueFile(t.Context(), nil); err == nil || data != nil {
			t.Error("issued without a signing key", name)
		}
	}
	for _, name := range []string{"account-balance-query", "face-apply", "direct-pay-sms"} {
		expectNoEvidence(t, exampleCall(t, "huiju "+name))
	}
	rsa := exampleCall(t, "huiju aggregate-query")
	rsa.args["sign-type"] = "RSA"
	expectNoEvidence(t, rsa)
	t.Setenv("GOPAY_HUIJU_MERCHANT_PRIVATE_KEY", "broken")
	t.Setenv("GOPAY_HUIJU_PLATFORM_PUBLIC_KEY", "broken")
	expectNoEvidence(t, rsa)
	expectNoEvidence(t, exampleCall(t, "huiju remit-query"))
	t.Setenv("GOPAY_HUIJU_API_KEY", "fixture-secret")
	c := exampleCall(t, "huiju account-balance-query")
	if _, err := c.legacyClient(nil); err == nil {
		t.Error("missing merchant")
	}
	gatewayKeys(t, "HUIJU")
	if client, err := rsa.aggregateClient("RSA", nil); err != nil || client == nil {
		t.Error("valid RSA profile", err)
	}
	for _, name := range []string{"aggregate-query", "funds-query"} {
		c := exampleCall(t, "huiju "+name)
		if err := c.prepare(c); err != nil {
			t.Fatal(err)
		}
		c.name = "huiju unsupported"
		if ev, err := c.execute(t.Context(), nil); err == nil || ev.Outcome != "" {
			t.Error("unknown route", name)
		}
	}
}

func TestJoinPayRefundUnconfirmed(t *testing.T) {
	t.Setenv("GOPAY_HUIJU_API_KEY", "fixture-secret")
	for _, tc := range []struct{ name, raw, canonical string }{
		{"refund-info", "invalid", ""},
		{"refund-info", `{"r0_Version":"2.3","r1_MerchantNo":"DEMO","r2_OrderNo":"ORDER01","r3_OrderAmount":2.00,"r5_RemainOrderAmount":"2.00","r7_RefundInfo":"[]","rb_Code":"100"}`, "2.3DEMOORDER012.002.00[]100"},
		{"refund-submit", `{"r0_Version":"2.4","r1_MerchantNo":"DEMO","r2_OrderNo":"ORDER01","r3_RefundOrderNo":"REF01","r4_RefundAmount":"0.01","rb_Code":"110"}`, "2.4DEMOORDER01REF010.01110"},
	} {
		c := exampleCall(t, "huiju "+tc.name)
		ev, err := executeFixture(t, c, func(r *http.Request) *http.Response {
			if tc.canonical == "" {
				return reply(r, tc.raw)
			}
			return reply(r, joinReply(t, tc.raw, tc.canonical))
		})
		if err == nil || ev.Outcome != "" || ev.RecordCount != nil || tc.canonical != "" && !errors.Is(err, huiju.ErrIdentity) {
			t.Error(tc.name, err)
		}
	}
	for status, want := range map[string]string{"100": "succeeded", "101": "failed", "102": "pending", "105": "closed", "110": ""} {
		ev := aggregateStatus(status, "TX", "100")
		if ev.Outcome != want || ev.Transaction != "TX" || ev.Status != status {
			t.Error("aggregate status", status)
		}
	}
}
