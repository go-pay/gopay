package shouxinyi

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/go-pay/gopay/internal/paywire"
	"github.com/go-pay/gopay/shouxinyi/utils"
)

type shouxinyiRoundTripFunc func(*http.Request) (*http.Response, error)

func (f shouxinyiRoundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func buildShouxinyiCallbackEnvelope(t *testing.T, privateKey *rsa.PrivateKey, plaintext string) ([]byte, string) {
	t.Helper()
	aesKey := "1234567890abcdef"
	sorted, err := utils.GetDelJson(plaintext, "hmac")
	if err != nil {
		t.Fatal(err)
	}
	hmac, err := utils.Sign(utils.Sha1(sorted), privateKey)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal([]byte(plaintext), &fields); err != nil {
		t.Fatal(err)
	}
	fields["hmac"] = hmac
	plain, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	ciphertext, err := utils.AesECBEncrypt(string(plain), aesKey)
	if err != nil {
		t.Fatal(err)
	}
	encryptKey, err := utils.PublicEncrypt(aesKey, &privateKey.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(CallbackEnvelope{Data: ciphertext})
	if err != nil {
		t.Fatal(err)
	}
	return body, encryptKey
}

func TestVerifyPaymentAndTransferCallback(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	client, err := NewClient("MERCHANT", "PARTNER", key, &key.PublicKey, "")
	if err != nil {
		t.Fatal(err)
	}
	paymentBody, paymentKey := buildShouxinyiCallbackEnvelope(t, key, `{"merchantId":"MERCHANT","requestId":"REQ-1","status":"SUCCESS","orderAmount":"100","orderCurrency":"CNY","serialNumber":"S"}`)
	payment, err := client.VerifyCallback(paymentBody, paymentKey)
	if err != nil || payment.RequestId != "REQ-1" || payment.Status != "SUCCESS" {
		t.Fatalf("payment callback failed: %v %#v", err, payment)
	}
	transferBody, transferKey := buildShouxinyiCallbackEnvelope(t, key, `{"merchantId":"MERCHANT","requestId":"PAYOUT-1","status":"SUCCESS","amount":"100","currency":"CNY","serialNumber":"T"}`)
	transfer, err := client.VerifyTransferCallback(transferBody, transferKey)
	if err != nil || transfer.RequestId != "PAYOUT-1" || transfer.Status != TransferStatusSuccess {
		t.Fatalf("transfer callback failed: %v %#v", err, transfer)
	}
	if _, err := client.VerifyCallback(transferBody, transferKey); !errors.Is(err, ErrIdentity) {
		t.Error("transfer accepted as payment")
	}
	if _, err := client.VerifyTransferCallback(paymentBody, paymentKey); !errors.Is(err, ErrIdentity) {
		t.Error("payment accepted as transfer")
	}
	bad := string(paymentBody)
	if _, err := client.VerifyCallback([]byte(bad), "bad-key"); err == nil {
		t.Fatal("invalid callback key accepted")
	}
}

func TestNewClientUsesConfiguredBaseURLAndDoesNotMutateTransferInput(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	client, err := NewClient("MERCHANT", "PARTNER", key, &key.PublicKey, "https://fixture.invalid")
	if err != nil {
		t.Fatal(err)
	}
	if client.BaseURL() != "https://fixture.invalid" {
		t.Fatalf("unexpected base URL %q", client.BaseURL())
	}
	request := &TransferOrder{RequestId: "PAYOUT-1", Amount: "100", Currency: "CNY", NotifyUrl: "https://notify.invalid/", Payee: TransferPayee{Name: "test", BankCardNum: "TEST"}}
	// No network call is needed to verify that SingleTransfer makes a private
	// request copy before injecting merchant identity.
	client.SetHTTPClient(&http.Client{Transport: shouxinyiRoundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("fixture stop")
	})})
	if _, err := client.SingleTransfer(request); !errors.Is(err, paywire.ErrTransport) || strings.Contains(err.Error(), "fixture stop") {
		t.Fatalf("unexpected transfer error: %v", err)
	}
	if request.MerchantId != "" || request.PartnerId != "" {
		t.Fatal("transfer input was mutated")
	}
}

func TestNilClientTransferHelpersReturnErrors(t *testing.T) {
	var client *Client
	if _, err := client.SingleTransfer(&TransferOrder{}); err == nil {
		t.Fatal("nil client transfer accepted")
	}
	if _, err := client.SingleTransferQuery("REQ-1"); err == nil {
		t.Fatal("nil client transfer query accepted")
	}
}

func TestTransferContextCancellation(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	client, err := NewClient("MERCHANT", "PARTNER", key, &key.PublicKey, "https://fixture.invalid")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := client.SingleTransferContext(ctx, &TransferOrder{RequestId: "REQ-1"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("transfer cancellation lost: %v", err)
	}
	if _, err := client.SingleTransferQueryContext(ctx, "REQ-1"); !errors.Is(err, context.Canceled) {
		t.Fatalf("transfer query cancellation lost: %v", err)
	}
}
