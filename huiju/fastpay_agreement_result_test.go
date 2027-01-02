package huiju

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

const agreementOK = `{"mch_order_no":"A","jp_order_no":"JP","create_time":"2026-12-11 10:00:00","finish_time":"2026-12-11 10:01:00","op_type":"01","status":"02","sign_no":"sensitive-sign"}`

func TestAgreementQueryAndNotifyDetail(t *testing.T) {
	f := newFixtureGateway(t)
	for _, tc := range []struct {
		data, op string
		ok       bool
	}{
		{agreementOK, "01", true},
		{agreementOK, "02", false},
		{strings.Replace(agreementOK, `"op_type":"01"`, `"op_type":"02"`, 1), "02", true},
		{`{"mch_order_no":"A","jp_order_no":"JP","op_type":"01","status":"01","create_time":"2026-12-11 10:00:00"}`, "01", true},
		{`{"mch_order_no":"A","jp_order_no":"JP","op_type":"01","status":"03","create_time":"2026-12-11 10:00:00"}`, "01", true},
		{strings.Replace(agreementOK, "10:01:00", "09:12:00", 1), "01", false},
		{strings.Replace(agreementOK, "10:01:00", "24:12:00", 1), "01", false},
		{strings.Replace(agreementOK, `"JP"`, `""`, 1), "01", false},
		{strings.Replace(agreementOK, `"02"`, `"04"`, 1), "01", false},
		{strings.Replace(agreementOK, "{", `{"order_status":"P1000",`, 1), "01", false},
	} {
		c := fastpayGateway(t, f, MethodAgreementQrySign, "/fastpay", "1.0", f.sign(t, tc.data, map[string]string{"resp_code": "SUCCESS"}), func(m map[string]string) {
			if len(m) != 1 || m["mch_order_no"] != "A" {
				t.Error("extra query details")
			}
		})
		r, err := c.QueryAgreementDetail(t.Context(), "A", tc.op)
		if (err == nil) != tc.ok || (r != nil) != tc.ok {
			t.Error("wrong agreement status", err)
		}
	}
	if _, err := f.client.QueryAgreementDetail(t.Context(), "A", "03"); !errors.Is(err, ErrInput) {
		t.Error("bad operation accepted")
	}
	raw := f.sign(t, strings.Replace(agreementOK, `"op_type":"01",`, "", 1), nil)
	n, err := f.client.VerifyAgreementNotifyDetail(t.Context(), raw, "A", "JP")
	if err != nil || n.SignNo != "sensitive-sign" || n.Status != "02" {
		t.Fatal("gateway sign notification", err)
	}
	public, err := json.Marshal(n)
	if err != nil || strings.Contains(string(public), "sensitive-sign") {
		t.Fatal("exposed agreement")
	}
	for _, tc := range [][2]string{{"A", "OTHER"}, {"OTHER", "JP"}, {"A", ""}} {
		if n, err := f.client.VerifyAgreementNotifyDetail(t.Context(), raw, tc[0], tc[1]); n != nil || err == nil {
			t.Fatal("wrong original agreement")
		}
	}
	if n, err := f.client.VerifyAgreementNotify(t.Context(), f.sign(t, strings.Replace(agreementOK, `"op_type":"01"`, `"op_type":"02"`, 1), nil)); n != nil || err == nil {
		t.Fatal("unbind reported as sign")
	}
}

func TestAgreementSMSIdentity(t *testing.T) {
	f := newFixtureGateway(t)
	const body = `{"mch_order_no":"A","mch_no_trade":"SHOP","jp_order_no":"JP","order_status":"P1000","sign_no":"demo"}`
	for _, tc := range []struct {
		raw string
		ok  bool
	}{
		{body, true},
		{strings.Replace(body, "SHOP", "OTHER", 1), false},
		{strings.Replace(body, `"mch_no_trade":"SHOP",`, "", 1), false},
		{strings.Replace(body, "demo", "", 1), false},
		{strings.Replace(body, "P1000", "P1234", 1), false},
		{strings.Replace(body, "{", `{"err_code":"FAIL",`, 1), false},
	} {
		c := fastpayGateway(t, f, MethodAgreementSmsSign, "/fastpay", "1.0", f.sign(t, tc.raw, map[string]string{"resp_code": "SUCCESS"}), func(m map[string]string) {
			if len(m) != 2 || m["sms_code"] != "DEMO_SMS" || m["mch_order_no"] != "A" {
				t.Error("unexpected confirmation fields")
			}
		})
		r, err := c.AgreementSmsSignFor(t.Context(), "A", "DEMO_SMS", "SHOP")
		if (err == nil) != tc.ok || (r != nil) != tc.ok {
			t.Error("wrong SMS response", err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := f.client.AgreementSmsSignFor(ctx, "A", "DEMO_SMS", "SHOP"); !errors.Is(err, context.Canceled) {
		t.Error("canceled sign sent")
	}
}

func TestAgreementLaunchByModel(t *testing.T) {
	f := newFixtureGateway(t)
	const post = `{"mch_order_no":"A","jp_order_no":"JP","post_params":{"url":"https://bank.invalid/form","epccGwMsg":"message"}}`
	const redirect = `{"mch_order_no":"A","jp_order_no":"JP","redirect_url":"https://bank.invalid/redirect"}`
	for _, tc := range []struct {
		model, data string
		ok          bool
	}{
		{"POST", post, true}, {"", redirect, true}, {"REDIRECT", redirect, true},
		{"POST", redirect, false}, {"REDIRECT", post, false},
		{"POST", strings.Replace(post, "message", "", 1), false},
		{"POST", strings.Replace(post, "https", "http", 1), false},
		{"", strings.Replace(redirect, "https", "http", 1), false},
		{"", strings.Replace(redirect, "{", `{"order_status":"P1000",`, 1), false},
	} {
		c := fastpayGateway(t, f, MethodAgreementGwSign, "/fastpay", "1.0", f.sign(t, tc.data, map[string]string{"resp_code": "SUCCESS"}), nil)
		req := AgreementGwSignReq{OrderNo: "A", Model: tc.model, ReturnURL: "https://shop.invalid/return", PayerName: "TEST", IDType: "1", IDNo: "ID", BankCardType: "1", BankCode: "CMBC"}
		r, err := c.AgreementGwSign(req)
		if (err == nil) != tc.ok || (r != nil) != tc.ok {
			t.Error("wrong launch response", err)
		}
	}
}

func TestAgreementPayEchoes(t *testing.T) {
	f := newFixtureGateway(t)
	req := AgreementPayReq{OrderNo: "A", Amount: "1.00", OrderDesc: "book", ReqTime: testFastpayTime, SignNo: "demo", CallbackURL: "https://shop.invalid/pay", CallbackParam: "REF"}
	const pay = `{"mch_order_no":"A","jp_order_no":"JP","order_amount":"1.00","order_desc":"book","callback_param":"REF","order_status":"P1000"}`
	for _, tc := range [][2]string{{"A", "B"}, {"JP", ""}, {"book", "wrong"}, {"1.00", "1.01"}, {"REF", "NOT"}, {"P1000", "P9999"}, {"{", `{"sign_no":"unexpected",`}} {
		data := strings.Replace(pay, tc[0], tc[1], 1)
		c := fastpayGateway(t, f, MethodAgreementPay, "/fastpay", "1.0", f.sign(t, data, map[string]string{"resp_code": "SUCCESS"}), nil)
		if r, err := c.AgreementPay(req); err == nil || r != nil {
			t.Error("mismatched signed charge receipt accepted", tc[0])
		}
	}
}
