package yeepay

import (
	"bytes"
	"context"
	"crypto"
	"crypto/aes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/go-pay/gopay"
)

func testKeys(t testing.TB) (*rsa.PrivateKey, *rsa.PrivateKey) {
	t.Helper()
	m, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	p, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return m, p
}

// Independent wire encoder. Only the merchant public key and simulated
// platform private key are available on this side of the transaction.
func notice(t testing.TB, recipient *rsa.PublicKey, platform *rsa.PrivateKey, data, mode string) string {
	t.Helper()
	h := sha256.Sum256([]byte(data))
	sig, err := rsa.SignPKCS1v15(rand.Reader, platform, crypto.SHA256, h[:])
	if err != nil {
		t.Fatal(err)
	}
	enc := base64.RawURLEncoding
	if mode == "tampered" {
		data = strings.Replace(data, "1.00", "2.00", 1)
	}
	msg := []byte(data + "$" + enc.EncodeToString(sig))
	if mode == "no separator" {
		msg = []byte("{}")
	}
	pad := 16 - len(msg)%16
	msg = append(msg, bytes.Repeat([]byte{byte(pad)}, pad)...)
	if mode == "bad length" {
		msg[len(msg)-1] = 254
	}
	if mode == "bad padding" {
		msg[len(msg)-1] = 0
	}
	key := make([]byte, 16)
	rand.Read(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(msg); i += 16 {
		block.Encrypt(msg[i:], msg[i:])
	}
	wrapped, err := rsa.EncryptPKCS1v15(rand.Reader, recipient, key)
	if err != nil {
		t.Fatal(err)
	}
	if mode == "incomplete" {
		msg = msg[:len(msg)-1]
	}
	return enc.EncodeToString(wrapped) + "$" + enc.EncodeToString(msg) + "$AES$SHA256"
}

func TestNotificationContract(t *testing.T) {
	m, p := testKeys(t)
	c := signedYOPFixture(t, m, p, "{}")
	const pay = `{"orderId":"O","uniqueOrderNo":"Y","merchantNo":"M","parentMerchantNo":"P","orderAmount":"1.00","payAmount":"1.00","realPayAmount":"0.90","status":"SUCCESS","memo":"a$b","channelTrxId":"W","bankOrderId":"B"}`
	const refund = `{"orderId":"O","uniqueOrderNo":"Y","merchantNo":"M","parentMerchantNo":"P","refundRequestId":"R","uniqueRefundNo":"YR","refundAmount":1.00,"cashRefundFee":"0.90","realRefundAmount":"1.10","returnMerchantFee":"0.10","status":"SUCCESS"}`
	const payout = `{"requestNo":"P1","orderNo":"YP","merchantNo":"M","orderAmount":"1.00","isReversed":true,"status":"SUCCESS"}`
	body := func(data string) []byte {
		return []byte(url.Values{"customerIdentification": {"app_demo"}, "response": {notice(t, &m.PublicKey, p, data, "")}}.Encode())
	}
	payment, ret, transfer := body(pay), body(refund), body(payout)
	ctx := t.Context()
	a, err := c.VerifyPaymentNotify(ctx, payment)
	if err != nil || a.ChannelTrxID != "W" || a.BankOrderID != "B" || a.PayAmount != "1.00" || a.RealPayAmount != "0.90" {
		t.Fatalf("payment shape %v", err)
	}
	b, err := c.VerifyRefundNotify(ctx, ret)
	if err != nil || b.RefundRequestID != "R" || b.RefundAmount != "1.00" || b.Status != "SUCCESS" || b.RealRefundAmount != "1.10" || b.CashRefundFee != "0.90" || b.ReturnMerchantFee != "0.10" {
		t.Fatalf("refund shape %v", err)
	}
	d, err := c.VerifyPayoutNotify(ctx, transfer)
	if err != nil || !d.IsReversed || d.RequestNo != "P1" {
		t.Fatalf("payout reversal %v", err)
	}
	if _, err = c.VerifyRefundNotify(ctx, payment); err == nil {
		t.Fatal("payment accepted as refund")
	}
	if _, err = c.VerifyPayoutNotify(ctx, ret); err == nil {
		t.Fatal("refund accepted as payout")
	}
	for _, bad := range [][]byte{ret, transfer, body(strings.Replace(pay, `"M"`, `"other"`, 1)), body(strings.Replace(pay, `"P"`, `"other"`, 1)), body(strings.ReplaceAll(pay, "1.00", "1e3")), body(strings.Replace(pay, `"orderId"`, `"orderId":"a","orderId"`, 1)), body(strings.Replace(pay, `"Y"`, `""`, 1)), append(bytes.Clone(payment), []byte("&response=bad")...), bytes.Replace(payment, []byte("app_demo"), []byte("other"), 1)} {
		if result, err := c.VerifyPaymentNotify(ctx, bad); err == nil || result != nil {
			t.Fatal("misbound notification accepted")
		}
	}
	for _, mode := range []string{"no separator", "bad length", "bad padding", "incomplete", "tampered"} {
		if result, err := c.DecryptNotify(notice(t, &m.PublicKey, p, pay, mode)); !errors.Is(err, gopay.VerifySignatureErr) || result != nil {
			t.Fatalf("invalid %s", mode)
		}
	}
	wire := notice(t, &m.PublicKey, p, pay, "")
	for _, input := range []string{"", "$$$", "a$b$AES$SHA256", wire + "$", strings.Replace(wire, "SHA256", "MD5", 1), strings.Repeat("a", (1<<20)+1), notice(t, &p.PublicKey, p, pay, ""), notice(t, &m.PublicKey, m, pay, "")} {
		if got, err := c.DecryptNotify(input); err == nil || got != nil || strings.Contains(err.Error(), "orderId") {
			t.Fatal("invalid envelope admitted")
		}
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := c.VerifyPaymentNotify(cancelled, payment); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func FuzzYOPNotification(f *testing.F) {
	merchant, platform := testKeys(f)
	c, err := NewClientWithSecurity(Config{AppKey: "a", MerchantNo: "m"}, &rsaSecurity{merchant, &platform.PublicKey})
	if err != nil {
		f.Fatal(err)
	}
	const valid = `{"merchantNo":"m","parentMerchantNo":"m","orderId":"O","orderAmount":"1.00","payAmount":"1.00","uniqueOrderNo":"Y","status":"SUCCESS"}`
	if raw, err := c.DecryptNotify(notice(f, &merchant.PublicKey, platform, valid, "")); err != nil || string(raw) != valid {
		f.Fatal("valid envelope unreachable")
	}
	for _, v := range []string{"a$b$AES$SHA256", "$bad$0$1", "", strings.Repeat("0", 342) + "$AQ$AES$SHA256", "signed:" + valid, "signed:" + strings.Replace(valid, `"m"`, `"other"`, 1), "signed:" + `{"merchantNo":"m","merchantNo":"x"}`} {
		f.Add(v)
	}
	f.Fuzz(func(t *testing.T, wire string) {
		payload, signed := strings.CutPrefix(wire, "signed:")
		if signed && len(payload) <= 32<<10 {
			wire = notice(t, &merchant.PublicKey, platform, payload, "")
			form := url.Values{"customerIdentification": {"a"}, "response": {wire}}.Encode()
			got, err := c.VerifyPaymentNotify(t.Context(), []byte(form))
			if (err == nil) != (got != nil) || got != nil && (got.MerchantNo != "m" || got.OrderID == "" || got.ParentMerchantNo != "m") {
				t.Fatal("unverified payment fields")
			}
			return
		}
		data, err := c.DecryptNotify(wire)
		if err != nil && data != nil || err == nil && !json.Valid(data) {
			t.Fatal("invalid notification result")
		}
	})
}

func TestNotificationInvalidEnvelopeReturnsNoData(t *testing.T) {
	m, p := testKeys(t)
	s := &rsaSecurity{merchant: m, platform: &p.PublicKey}
	enc := base64.RawURLEncoding
	wire := enc.EncodeToString(bytes.Repeat([]byte{0xff}, m.Size())) + "$" + enc.EncodeToString(make([]byte, 16)) + "$AES$SHA256"
	if got, err := s.OpenNotification(t.Context(), wire); got != nil || !errors.Is(err, gopay.VerifySignatureErr) {
		t.Fatal("invalid envelope accepted", err)
	}
	for _, tc := range []struct{ key, size int }{{0, 16}, {16, 0}, {16, 17}} {
		data := bytes.Repeat([]byte{'x'}, tc.size)
		if got, err := s.openPayload(make([]byte, tc.key), data); got != nil || !errors.Is(err, gopay.VerifySignatureErr) || !bytes.Equal(data, make([]byte, tc.size)) {
			t.Fatal("invalid payload retained", err)
		}
	}
}
