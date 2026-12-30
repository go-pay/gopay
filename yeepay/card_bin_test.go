package yeepay

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-pay/gopay/internal/paywire"
)

func TestQueryCardBINUsesOnlySignedReadEndpoint(t *testing.T) {
	const cardNo = "0000000000000000"
	platform, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	pub, _ := x509.MarshalPKIXPublicKey(&platform.PublicKey)
	var method, path, gotCard string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.Path
		if err := r.ParseForm(); err != nil {
			t.Error(err)
		}
		gotCard = r.Form.Get("bankCardNo")
		w.Header().Set("Content-Type", "application/json")
		raw := []byte(`{"result":{"code":"NOP00000","bankCode":"ICBC","bankName":"中国工商银行","bankCardType":"DEBIT","cardOrg":"UPOP","bankCardNo":"0000000000000000"}}`)
		digest := sha256.Sum256(raw)
		sig, err := rsa.SignPKCS1v15(rand.Reader, platform, crypto.SHA256, digest[:])
		if err != nil {
			t.Error(err)
			return
		}
		w.Header().Set("X-Yop-Sign", base64.RawURLEncoding.EncodeToString(sig))
		w.Write(raw)
	}))
	defer server.Close()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	privateKey, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	client, err := NewClient("app_test", "merchant", "merchant", base64.StdEncoding.EncodeToString(privateKey), base64.StdEncoding.EncodeToString(pub), server.URL)
	if err != nil {
		t.Fatal(err)
	}
	result, err := client.QueryCardBIN(context.Background(), cardNo)
	if err != nil {
		t.Fatal(err)
	}
	if method != http.MethodPost || path != cardBINPath || gotCard != cardNo || result.BankCode != "ICBC" || result.BankCardType != "DEBIT" {
		t.Fatalf("unexpected BIN query method=%s path=%s matched=%t result=%+v", method, path, gotCard == cardNo, result)
	}
	serialized, err := json.Marshal(result)
	if err != nil || strings.Contains(string(serialized), cardNo) {
		t.Fatalf("BIN result leaked card: %v", err)
	}
}

func TestParseCardBINResultRejectsFailureAndInvalidCardType(t *testing.T) {
	for _, raw := range []string{
		`{"code":"NOP00001","bankCode":"ICBC","bankName":"中国工商银行","bankCardType":"DEBIT"}`,
		`{"code":"NOP00000","bankCode":"ICBC","bankName":"中国工商银行","bankCardType":"UNKNOWN"}`,
		`{"code":"NOP00000","bankCode":"","bankName":"中国工商银行","bankCardType":"DEBIT"}`,
	} {
		if _, err := ParseCardBINResult(json.RawMessage(raw)); err == nil {
			t.Fatal("accepted invalid BIN result")
		}
	}
}

func TestQueryCardBINHonorsCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (&Client{}).QueryCardBIN(ctx, "0000000000000000"); err != context.Canceled {
		t.Fatalf("canceled BIN lookup continued: %v", err)
	}
}

func TestYOPCardBINRejectsAmbiguousOrNonObject(t *testing.T) {
	if v, err := ParseCardBINResult([]byte(strings.Repeat(" ", paywire.Limit+1))); v != nil || !errors.Is(err, paywire.ErrTooLarge) {
		t.Error("oversize BIN payload")
	}
	for _, bad := range []string{
		`{"code":"NOP00000","bankCode":"BANK","bankName":"test","bankCardType":"DEBIT","BANKCODE":"other"}`,
		`{"code":"NOP00000","bankCode":"BANK","bankName":"test","bankCardType":"DEBIT"}{}`,
		`{"code":12345}`,
	} {
		if result, err := ParseCardBINResult([]byte(bad)); result != nil || !errors.Is(err, paywire.ErrMessage) {
			t.Error("invalid BIN response returned")
		}
	}
}
