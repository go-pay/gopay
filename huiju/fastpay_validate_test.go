package huiju

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
)

const testFastpayTime = "2026-12-11 10:00:00"

func TestAgreementInputOptions(t *testing.T) {
	base := AgreementSignSmsReq{OrderNo: "ORDER", ReqTime: testFastpayTime, PayerName: "TEST", IDType: "1", IDNo: "DEMO_ID", BankCardNo: "DEMO_CARD", MobileNo: "DEMO_PHONE"}
	for _, id := range []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12"} {
		r := base
		r.IDType = id
		if err := ValidateAgreementSignSms(r); err != nil {
			t.Error("valid ID type", id)
		}
	}
	for _, change := range []func(*AgreementSignSmsReq){
		func(r *AgreementSignSmsReq) { r.SignWay = "2" },
		func(r *AgreementSignSmsReq) { r.IDType = "13" },
		func(r *AgreementSignSmsReq) { r.Amount = "0.00" },
		func(r *AgreementSignSmsReq) { r.PayerName = "  " },
		func(r *AgreementSignSmsReq) { r.IDNo = "" },
		func(r *AgreementSignSmsReq) { r.MobileNo = "bad\nname" },
		func(r *AgreementSignSmsReq) { r.MchNoTrade = strings.Repeat("X", 16) },
		func(r *AgreementSignSmsReq) { r.FaceTrxNo = strings.Repeat("X", 51) },
		func(r *AgreementSignSmsReq) { r.ExpireDate = "30/02" },
		func(r *AgreementSignSmsReq) { r.CVV = "000" },
		func(r *AgreementSignSmsReq) { r.CVV = "000"; r.ExpireDate = "30/13" },
		func(r *AgreementSignSmsReq) { r.CVV = "A00"; r.ExpireDate = "30/01" },
		func(r *AgreementSignSmsReq) { r.ReqTime += ".123" },
	} {
		v := base
		change(&v)
		if !errors.Is(ValidateAgreementSignSms(v), ErrInput) {
			t.Error("unsafe sign instruction")
		}
	}
	base.Amount = "0.01"
	base.SignWay = "3"
	base.ExpireDate = "30/02"
	base.CVV = "000"
	if err := ValidateAgreementSignSms(base); err != nil {
		t.Fatal(err)
	}
	gw := AgreementGwSignReq{OrderNo: "ORDER", PayerName: "TEST", IDType: "1", IDNo: "DEMO_ID", BankCardType: "1", ReturnURL: "https://example.invalid/return", Model: "POST"}
	for _, code := range []string{"GRCB", "CMBC", "PINGANBANK", "CGB"} {
		gw.BankCode = code
		if err := ValidateAgreementGwSign(gw); err != nil {
			t.Error("wrong bank", code, err)
		}
	}
	for _, change := range []func(*AgreementGwSignReq){
		func(r *AgreementGwSignReq) { r.BankCode = "ICBC" },
		func(r *AgreementGwSignReq) { r.BankCardType = "3" },
		func(r *AgreementGwSignReq) { r.Model = "GET" },
		func(r *AgreementGwSignReq) { r.PayerName = strings.Repeat("字", 21) },
		func(r *AgreementGwSignReq) { r.IDNo = strings.Repeat("X", 51) },
		func(r *AgreementGwSignReq) { r.CallbackURL = "http://insecure.invalid" },
		func(r *AgreementGwSignReq) { r.ReturnURL = "https://example.invalid/" + strings.Repeat("X", 256) },
	} {
		v := gw
		change(&v)
		if !errors.Is(ValidateAgreementGwSign(v), ErrInput) {
			t.Error("invalid gateway agreement")
		}
	}
}

