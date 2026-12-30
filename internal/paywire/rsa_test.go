package paywire

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"math/big"
	"testing"
	"time"
)

func TestRSAFormats(t *testing.T) {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	pkcs8, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	pkix, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	var template = x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now(), NotAfter: time.Now().Add(time.Hour)}
	cert, err := x509.CreateCertificate(rand.Reader, &template, &template, &k.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		kind    string
		der     []byte
		private bool
	}{
		{"PRIVATE KEY", pkcs8, true}, {"RSA PRIVATE KEY", x509.MarshalPKCS1PrivateKey(k), true},
		{"CERTIFICATE", cert, false}, {"PUBLIC KEY", pkix, false}, {"RSA PUBLIC KEY", x509.MarshalPKCS1PublicKey(&k.PublicKey), false},
	} {
		block := pem.EncodeToMemory(&pem.Block{Type: tc.kind, Bytes: tc.der})
		for _, data := range [][]byte{tc.der, block, []byte(base64.StdEncoding.EncodeToString(tc.der))} {
			certKey, err := RSACertificate(data)
			if tc.kind == "CERTIFICATE" {
				if err != nil || !k.PublicKey.Equal(certKey) {
					t.Error("certificate input not supported", err)
				}
			} else if certKey != nil || !errors.Is(err, ErrKey) {
				t.Error("non-certificate accepted")
			}
			if tc.private {
				key, err := RSAPrivateKey(data)
				if err != nil || !k.Equal(key) {
					t.Error(tc.kind, err)
				}
			} else {
				key, err := RSAPublicKey(data)
				if err != nil || !k.PublicKey.Equal(key) {
					t.Error(tc.kind, err)
				}
			}
		}
		if _, err := keyDER(append([]byte("-----BEGIN BROKEN-----\n"), block...)); !errors.Is(err, ErrKey) {
			t.Error("ambiguous leading PEM block")
		}
		if _, err := keyDER(bytes.Repeat(block, 2)); !errors.Is(err, ErrKey) {
			t.Error("multiple keys accepted")
		}
	}
	other, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	priv, err := x509.MarshalPKCS8PrivateKey(other)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := x509.MarshalPKIXPublicKey(&other.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range [][]byte{priv, pub, {}, []byte("bad material!"), []byte("c3ludGhldGlj"), make([]byte, 1<<17)} {
		if _, err := RSAPrivateKey(raw); !errors.Is(err, ErrKey) {
			t.Fatal("bad private key input")
		}
		if _, err := RSAPublicKey(raw); !errors.Is(err, ErrKey) {
			t.Fatal("bad public key input")
		}
	}
}
