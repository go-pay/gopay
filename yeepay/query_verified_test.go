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

type verifiedQueryFixtureTransport func(*http.Request) (*http.Response, error)

func (f verifiedQueryFixtureTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestQueryOrderRequiresPlatformSignature(t *testing.T) {
	var key, err = rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	var privateDER, privateErr = x509.MarshalPKCS8PrivateKey(key)
	if privateErr != nil {
		t.Fatal(privateErr)
	}
	var publicDER, publicErr = x509.MarshalPKIXPublicKey(&key.PublicKey)
	if publicErr != nil {
		t.Fatal(publicErr)
	}
	cli, err := NewClient("fixture-app", "FIXTURE-MERCHANT", "", base64.StdEncoding.EncodeToString(privateDER), base64.StdEncoding.EncodeToString(publicDER), "")
	if err != nil {
		t.Fatal(err)
	}
	for _, product := range []struct{ name, path, key, body string }{
		{"order", "/rest/v1.0/trade/order/query", "orderId", `{"state":"SUCCESS","result":{"code":"OPR00000","merchantNo":"FIXTURE-MERCHANT","orderId":"ORDER","uniqueOrderNo":"PROVIDER","status":"SUCCESS","payAmount":"1.00"}}`},
		{"payout", "/rest/v1.0/account/pay/system/query", "requestNo", `{"state":"SUCCESS","result":{"returnCode":"UA00000","merchantNo":"FIXTURE-MERCHANT","requestNo":"ORDER","orderNo":"PROVIDER","status":"SUCCESS","orderAmount":"1.00"}}`},
	} {
		for _, mode := range []string{"valid", "missing signature", "tampered"} {
			t.Run(product.name+"/"+mode, func(t *testing.T) {
				body := product.body
				var digest = sha256.Sum256([]byte(body))
				var signed, signErr = rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
				if signErr != nil {
					t.Fatal(signErr)
				}
				var signature = base64.RawURLEncoding.EncodeToString(signed)
				if mode == "missing signature" {
					signature = ""
				}
				if mode == "tampered" {
					body = strings.ReplaceAll(body, "1.00", "2.00")
				}
				var count int
				var httpClient = &http.Client{Transport: verifiedQueryFixtureTransport(func(req *http.Request) (*http.Response, error) {
					count++
					if req.Method != http.MethodGet || !strings.HasSuffix(req.URL.Path, product.path) || req.URL.Query().Get(product.key) != "ORDER" || req.URL.Query().Get("merchantNo") != "FIXTURE-MERCHANT" {
						t.Fatalf("wrong query %s %s", req.Method, req.URL)
					}
					var header = make(http.Header)
					header.Set("X-Yop-Sign", signature)
					return &http.Response{StatusCode: http.StatusOK, Header: header, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
				})}
				scope, err := cli.WithHttpClient(httpClient)
				if err != nil {
					t.Fatal(err)
				}
				query := scope.QueryOrderVerifiedContext
				if product.name == "payout" {
					query = scope.QueryPayoutVerifiedContext
				}
				result, queryErr := query(context.Background(), "ORDER")
				if mode == "valid" {
					if queryErr != nil || !strings.Contains(string(result), "PROVIDER") {
						t.Fatalf("signed query failed: %v", queryErr)
					}
				} else if queryErr == nil {
					t.Fatal("unsigned/tampered response accepted")
				}
				if count != 1 {
					t.Fatalf("unexpected retry count %d", count)
				}
			})
		}
	}
}
