package gopaycli

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/go-pay/gopay/huiju"
)

func TestJoinPayAgreementProof(t *testing.T) {
	_, p := gatewayKeys(t, "HUIJU")
	for _, tc := range []struct {
		state, tx, want string
		exit            int
	}{
		{"01", "JP", "pending", 0}, {"03", "JP", "failed", 3}, {"01", "OTHER", "unknown", 4},
	} {
		args := strings.Fields("huiju agreement-query --merchant-no M --order-no A --operation sign --transaction " + tc.tx)
		fields := map[string]string{"mch_order_no": "A", "jp_order_no": "JP", "op_type": "01", "status": tc.state, "create_time": joinWhen}
		res := online(t, args, "", func(r *http.Request) *http.Response { return reply(r, joinEnvelope(t, p, asJSON(t, fields), true, "")) }, tc.exit)
		if res.Outcome != tc.want || res.ReceiptSaved {
			t.Error("unverified agreement", tc.tx, res.Outcome)
		}
	}
	for _, name := range []string{"agreement-gw-sign", "agreement-unsign", "face-apply"} {
		c := exampleCall(t, "huiju "+name)
		c.args["merchant-no"] = "M"
		if ev, err := executeFixture(t, c, func(r *http.Request) *http.Response { return reply(r, "invalid") }); err == nil || ev.Outcome != "" || ev.launch != nil {
			t.Error("unsigned launch or unbind", name)
		}
	}
	c := exampleCall(t, "huiju agreement-gw-sign")
	c.args["merchant-no"] = "M"
	if ev, err := executeFixture(t, c, func(r *http.Request) *http.Response {
		return reply(r, challengeBody(t, p, "FAIL", `{"mch_order_no":"ORDER01"}`))
	}); !errors.Is(err, huiju.ErrIdentity) || ev.launch != nil {
		t.Error("signed refusal", err)
	}
	for _, status := range []string{"P2000", "P6000"} {
		ev, err := fastpayReceipt(&huiju.FastpayResp{RespCode: "SUCCESS", BizCode: "JS000000", Data: map[string]any{"jp_order_no": "T", "order_status": status}})
		if err != nil || status == "P6000" && ev.Outcome != "cancelled" || status == "P2000" && ev.Outcome != "failed" {
			t.Error("incorrect outcome", status)
		}
	}
}

func TestJoinPayPrivateCredentials(t *testing.T) {
	_, p := gatewayKeys(t, "HUIJU")
	for _, tc := range []struct{ name, raw string }{
		{"face-apply", `{"mch_order_no":"ORDER01","face_trx_no":"TX/1","face_url":"https://face.invalid/"}`},
		{"face-query", `{"mch_order_no":"ORDER01","face_trx_no":"TX/1","status":"100","used_status":"0"}`},
	} {
		c := exampleCall(t, "huiju "+tc.name)
		c.args["merchant-no"] = "M"
		ev, err := executeFixture(t, c, func(r *http.Request) *http.Response { return reply(r, joinEnvelope(t, p, tc.raw, true, "")) })
		if !errors.Is(err, huiju.ErrIdentity) || ev.launch != nil || ev.receipt != nil {
			t.Error("unsafe face reference", tc.name, err)
		}
	}
	a := fastpayArgs("fastpay", "notify")
	invoke(t, runner{}, a, joinEnvelope(t, p, strings.Replace(joinOrder, `"O"`, `"OTHER"`, 1), false, ""), 4)
	c := exampleCall(t, "huiju netbank-prepay")
	if err := c.prepare(c); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if data, err := c.issueFile(ctx, nil); !errors.Is(err, context.Canceled) || data != nil {
		t.Error("cancelled form", err)
	}
}

