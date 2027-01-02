package utils

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"math/big"
	"testing"
	"time"
)

func TestParsePublicKeyFromCert(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	cert := x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Unix(0, 0), NotAfter: time.Unix(100, 0)}
	der, err := x509.CreateCertificate(rand.Reader, &cert, &cert, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	block := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	for name, raw := range map[string][]byte{"der": der, "pem": block, "base64": []byte(base64.StdEncoding.EncodeToString(der))} {
		pub, err := ParsePublicKeyFromCert(raw)
		if err != nil || pub == nil || !key.PublicKey.Equal(pub) {
			t.Error("cannot load", name)
		}
	}
	other, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	wrong, err := x509.CreateCertificate(rand.Reader, &cert, &cert, &other.PublicKey, other)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]byte{nil, wrong, bytes.Repeat(block, 2), append(block, []byte("extra")...), x509.MarshalPKCS1PublicKey(&key.PublicKey), pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})} {
		if pub, err := ParsePublicKeyFromCert(bad); pub != nil || err == nil {
			t.Error("not a single RSA certificate")
		}
	}
}
