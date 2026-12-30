package gopaycli

import (
	"strings"
	"testing"
)

func TestShouxinyiBankReturns(t *testing.T) {
	m, p := gatewayKeys(t, "SHOUXINYI")
	const args = " --merchant-id M --request-id R --transaction TX --amount-fen 100 --request-file -"
	for _, tc := range []struct{ product, serial, source, other string }{
		{"transfer", "serialNumber", "100#CNY#M#private-name#R#TX#SUCCESS#", "withdraw"},
		{"withdraw", "orderId", "100#CNY#M#TX#private-name#R#SUCCESS#", "transfer"},
	} {
		body, key := payEaseEnvelope(t, m, p, map[string]string{"merchantId": "M", "requestId": "R", tc.serial: "TX", "amount": "100", "currency": "CNY", "reason": "private-name", "status": "SUCCESS"}, tc.source)
		t.Setenv("GOPAY_SHOUXINYI_ENCRYPT_KEY", key)
		cmd := "shouxinyi " + tc.product + "-return-notify" + args
		v := invoke(t, runner{}, strings.Fields(cmd), body, 3)
		if v.Accepted || v.Sent || v.Live || v.Unknown || v.Outcome != "reversed" || !v.IsReversed || v.Transaction != "TX" || v.Status != "SUCCESS" || v.Mode != "verify" {
			t.Fatal("bank return classified as payout")
		}
		for _, wrong := range []string{tc.other + "-return-notify", "transfer-notify", "refund-notify", "payment-notify"} {
			got := invoke(t, runner{}, strings.Fields("shouxinyi "+wrong+args), body, 4)
			if got.Outcome != "unverified" || got.IsReversed || got.Sent {
				t.Error("wrong notification accepted")
			}
		}
		invoke(t, runner{}, strings.Fields(strings.Replace(cmd, "TX", "WRONG", 1)), body, 4)
		invoke(t, runner{}, strings.Fields(strings.Replace(cmd, "100", "101", 1)), body, 4)
		invoke(t, runner{}, strings.Fields(strings.Replace(cmd, "--transaction TX", "", 1)), body, 2)
		invoke(t, runner{}, strings.Fields(cmd+" --live"), body, 2)
	}
}
