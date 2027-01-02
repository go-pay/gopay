package shouxinyi

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func sampleRefund() RefundOrder {
	return RefundOrder{RequestId: "R", Amount: "10", OrderId: "PAY-SERIAL", NotifyUrl: "https://shop.invalid/refund"}
}

func TestParseRefundCallbackForOriginalLookup(t *testing.T) {
	f := newMerchantFixture(t)
	const raw = `{"merchantId":"M","partnerId":"P","requestId":"R","orderId":"PAY","serialNumber":"REF","amount":"10","currency":"CNY","status":"SUCCESS"}`
	const canonical = "10#CNY#M#PAY#P#R#REF#SUCCESS#"
	body, key := f.reply(t, raw, canonical)
	n, err := f.client.ParseRefundCallback(body, key)
	if err != nil || n == nil || n.RequestId != "R" || n.OrderId != "PAY" || n.SerialNumber != "REF" || n.Amount != "10" {
		t.Fatal("missing authenticated refund identity", err)
	}
	if v, err := f.client.VerifyTransferCallback(body, key); v != nil || !errors.Is(err, ErrIdentity) {
		t.Fatal("refund with payment reference accepted as transfer", err)
	}
	if v, err := f.client.VerifyCallback(body, key); v != nil || !errors.Is(err, ErrIdentity) {
		t.Fatal("refund accepted as payment", err)
	}
	if v, err := f.client.VerifyRefundCallback(body, key, "R", "11"); v != nil || !errors.Is(err, ErrIdentity) {
		t.Fatal("unmatched refund amount accepted", err)
	}
	for _, tc := range []struct{ body, source string }{
		{strings.Replace(raw, `"R"`, `""`, 1), "10#CNY#M#PAY#P#REF#SUCCESS#"},
		{strings.Replace(raw, `"PAY"`, `"bad id"`, 1), "10#CNY#M#bad id#P#R#REF#SUCCESS#"},
		{strings.Replace(raw, "PAY", strings.Repeat("X", 33), 1), strings.Replace(canonical, "PAY", strings.Repeat("X", 33), 1)},
		{strings.Replace(raw, `"M"`, `"X"`, 1), "10#CNY#X#PAY#P#R#REF#SUCCESS#"},
		{strings.Replace(raw, "{", `{"orderCurrency":"CNY",`, 1), "10#CNY#M#CNY#PAY#P#R#REF#SUCCESS#"},
		{strings.Replace(raw, "{", `{"receivedAmount":"10",`, 1), "10#CNY#M#PAY#P#10#R#REF#SUCCESS#"},
	} {
		b, k := f.reply(t, tc.body, tc.source)
		if v, err := f.client.ParseRefundCallback(b, k); v != nil || !errors.Is(err, ErrIdentity) {
			t.Error("invalid signed refund identity", err)
		}
	}
}

func TestRefundSubmissionAndQuery(t *testing.T) {
	f := newMerchantFixture(t)
	req := sampleRefund()
	for _, state := range []string{"SUCCESS", "FAILED", "INIT", "CANCEL", "REMITING", "UNKNOWN"} {
		raw := `{"merchantId":"M","partnerId":"P","requestId":"R","serialNumber":"REF-SERIAL","amount":"10","currency":"CNY","status":"` + state + `"}`
		canonical := "10#CNY#M#P#R#REF-SERIAL#" + state + "#"
		c := f.withReply(t, Refund, raw, canonical, func(fields map[string]json.RawMessage) {
			if string(fields["orderId"]) != `"PAY-SERIAL"` || string(fields["amount"]) != `"10"` || fields["currency"] != nil || fields["refundCollectDetail"] != nil {
				t.Error("wrong refund transaction or units")
			}
			f.checkSignature(t, fields, "10#M#https://shop.invalid/refund#PAY-SERIAL#P#R#")
		})
		terminal := state == "SUCCESS" || state == "FAILED"
		response, err := c.Refund(t.Context(), &req)
		if (err == nil) != terminal || (response != nil) != terminal {
			t.Error("refund submit status", state, err)
		}
		if req.MerchantId != "" || req.PartnerId != "" || req.Hmac != "" || req.OrderId != "PAY-SERIAL" {
			t.Fatal("refund request mutated")
		}
		c = f.withReply(t, RefundQuery, raw, canonical, func(fields map[string]json.RawMessage) {
			if len(fields) != 4 || fields["orderId"] != nil || fields["amount"] != nil {
				t.Fatal("unnecessary original payment data")
			}
			f.checkSignature(t, fields, "M#P#R#")
		})
		query, err := c.QueryRefundDetail(t.Context(), "R", "10")
		queryOK := terminal || state == "INIT"
		if (err == nil) != queryOK || (query != nil) != queryOK {
			t.Error("refund query status", state, err)
		}
		body, key := f.reply(t, raw, canonical)
		n, err := c.VerifyRefundCallback(body, key, "R", "10")
		if (err == nil) != terminal || (n != nil) != terminal {
			t.Error("refund notice status", state, err)
		}
		if terminal && n != nil && n.SerialNumber != "REF-SERIAL" {
			t.Fatal("lost refund serial")
		}
	}
}

