package yeepay

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"io"
	"net/http"
	"strings"
	"testing"
)

func signedYOPFixture(t *testing.T, merchant, platform *rsa.PrivateKey, body string) *Client {
	t.Helper()
	pr, _ := x509.MarshalPKCS8PrivateKey(merchant)
	pu, _ := x509.MarshalPKIXPublicKey(&platform.PublicKey)
	c, err := NewClient("app_demo", "M", "P", base64.StdEncoding.EncodeToString(pr), base64.StdEncoding.EncodeToString(pu), "https://gateway.invalid/yop-center")
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256([]byte(body))
	sig, err := rsa.SignPKCS1v15(rand.Reader, platform, crypto.SHA256, h[:])
	if err != nil {
		t.Fatal(err)
	}
	return c.SetHttpClient(&http.Client{Transport: yeepayRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		hdr := http.Header{}
		hdr.Set("X-Yop-Sign", base64.RawURLEncoding.EncodeToString(sig))
		return &http.Response{StatusCode: 200, Header: hdr, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})})
}

func TestVerifiedQueryBindsSignedIdentity(t *testing.T) {
	merchant, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	platform, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	const order = `{"result":{"merchantNo":"M","orderId":"O","code":"OPR00000","status":"SUCCESS","payAmount":"1.00","uniqueOrderNo":"Y"}}`
	for _, tc := range []struct{ name, body string }{
		{"other order", strings.Replace(order, `"O"`, `"O2"`, 1)},
		{"other merchant", strings.Replace(order, `"M"`, `"M2"`, 1)},
		{"other parent", strings.Replace(order, `"M"`, `"M","parentMerchantNo":"P2"`, 1)},
		{"no code", strings.Replace(order, `"code":"OPR00000",`, "", 1)},
		{"wrong product code", strings.Replace(order, "OPR00000", "00000", 1)},
		{"duplicate", strings.Replace(order, `"status"`, `"status":"FAIL","status"`, 1)},
		{"gateway error", strings.Replace(order, `"result"`, `"state":"FAILURE","result"`, 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := signedYOPFixture(t, merchant, platform, tc.body)
			if _, err := c.QueryOrderVerifiedContext(context.Background(), "O"); err == nil {
				t.Fatal("accepted inconsistent signed evidence")
			}
		})
	}
}
