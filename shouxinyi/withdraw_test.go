package shouxinyi

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/go-pay/gopay"
)

func sampleWithdraw() WithdrawOrder {
	return WithdrawOrder{RequestId: "R", WithdrawAmount: "100", NotifyUrl: "https://shop.invalid/withdraw", Remark: "demo",
		DeputeMark: "DO_DEPUTE", ReceivedAmount: "98", Location: &WithdrawLocation{Lng: "120.01", Lat: "30.02"}}
}

func TestWithdrawSubmission(t *testing.T) {
	f := newMerchantFixture(t)
	req := sampleWithdraw()
	before, _ := json.Marshal(req)
	for _, tc := range []struct {
		wire, source string
		ok           bool
	}{
		{`{"merchantId":"M","orderId":"T","partnerId":"P","requestId":"R","status":"SUCCESS"}`, "M#T#P#R#SUCCESS#", true},
		{`{"merchantId":"M","orderId":"T","requestId":"R","status":"SUCCESS"}`, "M#T#R#SUCCESS#", true},
		{`{"merchantId":"X","orderId":"T","requestId":"R","status":"SUCCESS"}`, "X#T#R#SUCCESS#", false},
		{`{"merchantId":"M","orderId":"T","requestId":"X","status":"SUCCESS"}`, "M#T#X#SUCCESS#", false},
		{`{"merchantId":"M","requestId":"R","status":"SUCCESS"}`, "M#R#SUCCESS#", false},
		{`{"merchantId":"M","orderId":"T","requestId":"R","status":"FAIL"}`, "M#T#R#FAIL#", false},
		{`{"merchantId":"M","orderId":"T","requestId":"R","status":"SUCCESS","withdrawStatus":"SUCCESS"}`, "M#T#R#SUCCESS#SUCCESS#", false},
		{`{"merchantId":"M","orderId":"T","requestId":"R","status":"SUCCESS","serialNumber":"T"}`, "M#T#R#T#SUCCESS#", false},
	} {
		c := f.withReply(t, Withdraw, tc.wire, tc.source, func(fields map[string]json.RawMessage) {
			if len(fields) != 10 || string(fields["withdrawAmount"]) != `"100"` || string(fields["receivedAmount"]) != `"98"` || fields["location"] == nil || fields["amount"] != nil || fields["fee"] != nil {
				t.Error("wrong withdrawal payload")
			}
			f.checkSignature(t, fields, "DO_DEPUTE#30.02#120.01#M#https://shop.invalid/withdraw#P#98#demo#R#100#")
		})
		ack, err := c.Withdraw(t.Context(), &req)
		if tc.ok != (err == nil) || tc.ok != (ack != nil) {
			t.Error("unexpected withdrawal reply", err)
		}
		if ack != nil && (ack.Status != "SUCCESS" || ack.OrderId != "T") {
			t.Error("missing receipt")
		}
	}
	after, _ := json.Marshal(req)
	if string(before) != string(after) {
		t.Error("mutated withdrawal request")
	}
}

