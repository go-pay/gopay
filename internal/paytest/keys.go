package paytest

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"testing"
)

// Keys 仅在测试进程内生成，商户与平台使用不同的密钥对。
type Keys struct {
	Merchant, Platform              *rsa.PrivateKey
	MerchantPrivate, PlatformPublic string
}

func requireNoError(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func NewKeys(t *testing.T) Keys {
	t.Helper()
	merchant, err := rsa.GenerateKey(rand.Reader, 2048)
	requireNoError(t, err)
	platform, err := rsa.GenerateKey(rand.Reader, 2048)
	requireNoError(t, err)
	private, err := x509.MarshalPKCS8PrivateKey(merchant)
	requireNoError(t, err)
	public, err := x509.MarshalPKIXPublicKey(&platform.PublicKey)
	requireNoError(t, err)
	return Keys{Merchant: merchant, Platform: platform, MerchantPrivate: base64.StdEncoding.EncodeToString(private), PlatformPublic: base64.StdEncoding.EncodeToString(public)}
}

// SignSHA256 按指定编码签署测试用原文。BadSign 场景改用错误密钥。
func (k Keys) SignSHA256(t *testing.T, text string, enc *base64.Encoding, bad bool) string {
	t.Helper()
	signer := k.Platform
	if bad {
		signer = k.Merchant
	}
	digest := sha256.Sum256([]byte(text))
	sig, err := rsa.SignPKCS1v15(rand.Reader, signer, crypto.SHA256, digest[:])
	requireNoError(t, err)
	return enc.EncodeToString(sig)
}
