package gopaycli

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/go-pay/gopay"
	"github.com/go-pay/gopay/huifu"
)

func TestHuifuCredentialAndTransportFailures(t *testing.T) {
	for _, bad := range []string{"", "bad-key"} {
		t.Setenv("GOPAY_HUIFU_PLATFORM_PUBLIC_KEY", bad)
		t.Setenv("GOPAY_HUIFU_MERCHANT_PRIVATE_KEY", bad)
		for _, name := range []string{"balance-query", "card-query", "v4-query", "quickpay-frontpay", "withhold-pay", "settlement-notify", "settlement-query", "encashment-submit", "quickpay-query", "quickpay-sms", "quickpay-confirm", "quickpay-notify"} {
			c := exampleCall(t, "huifu "+name)
			c.attachments["sms-file"] = []byte(demoHuifuReceipt(t))
			expectNoEvidence(t, c)
		}
	}
	gatewayKeys(t, "HUIFU")
	unverified := exampleCall(t, "huifu quickpay-notify")
	unverified.attachments["sms-file"] = []byte(demoHuifuReceipt(t))
	expectNoEvidence(t, unverified)
	t.Setenv("GOPAY_HUIFU_RSA_ENCRYPT_PUBLIC_KEY", "")
	expectNoEvidence(t, exampleCall(t, "huifu surrogate-submit"))
	for _, name := range []string{"quickpay-frontpay", "withhold-pay", "card-query"} {
		c := exampleCall(t, "huifu "+name)
		if ev, err := executeFixture(t, c, func(r *http.Request) *http.Response { return reply(r, "invalid") }); err == nil || ev.Outcome != "" {
			t.Error("unsigned response accepted", name)
		}
	}
}

func TestHuifuSpecializedRequestValidation(t *testing.T) {
	for name, prepare := range map[string]func(*call) error{
		"balance-query": prepareHuifuBalance, "v4-query": prepareHuifuTrade, "card-query": prepareHuifuQuickbuckle, "quickpay-query": prepareHuifuQuickpay,
	} {
		c := exampleCall(t, "huifu "+name)
		c.name = "unsupported"
		if err := prepare(c); err == nil {
			t.Error("unknown operation accepted", name)
		}
	}
	if (&call{}).settlementSubmission() == nil {
		t.Error("unknown settlement accepted")
	}
	for _, name := range []string{"card-bind", "quickpay-frontpay", "withhold-pay", "quickpay-sms"} {
		c := exampleCall(t, "huifu "+name)
		c.body = []byte(`{"bad":true}`)
		if err := c.prepare(c); err == nil {
			t.Error("invalid payload accepted", name)
		}
	}
	card := exampleCall(t, "huifu card-query")
	card.body = []byte("[")
	if card.prepare(card) == nil {
		t.Fatal("malformed private card request accepted")
	}
	card = exampleCall(t, "huifu card-query")
	card.body = []byte(strings.Replace(string(card.body), `"DEMO"`, `"OTHER"`, 1))
	if err := card.prepare(card); err == nil {
		t.Error("another merchant accepted")
	}
	c := exampleCall(t, "huifu dm-amount-query")
	c.attachments["account-file"] = []byte(`{"acct_id":"bad id"}`)
	if c.prepare(c) == nil || c.accountFingerprint("") != "" {
		t.Error("invalid account fingerprint")
	}
	sms := exampleCall(t, "huifu quickpay-sms")
	sms.body = []byte(`{"req_seq_id":"OTHER"}`)
	if sms.prepare(sms) == nil {
		t.Error("reserved field accepted")
	}
	confirm := exampleCall(t, "huifu quickpay-confirm")
	confirm.attachments["sms-file"] = []byte(strings.Replace(demoHuifuReceipt(t), "e30=", "invalid", 1))
	if confirm.prepare(confirm) == nil {
		t.Error("invalid receipt accepted")
	}
	for _, path := range []string{huifu.QuickpayPayPath, huifu.OnlinePaymentQueryPath} {
		for _, id := range []string{"OTHER", "DEMO"} {
			c := &call{plan: plan{merchant: "DEMO"}}
			if c.prepareRoutedQuickpay(path, map[string]string{"huifu_id": id}) == nil {
				t.Error("missing transaction identity")
			}
		}
	}
}