func TestRefundRejectsMismatchedEvidence(t *testing.T) {
	f := newMerchantFixture(t)
	req := sampleRefund()
	const raw = `{"merchantId":"M","partnerId":"P","requestId":"R","serialNumber":"REF","amount":"10","currency":"CNY","status":"SUCCESS"}`
	const sign = "10#CNY#M#P#R#REF#SUCCESS#"
	for _, tc := range []struct{ body, source string }{
		{strings.Replace(raw, "10", "11", 1), "11#CNY#M#P#R#REF#SUCCESS#"},
		{strings.Replace(raw, "CNY", "USD", 1), "10#USD#M#P#R#REF#SUCCESS#"},
		{strings.Replace(raw, `"REF"`, `""`, 1), "10#CNY#M#P#R#SUCCESS#"},
		{strings.Replace(raw, `"R"`, `"OTHER"`, 1), "10#CNY#M#P#OTHER#REF#SUCCESS#"},
		{strings.Replace(raw, `"P"`, `"Q"`, 1), "10#CNY#M#Q#R#REF#SUCCESS#"},
		{strings.Replace(raw, "{", `{"orderAmount":"10",`, 1), "10#CNY#M#10#P#R#REF#SUCCESS#"},
	} {
		c := f.withReply(t, Refund, tc.body, tc.source, nil)
		if r, err := c.Refund(t.Context(), &req); r != nil || !errors.Is(err, ErrIdentity) {
			t.Error("refund submission accepted wrong evidence", err)
		}
		c = f.withReply(t, RefundQuery, tc.body, tc.source, nil)
		if r, err := c.QueryRefundDetail(t.Context(), "R", "10"); r != nil || !errors.Is(err, ErrIdentity) {
			t.Error("refund query accepted wrong evidence", err)
		}
		body, key := f.reply(t, tc.body, tc.source)
		if n, err := c.VerifyRefundCallback(body, key, "R", "10"); n != nil || !errors.Is(err, ErrIdentity) {
			t.Error("refund callback accepted wrong evidence", err)
		}
	}
	c := f.withReply(t, Refund, strings.Replace(raw, "{", `{"orderId":"WRONG",`, 1), "10#CNY#M#WRONG#P#R#REF#SUCCESS#", nil)
	if r, err := c.Refund(t.Context(), &req); r != nil || !errors.Is(err, ErrIdentity) {
		t.Error("other payment serial accepted", err)
	}
	body, key := f.reply(t, raw, sign)
	for _, expected := range [][2]string{{"", "10"}, {"R", "1.00"}, {"R", "11"}, {"OTHER", "10"}} {
		if n, err := f.client.VerifyRefundCallback(body, key, expected[0], expected[1]); n != nil || err == nil {
			t.Fatal("mismatched callback expectations")
		}
	}
	body, key = f.reply(t, raw, "")
	if n, err := f.client.VerifyRefundCallback(body, key, "R", "10"); n != nil || err == nil {
		t.Error("unsigned refund accepted")
	}
}

