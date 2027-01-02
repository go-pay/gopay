package gopaycli

import (
	"crypto/rand"
	"errors"
	"net/http"
	"testing"

	"github.com/go-pay/gopay/huiju"
)

func TestRemitOriginalAndStatus(t *testing.T) {
	m, p := gatewayKeys(t, "HUIJU")
	key := rand.Text()[:16]
	sealed, err := huiju.RsaEncryptPKCS1(key, &m.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	encrypt := func(value string) string {
		s, err := huiju.AesECBEncrypt(value, key)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	account, name := encrypt("private-account"), encrypt("private-name")
	for _, tc := range []struct {
		status, tx, outcome string
		exit                int
	}{
		{"204", "T", "failed", 3}, {"208", "T", "cancelled", 3}, {"202", "T", "pending", 0}, {"205", "OTHER", "unknown", 4},
	} {
		fields := map[string]string{"merchant_order_no": "O", "platform_serial_no": "T", "status": tc.status, "paid_amount": "1.00", "fee": "0.00", "receiver_account_no": account, "receiver_name": name}
		if tc.status != "202" {
			fields["complete_time"] = joinWhen
		}
		args := append(remitArgs(), "--transaction", tc.tx)
		args[1] = "remit-query"
		res := online(t, args, remitBody, func(r *http.Request) *http.Response {
			return reply(r, joinEnvelope(t, p, asJSON(t, fields), true, sealed))
		}, tc.exit)
		if res.Outcome != tc.outcome || res.Accepted || res.Unknown != (tc.exit == 4) {
			t.Error("invalid original or status", tc.status, res.Outcome)
		}
	}
}

func TestBatchRemitRejectionAndFailure(t *testing.T) {
	_, p := gatewayKeys(t, "HUIJU")
	// V2.0.1 §7.8: an authenticated missing batch is a definite rejection.
	for _, tc := range []struct{ cmd, raw string }{
		{"query", `{"merchant_batch_no":"BATCH_1","batch_status":"204"}`},
		{"submit", `{"merchant_batch_no":"BATCH_1","status":"204","request_count":2,"request_amount":"3.05","accept_count":0,"accept_amount":"0.00"}`},
	} {
		res := online(t, batchArgs(tc.cmd), batchInput, func(r *http.Request) *http.Response {
			return reply(r, joinEnvelope(t, p, tc.raw, true, ""))
		}, 3)
		if res.Outcome != "rejected" || res.Accepted || res.Unknown || tc.cmd == "query" && res.Batch != nil {
			t.Error("incorrect batch rejection", tc.cmd)
		}
	}
	c := exampleCall(t, "huiju batch-remit-query")
	c.BatchSize = 2
	for _, count := range []huiju.FlexString{"invalid", "-1", "3", "9999999999999999999999999"} {
		if ev, err := c.batchResult(&huiju.BatchRemitResult{Status: "203", AcceptCount: count}); !errors.Is(err, huiju.ErrIdentity) || ev.Batch != nil {
			t.Error("unchecked count", count)
		}
	}
	ev, err := c.batchResult(&huiju.BatchRemitResult{Status: "203", AcceptCount: "2", AcceptAmount: "3.05", FailAmount: "3.05", Details: []huiju.BatchRemitDetailResult{{Status: "204"}, {Status: "208"}}})
	if err != nil || ev.Outcome != "failed" || ev.Batch.Failed != 2 || ev.Batch.FailedAmount != "3.05" {
		t.Error("no successful payments", err)
	}
}
