package huiju

import (
	"crypto"
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
)

type fixtureGateway struct {
	m, p   *rsa.PrivateKey
	client *FastpayClient
}

func newFixtureGateway(t *testing.T) *fixtureGateway {
	t.Helper()
	m, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	p, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	enc := base64.StdEncoding.EncodeToString
	keys, err := NewFastpayRSA("M", enc(x509.MarshalPKCS1PrivateKey(m)), enc(x509.MarshalPKCS1PublicKey(&p.PublicKey)), "2")
	if err != nil {
		t.Fatal(err)
	}
	c, err := NewFastpayWithSecurity("M", "2", "https://gateway.invalid", keys, nil)
	if err != nil || c.priv != nil || c.platformPub != nil {
		t.Fatal("expected keyless IO client")
	}
	return &fixtureGateway{m, p, c}
}

func (f *fixtureGateway) sign(t testing.TB, data string, extra map[string]string) []byte {
	t.Helper()
	m := map[string]string{"sign_type": "2", "mch_no": "M", "biz_code": "JS000000", "biz_msg": "ok", "rand_str": strings.Repeat("r", 32), "data": data}
	for k, v := range extra {
		m[k] = v
	}
	var pairs []string
	for k, v := range m {
		if k != "sec_key" {
			pairs = append(pairs, k+"="+v)
		}
	}
	slices.Sort(pairs)
	h := md5.Sum([]byte(strings.Join(pairs, "&")))
	sig, err := rsa.SignPKCS1v15(rand.Reader, f.p, crypto.MD5, h[:])
	if err != nil {
		t.Fatal(err)
	}
	m["sign"] = base64.StdEncoding.EncodeToString(sig)
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func TestFastpayNotificationBoundaries(t *testing.T) {
	f := newFixtureGateway(t)
	c := f.client
	const pay = `{"mch_order_no":"O","jp_order_no":"J","bank_trx_no":"B","pay_success_time":"2026-01-02 03:04:05","order_status":"P1000","order_amount":1.00,"callback_param":"a+b&c"}`
	const refund = `{"refund_order_no":"R","refund_trx_no":"JR","refund_amount":"0.10","refund_status":100,"refund_way":"原路退回","refund_complete_time":"2026-01-02 03:04:05"}`
	const sign = `{"mch_order_no":"S","jp_order_no":"JS","op_type":"01","status":"02","sign_no":"SN","create_time":"2026-01-02 03:04:05"}`
	ctx := t.Context()
	if v, err := c.VerifyPaymentNotify(ctx, f.sign(t, pay, nil), ""); err != nil || v.Amount != "1.00" || v.BankNo != "B" {
		t.Fatal(err)
	}
	if v, err := c.VerifyRefundNotify(ctx, f.sign(t, refund, nil)); err != nil || v.Amount != "0.10" {
		t.Fatal(err)
	}
	if v, err := c.VerifyAgreementNotify(ctx, f.sign(t, sign, nil)); err != nil || v.SignNo != "SN" {
		t.Fatal(err)
	}
	for _, raw := range [][]byte{f.sign(t, refund, nil), f.sign(t, sign, nil), f.sign(t, pay, map[string]string{"mch_no": "other"}), f.sign(t, pay, map[string]string{"sign_type": "3"}), f.sign(t, pay, map[string]string{"method": MethodFaceCallback}), f.sign(t, pay, map[string]string{"resp_code": "SUCCESS"}), f.sign(t, strings.Replace(pay, "1.00", "0.0001", 1), nil), f.sign(t, strings.Replace(pay, `"J"`, `""`, 1), nil), f.sign(t, strings.Replace(pay, `"P1000"`, `"P1000","order_status":"P2000"`, 1), nil), f.sign(t, pay+"{}", nil), []byte("{}"), []byte(strings.Repeat("x", maxGatewayBody+1))} {
		if v, err := c.VerifyPaymentNotify(ctx, raw, ""); err == nil || v != nil {
			t.Fatal("inconsistent signed payment accepted")
		}
	}
	if _, err := c.VerifyPaymentNotify(ctx, f.sign(t, pay, nil), "OTHER"); err == nil {
		t.Fatal("wrong reporting merchant")
	}
	if _, err := c.VerifyRefundNotify(ctx, f.sign(t, pay, nil)); err == nil {
		t.Fatal("wrong refund type")
	}
	if _, err := c.VerifyAgreementNotify(ctx, f.sign(t, pay, nil)); err == nil {
		t.Fatal("wrong agreement type")
	}
	if _, err := c.WithSignType("3"); err == nil {
		t.Fatal("remote key profile silently changed")
	}
}

func TestFastpayRefundAndInputValidation(t *testing.T) {
	f := newFixtureGateway(t)
	calls := 0
	c, err := f.client.WithTransport(queryFixtureTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		var v, data map[string]string
		if r.URL.Path != "/refund" || json.NewDecoder(r.Body).Decode(&v) != nil || !RsaVerifyMD5(FastpaySignString(v), v["sign"], &f.m.PublicKey) || json.Unmarshal([]byte(v["data"]), &data) != nil || data["refund_order_no"] != "R" {
			t.Fatal("wrong refund wire")
		}
		if v["method"] == "fastPay.refund" {
			if data["refund_amount"] != "0.10" || data["org_mch_order_no"] != "O" {
				t.Fatal("missing original fields")
			}
		} else if v["method"] != "refund.query" || len(data) != 1 {
			t.Fatal("wrong query")
		}
		wire := f.sign(t, `{"refund_order_no":"R","refund_trx_no":"JR","refund_status":102,"refund_amount":0.10}`, map[string]string{"resp_code": "SUCCESS"})
		return &http.Response{StatusCode: 200, Request: r, Body: io.NopCloser(strings.NewReader(string(wire)))}, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	req := FastpayRefundReq{RefundOrderNo: "R", RefundAmount: "0.10", OrgOrderNo: "O", OrgReqTime: "2026-01-02 00:00:00", CallbackURL: "https://fixture.invalid/notify", FundsAccount: "ADVANCE"}
	if v, err := c.Refund(req); err != nil || v.Data["refund_amount"] != json.Number("0.10") {
		t.Fatal(err)
	}
	if _, err := c.QueryFastpayRefund("R"); err != nil {
		t.Fatal(err)
	}
	reject := func(_ *FastpayResp, err error) {
		t.Helper()
		if err == nil {
			t.Error("unsafe input")
		}
	}
	req.FundsAccount = "unknown"
	reject(c.Refund(req))
	reject(c.QueryFastpayRefund(""))
	reject(c.Query(FastpayQueryReq{}))
	reject(c.NetbankQuery(NetbankQueryReq{}))
	reject(c.AgreementPay(AgreementPayReq{SignNo: "sn", BankCardNo: "card"}))
	reject(c.AgreementUnSign(AgreementUnSignReq{}))
	reject(c.DirectPaySms(DirectPaySmsReq{}))
	reject(c.DirectSmsPay(DirectSmsPayReq{}))
	reject(c.DoRequest("//foo", "method", "1.0", nil, ""))
	if calls != 2 {
		t.Fatal("unexpected call count")
	}
}

func FuzzFastpayNotify(f *testing.F) {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		f.Fatal(err)
	}
	c := &FastpayClient{MchNo: "M", platformPub: &k.PublicKey}
	gateway := &fixtureGateway{p: k}
	const valid = `{"mch_order_no":"O","jp_order_no":"JP","bank_trx_no":"B","order_status":"P1000","order_amount":"1.00","pay_success_time":"2026-12-01 10:11:12"}`
	if _, err := c.VerifyPaymentNotify(f.Context(), gateway.sign(f, valid, nil), ""); err != nil {
		f.Fatal("valid payment seed rejected")
	}
	for _, raw := range []string{"", `{"sign":null}`, `{"biz_code":"JS000000","mch_no":"M","sign_type":"2","sign":"AA=="}`, "signed:" + valid, "signed:" + strings.Replace(valid, "1.00", "0.00", 1), "signed:" + `{"status":"02","order_status":"P1000"}`} {
		f.Add(raw)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		wire := []byte(raw)
		if payload, ok := strings.CutPrefix(raw, "signed:"); ok && len(payload) <= 32<<10 {
			wire = gateway.sign(t, payload, nil)
		}
		got, err := c.VerifyPaymentNotify(t.Context(), wire, "")
		if (err == nil) != (got != nil) || got != nil && (got.OrderNo == "" || got.TradeMerchant != "" || got.Status == "P3000") {
			t.Fatal("unverified payment fields")
		}
	})
}
