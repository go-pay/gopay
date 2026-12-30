package utils

import (
	"crypto/rand"
	"crypto/rsa"
	"testing"
)

func TestCanonicalJSONAndSignedCipherRoundTrip(t *testing.T) {
	const payload = `{"z":"last","a":"first","hmac":"fixture"}`
	sorted, err := GetMapSortJson(payload)
	if err != nil || sorted != "first#fixture#last#" {
		t.Fatalf("canonical order changed: %q %v", sorted, err)
	}
	unsigned, err := GetDelJson(payload, "hmac")
	if err != nil || unsigned != "first#last#" {
		t.Fatalf("hmac exclusion changed: %q %v", unsigned, err)
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	signature, err := Sign(Sha1(unsigned), key)
	if err != nil || signature == "" {
		t.Fatalf("RSA signing failed: %v", err)
	}
	if err := VerifySign(Sha1(unsigned), &key.PublicKey, signature); err != nil {
		t.Fatalf("RSA verification failed: %v", err)
	}
	if err := VerifySign(Sha1(unsigned+"tampered"), &key.PublicKey, signature); err == nil {
		t.Fatal("tampered canonical data passed verification")
	}
	const aesKey = "1234567890abcdef"
	ciphertext, err := AesECBEncrypt(payload, aesKey)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := AesECBDecrypt(ciphertext, aesKey)
	if err != nil || plain != payload {
		t.Fatalf("AES round trip failed: %q %v", plain, err)
	}
}