func TestValidateWithdraw(t *testing.T) {
	f := newMerchantFixture(t)
	r := sampleWithdraw()
	for _, v := range []string{"2", "3", "100"} {
		if err := r.CheckFee(v); err != nil {
			t.Error("valid fee rejected")
		}
	}
	for _, v := range []string{"0", "1", "101", "-1", "01", "1.00", ""} {
		if err := r.CheckFee(v); !errors.Is(err, ErrInput) {
			t.Error("invalid fee", v)
		}
	}
	r.ReceivedAmount = "100"
	if r.CheckFee("0") != nil {
		t.Error("zero fee rejected")
	}
	for i, edit := range []func(*WithdrawOrder){
		func(r *WithdrawOrder) { r.RequestId = "" },
		func(r *WithdrawOrder) { r.WithdrawAmount = "0" },
		func(r *WithdrawOrder) { r.WithdrawAmount = "1.00" },
		func(r *WithdrawOrder) { r.WithdrawAmount = "99" },
		func(r *WithdrawOrder) { r.WithdrawAmount = "9" },
		func(r *WithdrawOrder) { r.ReceivedAmount = "01" },
		func(r *WithdrawOrder) { r.ReceivedAmount = "1.00" },
		func(r *WithdrawOrder) { r.DeputeMark = "OTHER" },
		func(r *WithdrawOrder) { r.DeputeMark = "NOT_DO_DEPUTE" },
		func(r *WithdrawOrder) { r.DeputeMark = "" },
		func(r *WithdrawOrder) { r.NotifyUrl = "http://merchant.invalid/" },
		func(r *WithdrawOrder) { r.Remark = strings.Repeat("字", 33) },
		func(r *WithdrawOrder) { r.Location.Lng = "180.1" },
		func(r *WithdrawOrder) { r.Location.Lat = "-90.0001" },
		func(r *WithdrawOrder) { r.Location.Lat = "90x" },
		func(r *WithdrawOrder) { r.Location.Lng = "1.012345678" },
		func(r *WithdrawOrder) { r.Location.Lat = "" },
	} {
		candidate := sampleWithdraw()
		candidate.ReceivedAmount = "100"
		edit(&candidate)
		if ValidateWithdraw(candidate) == nil {
			t.Errorf("case %d", i)
		}
		if resp, err := f.client.Withdraw(t.Context(), &candidate); resp != nil || !errors.Is(err, ErrInput) {
			t.Error("invalid withdrawal dispatched")
		}
	}
	r.Location = &WithdrawLocation{Lng: "-180.0", Lat: "90.00"}
	if ValidateWithdraw(r) != nil {
		t.Error("boundary coordinate rejected")
	}
	r.Location = nil
	r.ReceivedAmount, r.DeputeMark = "", ""
	if ValidateWithdraw(r) != nil {
		t.Error("non-deputed withdrawal rejected")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := f.client.Withdraw(ctx, &r); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	r.MerchantId = "OTHER"
	if _, err := f.client.Withdraw(t.Context(), &r); !errors.Is(err, ErrIdentity) {
		t.Error(err)
	}
	if _, err := f.client.Withdraw(t.Context(), nil); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
}

const withdrawDetails = `"merchantId":"M","orderId":"T","partnerId":"P","requestId":"R","withdrawAmount":"100","receivedAmount":"98","accountName":"private-name","accountType":"PRIVATE","bankCardNumberDec":"private-card","bankCode":"BANK"`
const withdrawAccountSource = "private-name#PRIVATE#private-card#BANK#"

func TestWithdrawQueryAndNotice(t *testing.T) {
	f := newMerchantFixture(t)
	original := WithdrawRecord{RequestId: "R", OrderId: "T", WithdrawAmount: "100", ReceivedAmount: "98", AccountType: "PRIVATE", DeputeMark: "DO_DEPUTE", BankCode: "BANK", AccountName: "private-name", BankCardNumberDec: "private-card"}
	for _, state := range []string{"SUCCESS", "FAIL", "INIT", "REMITING", "FAILED", "CANCEL", "UNKNOWN"} {
		data := withdrawDetails + `,"withdrawStatus":"` + state + `"`
		query := `{"deputeMark":"DO_DEPUTE","status":"SUCCESS",` + data + "}"
		qsrc := withdrawAccountSource + "DO_DEPUTE#M#T#P#98#R#SUCCESS#100#" + state + "#"
		c := f.withReply(t, WithdrawQuery, query, qsrc, func(fields map[string]json.RawMessage) {
			if len(fields) != 4 || fields["accountName"] != nil || fields["withdrawAmount"] != nil || fields["orderId"] != nil {
				t.Fatal("query exposed payment details")
			}
			f.checkSignature(t, fields, "M#P#R#")
		})
		result, err := c.QueryWithdrawDetail(t.Context(), original)
		final := state == "SUCCESS" || state == "FAIL"
		ok := final || state == "INIT" || state == "REMITING"
		if ok != (err == nil) || ok != (result != nil) {
			t.Error("bad query status", state, err)
		}
		if ok && result != nil && result.WithdrawStatus != state {
			t.Error("request status used as withdrawal state")
		}
		body, key := f.reply(t, "{"+data+"}", withdrawAccountSource+"M#T#P#98#R#100#"+state+"#")
		n, err := c.VerifyWithdrawCallback(body, key, original)
		if final != (err == nil) || final != (n != nil) {
			t.Error("bad notification status", state, err)
		}
		encoded, _ := json.Marshal([]any{original, n, result})
		if strings.Contains(string(encoded), "private-") {
			t.Error("account information exposed")
		}
		if _, err := c.VerifyTransferCallback(body, key); err == nil {
			t.Error("withdrawal accepted as transfer")
		}
		if _, err := c.VerifyRefundCallback(body, key, "R", "100"); err == nil {
			t.Error("withdrawal accepted as refund")
		}
		qbody, qkey := f.reply(t, query, qsrc)
		if n, err := c.VerifyWithdrawCallback(qbody, qkey, original); n != nil || err == nil {
			t.Error("query used as notification")
		}
	}
}

func TestWithdrawRejectsWrongRecord(t *testing.T) {
	f := newMerchantFixture(t)
	req := WithdrawRecord{RequestId: "R", WithdrawAmount: "100"}
	const details = `{` + withdrawDetails + `,"withdrawStatus":"SUCCESS"}`
	const src = withdrawAccountSource + "M#T#P#98#R#100#SUCCESS#"
	b, k := f.reply(t, details, src)
	if v, err := f.client.VerifyWithdrawCallback(b, k, req); err != nil || v.OrderId != "T" {
		t.Fatal("valid signed withdrawal rejected", err)
	}
	for _, change := range []func(*WithdrawRecord){
		func(r *WithdrawRecord) { r.WithdrawAmount = "101" }, func(r *WithdrawRecord) { r.ReceivedAmount = "99" },
		func(r *WithdrawRecord) { r.RequestId = "OTHER" }, func(r *WithdrawRecord) { r.OrderId = "OTHER" },
		func(r *WithdrawRecord) { r.AccountType = "PUBLIC" }, func(r *WithdrawRecord) { r.BankCode = "OTHER" },
		func(r *WithdrawRecord) { r.BankCardNumberDec = "OTHER" }, func(r *WithdrawRecord) { r.AccountName = "OTHER" },
	} {
		x := req
		change(&x)
		if v, err := f.client.VerifyWithdrawCallback(b, k, x); v != nil || !errors.Is(err, ErrIdentity) {
			t.Error("wrong record accepted", err)
		}
	}
	for _, change := range [][2]string{{"98", "101"}, {"PRIVATE", "PERSON"}, {"BANK", "A B"}, {"M", "X"}, {"P", "Q"}, {"100", "01"}} {
		src2 := strings.Replace(src, "#"+change[0]+"#", "#"+change[1]+"#", 1)
		body, key := f.reply(t, strings.Replace(details, `"`+change[0]+`"`, `"`+change[1]+`"`, 1), src2)
		if v, err := f.client.VerifyWithdrawCallback(body, key, req); v != nil || !errors.Is(err, ErrIdentity) {
			t.Error("bad signed field accepted", change[0], err)
		}
	}
	b, k = f.reply(t, details, "")
	if _, err := f.client.VerifyWithdrawCallback(b, k, req); !errors.Is(err, gopay.VerifySignatureErr) {
		t.Error("signature missing")
	}
	b, k = f.reply(t, strings.Replace(details, "100", "101", 1), src)
	if _, err := f.client.VerifyWithdrawCallback(b, k, req); !errors.Is(err, gopay.VerifySignatureErr) {
		t.Error("amount changed")
	}
	for _, v := range []WithdrawRecord{{}, {RequestId: "R", WithdrawAmount: "1.00"}, {RequestId: "R", WithdrawAmount: "100", ReceivedAmount: "101"}} {
		if _, err := f.client.QueryWithdrawDetail(t.Context(), v); !errors.Is(err, ErrInput) {
			t.Error("invalid original queried")
		}
		if _, err := f.client.VerifyWithdrawCallback(b, k, v); !errors.Is(err, ErrInput) {
			t.Error("invalid original accepted")
		}
	}
}
