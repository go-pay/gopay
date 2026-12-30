package utils

import (
	"bytes"
	"crypto/aes"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

type failedEntropy struct{ err error }

func (r failedEntropy) Read([]byte) (int, error) { return 0, r.err }

func TestCryptographicRandomString(t *testing.T) {
	var value, err = randomStringFrom(bytes.NewReader(make([]byte, 128)), 16)
	if err != nil || value != strings.Repeat("0", 16) {
		t.Fatalf("protocol alphabet changed: %q %v", value, err)
	}
	var failure = errors.New("entropy source failed")
	value, err = randomStringFrom(failedEntropy{err: failure}, 16)
	if !errors.Is(err, failure) || value != "" {
		t.Fatalf("entropy failure not propagated: %q %v", value, err)
	}
	value, err = GenerateRandomString(16)
	if err != nil || len(value) != 16 || strings.Trim(value, "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ") != "" {
		t.Fatalf("invalid AES key shape: length=%d err=%v", len(value), err)
	}
}

func TestAESDecryptRejectsMalformedCiphertextWithoutPanic(t *testing.T) {
	const key = "1234567890abcdef"
	for _, value := range []string{"", "not-base64", base64.StdEncoding.EncodeToString([]byte{1})} {
		if _, err := AesECBDecrypt(value, key); err == nil {
			t.Fatalf("malformed ciphertext accepted: %q", value)
		}
	}
	var block, err = aes.NewCipher([]byte(key))
	if err != nil {
		t.Fatal(err)
	}
	for _, badPadding := range [][]byte{make([]byte, 16), append(bytes.Repeat([]byte{1}, 15), 17), append(bytes.Repeat([]byte{1}, 15), 2)} {
		var encrypted = make([]byte, 16)
		block.Encrypt(encrypted, badPadding)
		if _, err := AesECBDecrypt(base64.StdEncoding.EncodeToString(encrypted), key); err == nil {
			t.Fatal("invalid PKCS7 padding accepted")
		}
		if result := PKCS7UnPadding(badPadding); result != nil {
			t.Fatal("unchecked padding returned plaintext")
		}
	}
	if result := PKCS7UnPadding(nil); result != nil {
		t.Fatal("empty padding returned plaintext")
	}
	var ciphertext, encryptErr = AesECBEncrypt("合成协议数据", key)
	if encryptErr != nil {
		t.Fatal(encryptErr)
	}
	var plaintext, decryptErr = AesECBDecrypt(ciphertext, key)
	if decryptErr != nil || plaintext != "合成协议数据" {
		t.Fatalf("valid AES round trip changed: %v", decryptErr)
	}
}
