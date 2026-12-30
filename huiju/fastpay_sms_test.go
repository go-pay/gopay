package huiju

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestVerifyFastpaySMSReceipt(t *testing.T) {
	f := newFixtureGateway(t)
	const sign = `{"mch_order_no":"O","jp_order_no":"JP","mch_no_trade":"SHOP","order_status":"P1000"}`
	const pay = `{"mch_order_no":"O","jp_order_no":"JP","mch_no_trade":"SHOP","order_status":"P1000","order_amount":1.20,"order_desc":"book"}`
	for _, method := range []string{MethodDirectPaySms, MethodAgreementPaySms, MethodAgreementSignSms} {
		expected := FastpaySMSReceipt{Method: method, OrderNo: "O", PlatformNo: "JP", TradeMerchant: "SHOP"}
		plain, other := sign, pay
		if method != MethodAgreementSignSms {
			expected.Amount = "1.20"
			plain, other = pay, sign
		}
		raw := func(body string, extra map[string]string) []byte { return f.sign(t, body, extra) }
		verified := raw(plain, map[string]string{"resp_code": "SUCCESS"})
		if err := f.client.VerifySMSReceipt(t.Context(), verified, expected); err != nil {
			t.Fatal(err)
		}
		for _, bad := range [][]byte{
			raw(plain, nil), raw(plain, map[string]string{"resp_code": "UNKNOWN"}), raw(plain, map[string]string{"resp_code": "SUCCESS", "version": "1.1"}),
			raw(plain, map[string]string{"resp_code": "SUCCESS", "method": MethodAgreementSmsPay}),
			raw(plain, map[string]string{"resp_code": "SUCCESS", "biz_code": FaceRequiredCode}),
			raw(other, map[string]string{"resp_code": "SUCCESS"}),
			raw(strings.Replace(plain, "P1000", "P3000", 1), map[string]string{"resp_code": "SUCCESS"}),
			raw(strings.Replace(plain, "{", `{"sign_no":"ID",`, 1), map[string]string{"resp_code": "SUCCESS"}),
			raw(paymentDetail, map[string]string{"resp_code": "SUCCESS"}),
			[]byte(strings.Replace(string(verified), "JP", "TX", 1)),
		} {
			if err := f.client.VerifySMSReceipt(t.Context(), bad, expected); err == nil {
				t.Fatal("mixed operation, invalid result or changed SMS receipt")
			}
		}
		for _, mutate := range []func(*FastpaySMSReceipt){
			func(r *FastpaySMSReceipt) { r.Method = MethodFastpayQuery },
			func(r *FastpaySMSReceipt) { r.OrderNo = "OTHER" },
			func(r *FastpaySMSReceipt) { r.Amount = "2.00" },
			func(r *FastpaySMSReceipt) { r.PlatformNo = "OTHER" },
			func(r *FastpaySMSReceipt) { r.TradeMerchant = "OTHER" },
		} {
			r := expected
			mutate(&r)
			if err := f.client.VerifySMSReceipt(t.Context(), verified, r); err == nil {
				t.Fatal("different original instruction")
			}
		}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if err := f.client.VerifySMSReceipt(ctx, verified, expected); !errors.Is(err, context.Canceled) {
			t.Error("lost cancellation")
		}
	}
}
