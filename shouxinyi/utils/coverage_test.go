package utils

import (
	"crypto"
	"crypto/aes"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"io"
	"math/big"
	"strings"
	"testing"
)

func TestUtilityCoverageBoundaries(t *testing.T) {
	key, err := aes.NewCipher([]byte("1234567890123456"))
	if err != nil {
		t.Fatal(err)
	}
	encryptor := NewECBEncryptEr(key)
	decryptor := NewECBDecryptEr(key)
	if encryptor.BlockSize() != aes.BlockSize || decryptor.BlockSize() != aes.BlockSize {
		t.Fatal("ECB block size changed")
	}
	for _, call := range []func(){
		func() { encryptor.CryptBlocks(make([]byte, 15), make([]byte, 16)) },
		func() { encryptor.CryptBlocks(make([]byte, 16), make([]byte, 15)) },
		func() { decryptor.CryptBlocks(make([]byte, 15), make([]byte, 16)) },
		func() { decryptor.CryptBlocks(make([]byte, 16), make([]byte, 15)) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Error("invalid ECB input did not panic")
				}
			}()
			call()
		}()
	}

	if GetRandomString(0) != "" {
		t.Fatal("zero random length changed")
	}
	if IsNull(nil) != "error" || IsNull([]string{"first", "second"}) != "first" {
		t.Fatal("IsNull behavior changed")
	}
	for _, length := range []int{-1, 0} {
		if got, err := randomStringFrom(nil, length); err == nil || got != "" {
			t.Fatalf("invalid random input accepted: length=%d got=%q err=%v", length, got, err)
		}
	}

	var b strings.Builder
	if err := appendValue(&b, json.Number("1e4")); err == nil {
		t.Fatal("exponent number accepted")
	}
	if err := appendValue(&b, struct{}{}); err == nil {
		t.Fatal("unsupported JSON value accepted")
	}
	if err := appendValue(&b, []any{json.Number("1.00"), nil, true, "text"}); err != nil || b.String() != "1#true#text#" {
		t.Fatalf("appendValue changed: %q %v", b.String(), err)
	}

	private, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	valid := []*rsa.PrivateKey{
		private,
		{PublicKey: private.PublicKey, D: big.NewInt(1), Primes: []*big.Int{big.NewInt(1)}},
	}
	for _, candidate := range valid {
		if validPrivateKey(candidate) && len(candidate.Primes) < 2 {
			t.Fatal("single-prime key accepted")
		}
	}
	invalid := []*rsa.PrivateKey{
		{PublicKey: private.PublicKey, D: big.NewInt(0), Primes: private.Primes},
		{PublicKey: private.PublicKey, D: big.NewInt(1), Primes: []*big.Int{private.Primes[0], nil}},
	}
	for _, candidate := range invalid {
		if validPrivateKey(candidate) {
			t.Fatal("invalid private key accepted")
		}
	}
	digest := Sha1("coverage")
	correctLength := base64.StdEncoding.EncodedLen(private.PublicKey.Size())
	if err := VerifySign("!", &private.PublicKey, strings.Repeat("A", correctLength)); err == nil {
		t.Fatal("invalid digest accepted")
	}
	if err := VerifySign(digest, &private.PublicKey, strings.Repeat("!", correctLength)); err == nil {
		t.Fatal("invalid signature encoding accepted")
	}
	if _, err := PrivateDecrypt(strings.Repeat("!", correctLength), private); err == nil {
		t.Fatal("invalid ciphertext encoding accepted")
	}
	if _, err := PrivateDecrypt(base64.StdEncoding.EncodeToString(make([]byte, private.Size())), private); err == nil {
		t.Fatal("invalid ciphertext padding accepted")
	}
	originalSigner := signPKCS1v15
	signPKCS1v15 = func(io.Reader, *rsa.PrivateKey, crypto.Hash, []byte) ([]byte, error) {
		return nil, errRSAInput
	}
	if _, err := Sign(digest, private); err == nil {
		t.Fatal("RSA signing error was swallowed")
	}
	signPKCS1v15 = originalSigner
	var nested strings.Builder
	if err := appendValue(&nested, []any{struct{}{}}); err == nil {
		t.Fatal("unsupported nested value accepted")
	}
}