func TestValidateRefund(t *testing.T) {
	f := newMerchantFixture(t)
	for i, change := range []func(*RefundOrder){
		func(r *RefundOrder) { r.OrderId = "" },
		func(r *RefundOrder) { r.OrderId = strings.Repeat("0", 33) },
		func(r *RefundOrder) { r.Amount = "1.00" },
		func(r *RefundOrder) { r.Amount = "0" },
		func(r *RefundOrder) { r.RequestId = " " },
		func(r *RefundOrder) { r.NotifyUrl = "http://shop.invalid" },
		func(r *RefundOrder) { r.Remark = strings.Repeat("字", 301) },
		func(r *RefundOrder) { r.IsCollect = "1" },
		func(r *RefundOrder) { r.IsCollect = "2" },
		func(r *RefundOrder) {
			r.RefundCollectDetail = []RefundCollectDetail{{CollectAccType: "PLAT_ACC", CollectAmount: "1"}}
		},
		func(r *RefundOrder) {
			r.IsCollect = "1"
			r.RefundCollectDetail = []RefundCollectDetail{{CollectAccType: "WRONG", CollectAmount: "1"}}
		},
		func(r *RefundOrder) {
			r.IsCollect = "1"
			r.RefundCollectDetail = []RefundCollectDetail{{CollectAccType: "WAIT_ACC", CollectAmount: "1", SubSplitRequestId: "ITEM"}}
		},
		func(r *RefundOrder) {
			r.IsCollect = "1"
			r.RefundCollectDetail = []RefundCollectDetail{{CollectAccType: "SPLIT_ACC", CollectAmount: "1"}}
		},
		func(r *RefundOrder) {
			r.IsCollect = "1"
			r.RefundCollectDetail = []RefundCollectDetail{{CollectAccType: "SPLIT_ACC", CollectAmount: "1", SubSplitRequestId: "ITEM"}, {CollectAccType: "SPLIT_ACC", CollectAmount: "2", SubSplitRequestId: "ITEM"}}
		},
		func(r *RefundOrder) {
			r.IsCollect = "1"
			r.RefundCollectDetail = []RefundCollectDetail{{CollectAccType: "WAIT_ACC", CollectAmount: "0"}}
		},
		func(r *RefundOrder) { r.SubsidyMoney = "1" },
		func(r *RefundOrder) {
			r.RefundSubsidy = "1"
			r.RefundSubsidyDetail = []RefundSubsidyDetail{{SubsidyMerchantId: "M", RefundSubsidyAmount: "-2"}}
		},
	} {
		r := sampleRefund()
		change(&r)
		if !errors.Is(ValidateRefund(r), ErrInput) {
			t.Errorf("invalid refund case %d", i)
		}
		if _, err := f.client.Refund(t.Context(), &r); !errors.Is(err, ErrInput) {
			t.Fatal(err)
		}
	}
	r := sampleRefund()
	r.IsCollect = "1"
	r.RefundCollectDetail = []RefundCollectDetail{{CollectAccType: "SPLIT_ACC", SubSplitRequestId: "ITEM", CollectAmount: "6"}, {CollectAccType: "PLAT_ACC", CollectAmount: "4"}}
	r.RefundSubsidy = "1"
	r.SubsidyMoney = "1"
	r.RefundSubsidyDetail = []RefundSubsidyDetail{{SubsidyMerchantId: "M", RefundSubsidyAmount: "1"}}
	if err := ValidateRefund(r); err != nil {
		t.Fatal(err)
	}
	r.MerchantId = "OTHER"
	if _, err := f.client.Refund(t.Context(), &r); !errors.Is(err, ErrIdentity) {
		t.Fatal(err)
	}
	if _, err := f.client.Refund(t.Context(), nil); !errors.Is(err, ErrInput) {
		t.Fatal(err)
	}
	if _, err := f.client.QueryRefundDetail(t.Context(), "R", "0"); !errors.Is(err, ErrInput) {
		t.Fatal(err)
	}
	if _, err := f.client.QueryRefund(t.Context(), ""); !errors.Is(err, ErrInput) {
		t.Fatal(err)
	}
}