func TestHuifuBindingResponseScope(t *testing.T) {
	c := call{command: command{kind: submit}, plan: plan{merchant: "M"}}
	original := gopay.BodyMap{"req_date": "20261201", "req_seq_id": "REQ"}
	for _, bad := range []map[string]any{{"huifu_id": "OTHER"}, {"huifu_id": "M", "req_date": "20261202"}, {"huifu_id": "M"}} {
		if _, err := c.huifuQuickbuckleEvidence(original, bad); err == nil {
			t.Error("unbound card evidence accepted")
		}
	}
	ev, err := c.huifuQuickbuckleEvidence(original, map[string]any{"huifu_id": "M", "resp_code": json.Number("901")})
	if err != nil || ev.Outcome != "failed" || ev.ReturnCode != "901" {
		t.Error("lost binding refusal", err)
	}
}

func TestHuifuSignedNegativeAcknowledgements(t *testing.T) {
	_, p := gatewayKeys(t, "HUIFU")
	signed := func(data string) string {
		return `{"data":` + data + `,"sign":"` + sign256(t, p, data, base64.StdEncoding) + `"}`
	}
	respond := func(data string) func(*http.Request) *http.Response {
		return func(r *http.Request) *http.Response { return reply(r, signed(data)) }
	}
	sms := strings.Replace(hfSMS, `"sms_send_stat":"P"`, `"sms_send_stat":"F"`, 1)
	ev, err := executeFixture(t, exampleCall(t, "huifu quickpay-sms"), respond(sms))
	if err != nil || ev.Outcome != "failed" || ev.receipt != nil {
		t.Error("SMS refusal issued a receipt", err)
	}
	missing := strings.Replace(hfSMS, `"user_huifu_id":"DEMO_USER",`, "", 1)
	if ev, err = executeFixture(t, exampleCall(t, "huifu quickpay-sms"), respond(missing)); err == nil || ev.receipt != nil {
		t.Error("incomplete receipt issued")
	}
	proof := []byte(strings.Replace(demoHuifuReceipt(t), "e30=", base64.StdEncoding.EncodeToString([]byte(signed(hfSMS))), 1))
	confirm := exampleCall(t, "huifu quickpay-confirm")
	confirm.attachments["sms-file"] = proof
	ev, err = executeFixture(t, confirm, respond(strings.Replace(hfConfirmation, `"trans_stat":"P"`, `"trans_stat":"F"`, 1)))
	if err != nil || ev.Outcome != "failed" {
		t.Error("failed confirmation", err)
	}
	for _, kind := range []string{"quickpay-sms-notify", "quickpay-notify"} {
		c := exampleCall(t, "huifu "+kind)
		c.attachments["sms-file"] = proof
		expectNoEvidence(t, c)
	}
	n := exampleCall(t, "huifu quickpay-sms-notify")
	n.attachments["sms-file"] = proof
	n.args["transaction"] = "APPLY"
	data := strings.NewReplacer("00000100", "00000000", "{", `{"product_id":"PRODUCT","order_type":"P",`).Replace(sms)
	n.body = []byte(asJSON(t, map[string]string{"resp_data": data, "sign": sign256(t, p, data, base64.StdEncoding)}))
	if ev, err = executeFixture(t, n, nil); err != nil || ev.Outcome != "failed" {
		t.Error("failed SMS notification", err)
	}
	ack := strings.NewReplacer(`"trans_stat":"S"`, `"trans_stat":"F"`, `"REQ"`, `"REQ01"`).Replace(hfSettlementAck)
	if ev, err = executeFixture(t, exampleCall(t, "huifu encashment-submit"), respond(ack)); err != nil || ev.Outcome != "failed" {
		t.Error("failed withdrawal", err)
	}
}
