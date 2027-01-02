package utils

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"math/big"
	"strings"
	"testing"
)

func TestInvalidRSAKeysProduceErrors(t *testing.T) {
	data := Sha1("example")
	for _, k := range []*rsa.PrivateKey{nil, {}, {PublicKey: rsa.PublicKey{N: big.NewInt(0), E: 3}}} {
		if v, err := Sign(data, k); v != "" || err == nil {
			t.Error("signed with incomplete key")
		}
		if v, err := PrivateDecrypt(data, k); v != "" || err == nil {
			t.Error("decrypted with incomplete key")
		}
	}
	for _, k := range []*rsa.PublicKey{nil, {}, {N: big.NewInt(0), E: 3}, {N: big.NewInt(1), E: 0}} {
		if err := VerifySign(data, k, data); err == nil {
			t.Error("accepted incomplete public key")
		}
		if v, err := PublicEncrypt("fixture", k); v != "" || err == nil {
			t.Error("encrypted with incomplete key")
		}
	}
}

func TestRSARejectsBrokenBase64(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	data := Sha1("example")
	for _, bad := range []string{"", "!", "...", "invalid input"} {
		if v, err := Sign(bad, key); v != "" || err == nil {
			t.Error("invalid signing input")
		}
		if err := VerifySign(bad, &key.PublicKey, data); err == nil {
			t.Error("invalid digest")
		}
		if err := VerifySign(data, &key.PublicKey, bad); err == nil {
			t.Error("invalid signature")
		}
		if v, err := PrivateDecrypt(bad, key); v != "" || err == nil {
			t.Error("invalid ciphertext")
		}
	}
	message := strings.Repeat("x", 16)
	sealed, err := PublicEncrypt(message, &key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	plaintext, err := PrivateDecrypt(sealed, key)
	if err != nil || plaintext != message {
		t.Fatal("roundtrip failed")
	}
	if v, err := PublicEncrypt(strings.Repeat("x", key.Size()), &key.PublicKey); v != "" || err == nil {
		t.Error("oversized input accepted")
	}
	malformed := base64.StdEncoding.EncodeToString([]byte("test"))
	if v, err := PrivateDecrypt(malformed, key); v != "" || err == nil {
		t.Error("wrong ciphertext length")
	}
}

func TestInvalidBlockInputs(t *testing.T) {
	for _, size := range []int{-1, 0, 256} {
		if v := PKCS7Padding([]byte("message"), size); v != nil {
			t.Error("invalid block size")
		}
	}
	if v, err := AesECBEncrypt("message", "bad"); err == nil || v != "" {
		t.Error("wrong AES key size")
	}
	if v, err := AesECBDecrypt("YQ==", "bad"); err == nil || v != "" {
		t.Error("wrong AES key size")
	}
}
