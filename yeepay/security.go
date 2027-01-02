package yeepay

import (
	"bytes"
	"context"
	"crypto"
	"crypto/aes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"strings"

	"github.com/go-pay/gopay"
	"github.com/go-pay/gopay/internal/paywire"
	"github.com/yop-platform/yop-go-sdk/yop/request"
)

const signedHeaders = "x-yop-appkey;x-yop-content-sha256;x-yop-request-id"

// SignInput is one YOP request. Remote implementations must bind the
// authenticated caller to an allowed merchant, operation and key version.
type SignInput struct{ AppKey, MerchantNo, Method, Path, Timestamp, RequestID, Query, ContentSHA256 string }

func (i SignInput) auth() string { return "yop-auth-v3/" + i.AppKey + "/" + i.Timestamp + "/1800" }

// Canonical returns sensitive signing input. Never log it.
func (i SignInput) Canonical() []byte {
	return []byte(strings.Join([]string{i.auth(), i.Method, i.Path, i.Query,
		"x-yop-appkey:" + normalize(i.AppKey), "x-yop-content-sha256:" + i.ContentSHA256, "x-yop-request-id:" + i.RequestID}, "\n"))
}

// Security can live behind a context-aware RPC boundary. OpenNotification
// must authenticate before releasing plaintext. It never returns an AES key.
type Security interface {
	SignRequest(context.Context, SignInput) ([]byte, error)
	VerifyResponse(ctx context.Context, serial string, wire []byte, signature string) error
	OpenNotification(ctx context.Context, envelope string) ([]byte, error)
}

type rsaSecurity struct {
	merchant *rsa.PrivateKey
	platform *rsa.PublicKey
}

func normalizeIsvPrivateKey(s string) string {
	if b, _ := pem.Decode([]byte(strings.TrimSpace(s))); b != nil {
		return base64.StdEncoding.EncodeToString(b.Bytes)
	}
	return strings.Join(strings.Fields(s), "")
}

// NewRSA accepts PKCS#8 and PKCS#1 private keys, and PKIX or PKCS#1 public
// keys. Explicitly pin the merchant's platform key when managing rotations.
func NewRSA(private, public string) (Security, error) {
	der, err := base64.StdEncoding.DecodeString(normalizeIsvPrivateKey(private))
	if err != nil {
		return nil, ErrConfig
	}
	priv, err := x509.ParsePKCS1PrivateKey(der)
	if err != nil {
		key, err := x509.ParsePKCS8PrivateKey(der)
		if err != nil {
			return nil, ErrConfig
		}
		priv, _ = key.(*rsa.PrivateKey)
	}
	if public == "" {
		public = request.YOP_PLATFORM_PUBLIC_KEY
	}
	der, err = base64.StdEncoding.DecodeString(normalizeIsvPrivateKey(public))
	if err != nil {
		return nil, ErrConfig
	}
	pub, err := x509.ParsePKCS1PublicKey(der)
	if err != nil {
		key, err := x509.ParsePKIXPublicKey(der)
		if err != nil {
			return nil, ErrConfig
		}
		pub, _ = key.(*rsa.PublicKey)
	}
	if priv == nil || pub == nil || priv.N.BitLen() != 2048 || pub.N.BitLen() != 2048 || priv.Validate() != nil {
		return nil, ErrConfig
	}
	return &rsaSecurity{priv, pub}, nil
}

func (s *rsaSecurity) SignRequest(ctx context.Context, i SignInput) ([]byte, error) {
	if ctx == nil || s == nil {
		return nil, ErrConfig
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	digest := sha256.Sum256(i.Canonical())
	return rsa.SignPKCS1v15(rand.Reader, s.merchant, crypto.SHA256, digest[:])
}

func (s *rsaSecurity) verify(b []byte, sign string) error {
	if strings.ContainsAny(sign, "\r\n\t ") {
		return gopay.VerifySignatureErr
	}
	sig, err := base64.RawURLEncoding.Strict().DecodeString(sign)
	if err != nil {
		sig, err = base64.StdEncoding.Strict().DecodeString(sign)
	}
	h := sha256.Sum256(b)
	if err != nil || rsa.VerifyPKCS1v15(s.platform, crypto.SHA256, h[:], sig) != nil {
		return gopay.VerifySignatureErr
	}
	return nil
}

func (s *rsaSecurity) VerifyResponse(ctx context.Context, serial string, raw []byte, sign string) error {
	if s == nil || ctx == nil {
		return ErrConfig
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// The pinned key is the trust anchor. An untrusted serial cannot select
	// another key. Match YOP Go's synchronous whitespace convention only here.
	if s.verify(raw, sign) == nil {
		return nil
	}
	compact := strings.NewReplacer(" ", "", "\t", "", "\n", "").Replace(string(raw))
	if len(compact) == len(raw) {
		return gopay.VerifySignatureErr
	}
	return s.verify([]byte(compact), sign)
}

// OpenNotification implements the four-part RSA2048/AES/SHA256 envelope.
// Invalid envelopes share one error. Never release partial plaintext.
func (s *rsaSecurity) OpenNotification(ctx context.Context, wire string) ([]byte, error) {
	if ctx == nil || s == nil {
		return nil, ErrConfig
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	reject := gopay.VerifySignatureErr
	if len(wire) > paywire.Limit || strings.ContainsAny(wire, "\n\r\t ") {
		return nil, reject
	}
	parts := strings.SplitN(wire, "$", 5)
	if len(parts) != 4 || parts[2] != "AES" || parts[3] != "SHA256" {
		return nil, reject
	}
	decoder := base64.RawURLEncoding.Strict()
	wrapped, err := decoder.DecodeString(parts[0])
	if err != nil || len(wrapped) != s.merchant.Size() {
		return nil, reject
	}
	ciphertext, err := decoder.DecodeString(parts[1])
	if err != nil || len(ciphertext) == 0 || len(ciphertext)%aes.BlockSize != 0 {
		return nil, reject
	}
	session := make([]byte, 16)
	rand.Read(session)
	defer clear(session)
	if rsa.DecryptPKCS1v15SessionKey(rand.Reader, s.merchant, wrapped, session) != nil {
		return nil, reject
	}
	return s.openPayload(session, ciphertext)
}

// openPayload consumes the decoded buffer. Never return unverified plaintext.
func (s *rsaSecurity) openPayload(session, ciphertext []byte) ([]byte, error) {
	defer clear(ciphertext)
	reject := gopay.VerifySignatureErr
	block, err := aes.NewCipher(session)
	if err != nil || len(ciphertext) == 0 || len(ciphertext)%aes.BlockSize != 0 {
		return nil, reject
	}
	for i := 0; i < len(ciphertext); i += aes.BlockSize {
		block.Decrypt(ciphertext[i:], ciphertext[i:])
	}
	pad := int(ciphertext[len(ciphertext)-1])
	if pad < 1 || pad > aes.BlockSize || !bytes.Equal(ciphertext[len(ciphertext)-pad:], bytes.Repeat([]byte{byte(pad)}, pad)) {
		return nil, reject
	}
	data := ciphertext[:len(ciphertext)-pad]
	idx := bytes.LastIndexByte(data, '$')
	if idx <= 0 || s.verify(data[:idx], string(data[idx+1:])) != nil {
		return nil, reject
	}
	return bytes.Clone(data[:idx]), nil
}
