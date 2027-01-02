package shouxinyi

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/go-pay/gopay/shouxinyi/utils"
)

func samplePay() PayOrder {
	return PayOrder{
		RequestId: "R", OrderAmount: "100", OrderCurrency: "CNY", PaymentModeCode: "SCANCODE-WEIXIN_PAY-P2P",
		NotifyUrl: "https://shop.invalid/notice", CallbackUrl: "https://shop.invalid/return",
		ClientIp: "192.0.2.10", Timeout: "15",
		ProductDetails: []ProductDetail{{Name: "书", Quantity: 2, Amount: "50"}},
	}
}

func (f *merchantFixture) checkSignature(t *testing.T, fields map[string]json.RawMessage, source string) {
	t.Helper()
	var sig string
	if json.Unmarshal(fields["hmac"], &sig) != nil || utils.VerifySign(utils.Sha1(source), &f.merchant.PublicKey, sig) != nil {
		t.Fatal("wire signature differs from protocol fixture")
	}
}

func TestPayAndCancelOrder(t *testing.T) {
	f := newMerchantFixture(t)
	req := samplePay()
	before, _ := json.Marshal(req)
	const source = "https://shop.invalid/return#192.0.2.10#M#https://shop.invalid/notice#100#CNY#P#SCANCODE-WEIXIN_PAY-P2P#50#书#2#R#15#"
	for _, tc := range []struct {
		body, sign string
		ok         bool
	}{
		{`{"merchantId":"M","partnerId":"P","requestId":"R","status":"SUCCESS","scanCodeUrl":"https://pay.invalid/qr"}`, "M#P#R#https://pay.invalid/qr#SUCCESS#", true},
		{`{"merchantId":"M","partnerId":"P","requestId":"R","status":"REDIRECT","redirectUrl":"https://pay.invalid/launch"}`, "M#P#https://pay.invalid/launch#R#REDIRECT#", true},
		{`{"merchantId":"M","partnerId":"P","requestId":"R","status":"REDIRECT","wechatId":"APP"}`, "M#P#R#REDIRECT#APP#", true},
		{`{"merchantId":"M","partnerId":"P","requestId":"R","status":"FAILED"}`, "M#P#R#FAILED#", true},
		{`{"merchantId":"M","partnerId":"P","requestId":"R","status":"REDIRECT"}`, "M#P#R#REDIRECT#", false},
		{`{"merchantId":"M","partnerId":"P","requestId":"R","status":"INIT"}`, "M#P#R#INIT#", false},
		{`{"merchantId":"M","partnerId":"P","requestId":"R","status":"SUCCESS","amount":"100","currency":"CNY"}`, "100#CNY#M#P#R#SUCCESS#", false},
		{`{"merchantId":"M","partnerId":"P","requestId":"R","status":"SUCCESS","orderAmount":"101"}`, "M#101#P#R#SUCCESS#", false},
		{`{"merchantId":"M","partnerId":"P","requestId":"R","status":"SUCCESS","orderCurrency":"USD"}`, "M#USD#P#R#SUCCESS#", false},
	} {
		c := f.withReply(t, Pay, tc.body, tc.sign, func(fields map[string]json.RawMessage) {
			if fields["payer"] == nil || fields["productDetails"] == nil || string(fields["orderAmount"]) != `"100"` {
				t.Fatal("missing unified order fields")
			}
			f.checkSignature(t, fields, source)
		})
		r, err := c.Pay(t.Context(), &req)
		if tc.ok {
			if err != nil || r.RequestId != "R" {
				t.Error("valid order rejected", err)
			}
		} else if r != nil || !errors.Is(err, ErrIdentity) {
			t.Error("wrong proof", err)
		}
	}
	after, _ := json.Marshal(req)
	if string(before) != string(after) {
		t.Error("request mutated")
	}
	for _, state := range []string{"SUCCESS", "FAILED", "CANCEL", "INIT"} {
		raw := `{"merchantId":"M","requestId":"R","status":"` + state + `"}`
		c := f.withReply(t, CancelOrder, raw, "M#R#"+state+"#", func(fields map[string]json.RawMessage) {
			if len(fields) != 4 {
				t.Fatal("cancel includes unnecessary payment details")
			}
			f.checkSignature(t, fields, "M#P#R#")
		})
		r, err := c.CancelOrder(t.Context(), "R")
		ok := state == "SUCCESS" || state == "FAILED"
		if (err == nil) != ok || (r != nil) != ok {
			t.Fatal("wrong cancellation result", err)
		}
	}
}

