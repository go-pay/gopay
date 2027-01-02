package huiju

import (
	"context"
	"crypto"
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestAggregateNotificationFieldOrder(t *testing.T) {
	c := New("M", "fixture-secret", true)
	for _, tc := range []struct {
		name     string
		verify   func(context.Context, []byte) (OrderQueryEvidence, error)
		raw, src string
	}{
		{"payment", c.VerifyPaymentNotify, `{"r0_Version":"2.6","r1_MerchantNo":"M","r2_OrderNo":"O","r3_Amount":1.00,"r4_Cur":"1","r5_Mp":"a+b%20","r6_Status":100,"r7_TrxNo":"JP","r8_BankOrderNo":"B","r9_BankTrxNo":"W","rj_Fee":"0.01","rk_FrpCode":"ALIPAY_NATIVE","ro_SettleAmount":"0.99"}`, "2.6MO1.001a+b%20100JPBW0.01ALIPAY_NATIVE0.99"},
		{"refund", c.VerifyRefundNotify, `{"r0_Version":"2.4","r1_MerchantNo":"M","r2_OrderNo":"O","r3_RefundOrderNo":"R","r4_RefundAmount":"1.00","r5_RefundTrxNo":"JR","ra_Status":"100","rb_Code":"100","re_FundsAccount":"SETTLED","rf_RefundDiscountAmount":"0.10"}`, "2.4MOR1.00JR100100SETTLED0.10"},
		{"funds", c.VerifyUnfreezeNotify, `{"r1_MerchantNo":"M","r2_OrderNo":"O","r3_TrxNo":"J","r4_OrderAmount":"1.00","r5_Fee":"0.10","r6_FreezeAmount":"0.90","r8_UnfreezeAmount":"0.90","r9_UnfreezeTime":"2026-12-01 12:00:00"}`, "MOJ1.000.100.900.902026-12-01 12:00:00"},
		{"platformRefund", c.VerifyPlatformRefundNotify, `{"r0_Version":"1.0","r1_MerchantNo":"M","r2_OrderNo":"O","r3_RefundOrderNo":"R","r4_OrderAmount":"1.00","r5_RefundAmount":"0.10","r6_RefundTime":"2026-12-01 13:00:00","r7_OrderStatus":"101"}`, "1.0MOR1.000.102026-12-01 13:00:00101"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := []byte(strings.TrimSuffix(tc.raw, "}") + `,"unexpected":"unknown","hmac":"` + unionFixtureSign(tc.src) + `"}`)
			v, err := tc.verify(t.Context(), raw)
			if err != nil || v["unexpected"] != "" || v["r2_OrderNo"] != "O" {
				t.Fatal("wrong field order", err)
			}
			var form = url.Values{}
			for k, s := range v {
				form.Set(k, s)
			}
			form.Set("hmac", unionFixtureSign(tc.src))
			if _, err = tc.verify(t.Context(), []byte(form.Encode())); err != nil {
				t.Fatal(err)
			}
			for _, bad := range []string{form.Encode() + "&hmac=other", strings.Replace(string(raw), "1.00", "1.10", 1), strings.Replace(string(raw), `"M"`, `"M","r1_MerchantNo":"M"`, 1), string(raw) + "{}", strings.Replace(string(raw), "0.10", "0.20", 1)} {
				if bad == string(raw) {
					continue
				}
				if got, err := tc.verify(t.Context(), []byte(bad)); err == nil || got != nil {
					t.Fatal("ambiguous or altered notice accepted")
				}
			}
			if tc.name != "payment" {
				if _, err := c.VerifyPaymentNotify(t.Context(), raw); err == nil {
					t.Fatal("other notice accepted for payment")
				}
			}
			other := New("other", "fixture-secret", true)
			if _, err := other.VerifyPaymentNotify(t.Context(), raw); err == nil {
				t.Fatal("other merchant")
			}
		})
	}
}