func TestFastpayInstallmentsAndPreflight(t *testing.T) {
	x := AgreementPayReq{OrderNo: "ORDER", Amount: "1.00", ReqTime: testFastpayTime, OrderDesc: "商品", CallbackURL: "https://example.invalid/pay", SignNo: "DEMO_SIGN"}
	for _, n := range []string{"3", "6", "9", "12", "18", "24", "36"} {
		for _, mode := range []string{"0", "1", "2"} {
			v := x
			v.IPNum = n
			v.IPMode = mode
			if err := ValidateAgreementPay(v); err != nil {
				t.Error("installment", n, mode)
			}
		}
	}
	f := newFixtureGateway(t)
	c, err := f.client.WithTransport(queryFixtureTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("invalid payment reached HTTP")
		return nil, ErrInput
	}))
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*AgreementPayReq){
		func(r *AgreementPayReq) { r.BankCardNo = "DEMO_CARD" },
		func(r *AgreementPayReq) { r.SignNo = " " },
		func(r *AgreementPayReq) { r.IPNum = "3" },
		func(r *AgreementPayReq) { r.IPMode = "2" },
		func(r *AgreementPayReq) { r.IPNum = "3"; r.IPMode = "3" },
		func(r *AgreementPayReq) { r.IPNum = "4"; r.IPMode = "1" },
		func(r *AgreementPayReq) { r.OrderDesc = strings.Repeat("字", 61) },
		func(r *AgreementPayReq) { r.CallbackParam = strings.Repeat("C", 51) },
		func(r *AgreementPayReq) { r.Amount = "00.01" },
		func(r *AgreementPayReq) { r.CallbackURL = "http://insecure.invalid" },
	} {
		v := x
		change(&v)
		if ValidateAgreementPay(v) == nil {
			t.Error("invalid preflight")
		}
		if _, err := c.AgreementPay(v); !errors.Is(err, ErrInput) {
			t.Fatal("bad payment")
		}
		if _, err := c.AgreementPaySms(v); !errors.Is(err, ErrInput) {
			t.Fatal("bad SMS request")
		}
	}
	if _, err := c.AgreementGwSign(AgreementGwSignReq{}); !errors.Is(err, ErrInput) {
		t.Fatal(err)
	}
	if _, err := c.AgreementSignSms(AgreementSignSmsReq{}); !errors.Is(err, ErrInput) {
		t.Fatal(err)
	}
	if _, err := c.AgreementSmsSign("ORDER", " "); !errors.Is(err, ErrInput) {
		t.Fatal(err)
	}
	if _, err := c.AgreementSmsPay("", "ORDER", testFastpayTime, ""); !errors.Is(err, ErrInput) {
		t.Fatal(err)
	}
	if _, err := c.AgreementUnSign(AgreementUnSignReq{OrderNo: "O", ReqTime: testFastpayTime}); !errors.Is(err, ErrInput) {
		t.Fatal(err)
	}
	c.signType = "3"
	if _, err := c.DirectSmsPay(DirectSmsPayReq{OrderNo: "O", ReqTime: testFastpayTime, SmsCode: "TEST"}); !errors.Is(err, ErrInput) {
		t.Fatal(err)
	}
}

func TestFastpayPrivateDataNotMarshaled(t *testing.T) {
	var direct DirectPaySmsReq
	if json.Unmarshal([]byte(`{"cardName":"fixture-private","certId":"fixture-private","cardNo":"fixture-private","phone":"fixture-private","cvv":"fixture-private","expireDate":"fixture-private"}`), &direct) != nil || direct.BankCardNo != "fixture-private" {
		t.Fatal("legacy input lost")
	}
	for _, v := range []any{
		direct, DirectSmsPayReq{SmsCode: "fixture-private"},
		AgreementSignSmsReq{PayerName: "fixture-private", IDNo: "fixture-private", BankCardNo: "fixture-private", MobileNo: "fixture-private", CVV: "fixture-private", ExpireDate: "fixture-private"},
		AgreementGwSignReq{PayerName: "fixture-private", IDNo: "fixture-private"},
		AgreementPayReq{SignNo: "fixture-private", BankCardNo: "fixture-private", FaceTrxNo: "fixture-private"},
		AgreementUnSignReq{BankCardNo: "fixture-private", SignNo: "fixture-private"},
	} {
		b, err := json.Marshal(v)
		if err != nil || strings.Contains(string(b), "fixture-private") {
			t.Error("private card or agreement data serialized")
		}
	}
}