func TestQueryOrderAndFinalNotification(t *testing.T) {
	f := newMerchantFixture(t)
	for _, state := range []string{"SUCCESS", "CANCEL", "FAILED", "INIT", "REMITING", "OTHER"} {
		raw := `{"merchantId":"M","partnerId":"P","requestId":"R","status":"` + state + `","orderAmount":"100","orderCurrency":"CNY","serialNumber":"TX","totalRefundCount":"1","totalRefundAmount":"10"}`
		sig := "M#100#CNY#P#R#TX#" + state + "#10#1#"
		c := f.withReply(t, Query, raw, sig, func(fields map[string]json.RawMessage) {
			if len(fields) != 4 {
				t.Fatal("query contains original order details")
			}
			f.checkSignature(t, fields, "M#P#R#")
		})
		r, err := c.QueryOrderDetail(t.Context(), "R", "100")
		terminal := state == "SUCCESS" || state == "CANCEL" || state == "FAILED"
		ok := terminal || state == "INIT"
		if (err == nil) != ok || (r != nil) != ok {
			t.Errorf("unexpected query status %s: %v", state, err)
		}
		body, key := f.reply(t, raw, sig)
		n, err := c.VerifyCallback(body, key)
		if (err == nil) != terminal || (n != nil) != terminal {
			t.Errorf("unexpected notice status %s: %v", state, err)
		}
		if state == "SUCCESS" {
			if n.TotalRefundAmount != "10" || n.FeeAmount != "" || r.TotalRefundCount != "1" {
				t.Fatal("lost payment details")
			}
			c = f.withReply(t, Query, raw, sig, nil)
			if r, err := c.QueryOrderDetail(t.Context(), "R", "101"); r != nil || !errors.Is(err, ErrIdentity) {
				t.Fatal("wrong order amount accepted")
			}
			later := strings.Replace(raw, "{", `{"feeAmount":"2","canSplitAmount":"98",`, 1)
			body, key = f.reply(t, later, "98#2#"+sig)
			if n, err := c.VerifyCallback(body, key); err != nil || n.FeeAmount != "2" || n.CanSplitAmount != "98" || n.SerialNumber != "TX" {
				t.Fatal("lost subsequent billing notice", err)
			}
		}
	}
	for _, tc := range []struct{ currency, amount, serial, total, count string }{
		{"USD", "100", "TX", "0", "0"}, {"CNY", "100", "", "0", "0"}, {"CNY", "100", "TX", "101", "1"}, {"CNY", "100", "TX", "90", "-1"}, {"CNY", "100", "TX", "1.00", "1"}, {"CNY", "1.00", "TX", "0", "0"},
	} {
		if validOrderResult("SUCCESS", tc.amount, tc.currency, tc.serial, tc.total, tc.count, true) {
			t.Fatal("inconsistent order evidence accepted")
		}
	}
}

func TestPayPreflight(t *testing.T) {
	f := newMerchantFixture(t)
	valid := samplePay()
	if err := ValidatePay(valid); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := f.client.Pay(ctx, &valid); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := f.client.Pay(t.Context(), nil); !errors.Is(err, ErrInput) {
		t.Fatal(err)
	}
	if _, err := f.client.QueryOrderDetail(t.Context(), "R", "1.00"); !errors.Is(err, ErrInput) {
		t.Fatal(err)
	}
	if _, err := f.client.QueryOrder(t.Context(), ""); !errors.Is(err, ErrInput) {
		t.Fatal(err)
	}
	if _, err := f.client.CancelOrder(t.Context(), "bad id"); !errors.Is(err, ErrInput) {
		t.Fatal(err)
	}
	valid.MerchantId = "OTHER"
	if _, err := f.client.Pay(t.Context(), &valid); !errors.Is(err, ErrIdentity) {
		t.Fatal(err)
	}
}
