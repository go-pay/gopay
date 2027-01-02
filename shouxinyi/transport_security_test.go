package shouxinyi

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/go-pay/gopay/internal/paywire"
	"github.com/go-pay/gopay/shouxinyi/utils"
)

func TestInjectedHTTPClientDisablesRedirects(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	var client Client
	client.New("merchant", "partner", key, &key.PublicKey)
	client.SetHTTPClient(&http.Client{Timeout: 60 * time.Second})
	if client.httpClient.CheckRedirect(nil, nil) != http.ErrUseLastResponse || client.httpClient.Timeout != 30*time.Second {
		t.Fatal("injected HTTP policy was not restricted")
	}
	copyClient, err := client.WithHTTPClient(&http.Client{Timeout: time.Second})
	if err != nil || copyClient.httpClient.CheckRedirect(nil, nil) != http.ErrUseLastResponse {
		t.Fatal("copied HTTP policy was not restricted")
	}
}

func TestCallbackRejectsDuplicateOuterAndPlaintextFields(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	var client Client
	client.New("merchant", "partner", key, &key.PublicKey)
	if _, err := client.VerifyCallback([]byte(`{"data":"x","DATA":"y"}`), "x"); err == nil {
		t.Fatal("duplicate callback envelope accepted")
	}
	aesKey := "1234567890abcdef"
	encryptedKey, err := utils.PublicEncrypt(aesKey, &key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	encryptedData, err := utils.AesECBEncrypt(`{"merchantId":"merchant","merchantId":"other","hmac":"x"}`, aesKey)
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(CallbackEnvelope{Data: encryptedData})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.VerifyCallback(body, encryptedKey); err == nil || !errors.Is(err, paywire.ErrMessage) && !strings.Contains(err.Error(), "JSON") {
		t.Fatal("duplicate callback plaintext accepted")
	}
}
