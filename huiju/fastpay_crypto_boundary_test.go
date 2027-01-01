package huiju

import (
	"bytes"
	"crypto/aes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"math/big"
	"strings"
	"testing"
)

func TestFastpayRejectsUnusableKeys(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	enc := base64.StdEncoding.EncodeToString
	for _, k := range []*rsa.PrivateKey{nil, {}, {PublicKey: rsa.PublicKey{N: big.NewInt(1), E: 3}, D: big.NewInt(1)}} {
		if v, err := RsaSignMD5("fixture", k); err == nil || v != "" {
			t.Error("invalid signer succeeded")
		}
		if v, err := RsaDecryptPKCS1("AA==", k); err == nil || v != "" {
			t.Error("invalid private key decrypted data")
		}
	}
	for _, k := range []*rsa.PublicKey{nil, {}} {
		if RsaVerifyMD5("fixture", "AA==", k) {
			t.Error("invalid verifier accepted a signature")
		}
		if v, err := RsaEncryptPKCS1("fixture", k); err == nil || v != "" {
			t.Error("invalid public key encrypted data")
		}
	}
	if RsaVerifyMD5("fixture", "%%%", &key.PublicKey) {
		t.Fatal("malformed signature accepted")
	}
	if v, err := RsaEncryptPKCS1(strings.Repeat("x", key.Size()), &key.PublicKey); err == nil || v != "" {
		t.Fatal("overlong plaintext was encrypted")
	}
	for _, b := range []string{"%%%", "AA=="} {
		if v, err := RsaDecryptPKCS1(b, key); err == nil || v != "" {
			t.Fatal("malformed ciphertext returned a value")
		}
	}
	pub, other, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pkcs8, err := x509.MarshalPKCS8PrivateKey(other)
	if err != nil {
		t.Fatal(err)
	}
	pkix, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{" ", "AA==", "%%%"} {
		if k, err := ParseRsaPrivateKey(raw); err == nil || k != nil {
			t.Error("invalid private key accepted")
		}
		if k, err := ParseRsaPublicKey(raw); err == nil || k != nil {
			t.Error("invalid public key accepted")
		}
	}
	if k, err := ParseRsaPrivateKey(enc(pkcs8)); err == nil || k != nil {
		t.Error("non-RSA private key accepted")
	}
	if k, err := ParseRsaPublicKey(enc(pkix)); err == nil || k != nil {
		t.Error("non-RSA public key accepted")
	}
}

func TestFastpayRejectsMalformedSealedValues(t *testing.T) {
	key := rand.Text()[:16]
	if _, err := AesECBEncrypt("fixture", "short"); err == nil {
		t.Fatal("bad encryption key accepted")
	}
	if _, err := AesECBDecrypt("AA==", "short"); err == nil {
		t.Fatal("bad decryption key accepted")
	}
	for _, s := range []string{"", "AA==", "%not-encoded"} {
		if text, err := AesECBDecrypt(s, key); err == nil || text != "" {
			t.Error("invalid encrypted value returned plaintext")
		}
	}
	b, err := aes.NewCipher([]byte(key))
	if err != nil {
		t.Fatal(err)
	}
	for _, block := range [][]byte{make([]byte, 16), bytes.Repeat([]byte{17}, 16), append(make([]byte, 15), 2)} {
		if value, err := pkcs7Unpad(block, aes.BlockSize); err == nil || value != nil {
			t.Fatal("invalid PKCS7 suffix accepted")
		}
		b.Encrypt(block, block)
		if text, err := AesECBDecrypt(base64.StdEncoding.EncodeToString(block), key); err == nil || text != "" {
			t.Error("malformed message produced plaintext")
		}
	}
}