func TestAggregateProtocolRoundTrip(t *testing.T) {
	c, err := NewClient("M", "fixture-secret", true)
	if err != nil {
		t.Fatal(err)
	}
	c.SetHTTPClient(&http.Client{Transport: queryFixtureTransport(func(r *http.Request) (*http.Response, error) {
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		var body, src, want string
		switch r.URL.Path {
		case "/tradeRt/uniPay":
			want = "2.6MO1.001A BALIPAY_NATIVEreport"
			src = "2.6MO1.001ALIPAY_NATIVEJP100ticket"
			body = `{"r0_Version":"2.6","r1_MerchantNo":"M","r2_OrderNo":"O","r3_Amount":1.00,"r4_Cur":"1","r6_FrpCode":"ALIPAY_NATIVE","r7_TrxNo":"JP","ra_Code":"100","rc_Result":"ticket"`
		case "/tradeRt/refund":
			want = "2.4MOR0.10退 款https://example.invalid/refundADVANCE"
			src = "2.4MOR0.10JR102100ADVANCE"
			body = `{"r0_Version":"2.4","r1_MerchantNo":"M","r2_OrderNo":"O","r3_RefundOrderNo":"R","r4_RefundAmount":"0.10","r5_RefundTrxNo":"JR","ra_Status":"102","rb_Code":"100","re_FundsAccount":"ADVANCE"`
		case "/tradeRt/queryFundsControlOrder":
			want = "1.0MO"
			src = "1.0MOJ101100"
			body = `{"r0_Version":"1.0","r1_MerchantNo":"M","r2_OrderNo":"O","r3_TrxNo":"J","ra_Status":"101","rb_Code":"100"`
		default:
			t.Fatal("unexpected route")
		}
		if !strings.EqualFold(r.PostForm.Get("hmac"), unionFixtureSign(want)) {
			t.Fatal("incorrect request values or order")
		}
		body += `,"hmac":"` + unionFixtureSign(src) + `"}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})})
	if r, err := c.AggregatePrepay(t.Context(), BodyMap{"p2_OrderNo": "O", "p3_Amount": "1.00", "p4_Cur": "1", "p5_ProductName": "A B", "q1_FrpCode": "ALIPAY_NATIVE", "qa_TradeMerchantNo": "report"}); err != nil || r["rc_Result"] != "ticket" {
		t.Fatal(err)
	}
	if r, err := c.SubmitRefund(t.Context(), RefundRequest{OrderNo: "O", RefundNo: "R", Amount: "0.10", Reason: "退 款", NotifyURL: "https://example.invalid/refund", FundsAccount: "ADVANCE"}); err != nil || r["ra_Status"] != "102" {
		t.Fatal(err)
	}
	if r, err := c.QueryFunds(t.Context(), "O"); err != nil || r["ra_Status"] != "101" {
		t.Fatal(err)
	}
}

func TestAggregateExternalSecurity(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	enc := base64.StdEncoding.EncodeToString
	keys, err := NewAggregateRSA(enc(x509.MarshalPKCS1PrivateKey(key)), enc(x509.MarshalPKCS1PublicKey(&key.PublicKey)))
	if err != nil {
		t.Fatal(err)
	}
	c, err := NewAggregateClient("M", keys, &http.Client{Transport: queryFixtureTransport(func(r *http.Request) (*http.Response, error) {
		if r.ParseForm() != nil {
			t.Fatal("form")
		}
		sig, err := base64.StdEncoding.DecodeString(r.PostForm.Get("hmac"))
		h := md5.Sum([]byte("2.6MO"))
		if err != nil || rsa.VerifyPKCS1v15(&key.PublicKey, crypto.MD5, h[:], sig) != nil {
			t.Fatal("not RSA")
		}
		d := md5.Sum([]byte("2.6MO1.00J100100"))
		s, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.MD5, d[:])
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(map[string]string{"r0_Version": "2.6", "r1_MerchantNo": "M", "r2_OrderNo": "O", "r3_Amount": "1.00", "r5_TrxNo": "J", "ra_Status": "100", "rb_Code": "100", "hmac": enc(s)})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(raw))), Request: r}, nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.QueryOrderVerified("O"); err != nil {
		t.Fatal(err)
	}
	if _, err = c.AggregateQuery(nil, "O"); !errors.Is(err, ErrInput) {
		t.Fatal(err)
	}
}

func TestLegacyCloseHasDifferentResponseContract(t *testing.T) {
	c := New("M", "fixture-secret", true)
	c.SetHTTPClient(&http.Client{Transport: queryFixtureTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/trade/closeOrder.action" || r.ParseForm() != nil || r.PostForm.Has("p0_Version") || !strings.EqualFold(r.PostForm.Get("hmac"), unionFixtureSign("MOALIPAY_NATIVEJ")) {
			t.Fatal("mixed tradeRt and legacy fields")
		}
		payload := `{"r1_MerchantNo":"M","ra_Status":"100","rb_Code":"100","hmac":"` + unionFixtureSign("M100100") + `"}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(payload)), Request: r}, nil
	})})
	if _, err := c.LegacyClose(t.Context(), "O", "ALIPAY_NATIVE", "J"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.LegacyClose(t.Context(), "O", "UNIONPAY_APP", ""); err == nil {
		t.Fatal("unsupported product")
	}
}