func TestJoinPaySMSOriginalReceipt(t *testing.T) {
	c := exampleCall(t, "huiju direct-pay-sms")
	if err := c.prepare(c); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"relative", privateDir(t)} {
		if markSMSChallenge(dir, c) == nil {
			t.Error("continued without an initial reservation")
		}
	}
	_, p := gatewayKeys(t, "HUIJU")
	for _, trade := range []string{"", "SHOP"} {
		c := exampleCall(t, "huiju direct-pay-sms")
		c.args["merchant-no"], c.args["trade-merchant-no"] = "M", trade
		fields := map[string]string{"mch_order_no": "ORDER01", "jp_order_no": "JP", "order_status": "P1000", "order_amount": "0.01", "order_desc": c.args["product-name"], "mch_no_trade": "SHOP"}
		ev, err := executeFixture(t, c, func(r *http.Request) *http.Response { return reply(r, joinEnvelope(t, p, asJSON(t, fields), true, "")) })
		if trade == "" {
			if !errors.Is(err, huiju.ErrIdentity) || ev.receipt != nil {
				t.Error("receipt for a different reporting merchant", err)
			}
		} else if err != nil || ev.receipt["mch_no_trade"] != trade {
			t.Error("missing reporting merchant", err)
		}
	}
	raw := joinEnvelope(t, p, `{"mch_order_no":"ORDER01","jp_order_no":"JP","order_status":"P1000"}`, true, "")
	sign := exampleCall(t, "huiju agreement-sign-sms")
	sign.args["merchant-no"] = "M"
	// A bank payment reference belongs to a payment notification, never an SMS receipt.
	paid := `{"mch_order_no":"ORDER01","jp_order_no":"JP","order_status":"P1000","bank_trx_no":"BANK"}`
	if ev, err := executeFixture(t, sign, func(r *http.Request) *http.Response {
		return reply(r, joinEnvelope(t, p, paid, true, ""))
	}); !errors.Is(err, huiju.ErrIdentity) || ev.receipt != nil {
		t.Error("payment evidence accepted as SMS", err)
	}
	makeCall := func() *call {
		c := exampleCall(t, "huiju agreement-sms-sign")
		c.args["merchant-no"] = "M"
		c.body = []byte(confirmInput)
		c.attachments["sms-file"] = []byte(asJSON(t, map[string]string{"mch_no": "M", "method": huiju.MethodAgreementSignSms, "mch_order_no": "ORDER01", "mch_req_time": joinWhen, "jp_order_no": "JP", "response_base64": base64.StdEncoding.EncodeToString([]byte(raw))}))
		return c
	}
	bad := makeCall()
	bad.attachments["sms-file"] = []byte(strings.Replace(string(bad.attachments["sms-file"]), joinWhen, "invalid", 1))
	if bad.prepare(bad) == nil {
		t.Error("accepted invalid original timestamp")
	}
	bad = makeCall()
	bad.body = []byte(`{"sms_code":""}`)
	if bad.prepare(bad) == nil {
		t.Error("accepted missing SMS code")
	}
	t.Run("no key", func(t *testing.T) {
		t.Setenv("GOPAY_HUIJU_MERCHANT_PRIVATE_KEY", "")
		expectNoEvidence(t, makeCall())
	})
	for _, wire := range []string{"invalid", joinEnvelope(t, p, `{"mch_order_no":"ORDER01","jp_order_no":"OTHER","order_status":"P1000","sign_no":"private-token"}`, true, ""), joinEnvelope(t, p, `{"mch_order_no":"ORDER01","jp_order_no":"JP","order_status":"P1000"}`, true, "")} {
		ev, err := executeFixture(t, makeCall(), func(r *http.Request) *http.Response { return reply(r, wire) })
		if err == nil || ev.Outcome != "" || ev.receipt != nil {
			t.Error("SMS receipt without a matching sign instruction")
		}
	}
}

func TestJoinPayAgreementReceiptRequiresCredential(t *testing.T) {
	c := exampleCall(t, "huiju agreement-sms-sign")
	c.Product = huiju.MethodAgreementSignSms
	r := &huiju.FastpayResp{RespCode: "SUCCESS", BizCode: "JS000000", Data: map[string]any{"order_status": "P1000", "jp_order_no": "JP"}}
	for _, sign := range []any{nil, "", false} {
		r.Data["sign_no"] = sign
		if ev, err := c.confirmationReceipt(r, "JP"); !errors.Is(err, huiju.ErrIdentity) || ev.receipt != nil || ev.Outcome != "" {
			t.Error("missing agreement credential accepted")
		}
	}
}
