package yeepay

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-pay/gopay"
	"github.com/go-pay/gopay/internal/paywire"
)

func contextTestClient(t *testing.T, serverURL string) *Client {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	privateDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	publicDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	c, err := NewClient("fixture-app", "FIXTURE-MERCHANT", "", base64.StdEncoding.EncodeToString(privateDER), base64.StdEncoding.EncodeToString(publicDER), serverURL)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

type yeepayRoundTripFunc func(*http.Request) (*http.Response, error)

func (f yeepayRoundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestSetHttpClientUsesPerClientTransport(t *testing.T) {
	payClient := contextTestClient(t, "https://fixture.invalid/yop-center")
	var calls atomic.Int32
	payClient.SetHttpClient(&http.Client{Transport: yeepayRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls.Add(1)
		if req.URL.Host != "fixture.invalid" || req.Method != http.MethodPost {
			t.Fatalf("unexpected request: %s %s", req.Method, req.URL)
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"result":{"code":"00000"}}`)),
			Request:    req,
		}, nil
	})})
	if _, err := payClient.PostForm("/rest/v1.0/test", map[string]string{"id": "fixture"}); !errors.Is(err, gopay.VerifySignatureErr) {
		t.Fatalf("configured transport request failed: %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("configured transport call count = %d", calls.Load())
	}
}

func TestRequestContextKeepsUnsignedEvidenceBounded(t *testing.T) {
	client := contextTestClient(t, "http://127.0.0.1:65534")
	client.SetHttpClient(&http.Client{Transport: yeepayRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"result":{"code":"00000","orderId":"ORDER"}}`)),
			Request:    req,
		}, nil
	})})

	evidence, err := client.RequestContext(t.Context(), http.MethodGet, "/rest/v1.0/trade/order/query", map[string]string{"orderId": "ORDER"}, false)
	if err != nil || string(evidence.Result) != `{"code":"00000","orderId":"ORDER"}` || evidence.ResponseSigned || evidence.RequestAuthenticated {
		t.Fatalf("unexpected unsigned evidence: %+v err=%v", evidence, err)
	}
	if _, err := client.RequestContext(t.Context(), http.MethodGet, "/rest/v1.0/trade/order/query", map[string]string{"orderId": "ORDER"}, true); !errors.Is(err, gopay.VerifySignatureErr) {
		t.Fatalf("unsigned response accepted when required: %v", err)
	}
}

func TestYeepayCanceledContextSkipsProvider(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		calls.Add(1)
	}))
	defer server.Close()
	payClient := contextTestClient(t, server.URL)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := payClient.PostFormContext(ctx, "/test", map[string]string{"id": "fixture"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("post canceled context: %v", err)
	}
	if _, err := payClient.GetQueryContext(ctx, "/test", map[string]string{"id": "fixture"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("get canceled context: %v", err)
	}
	if _, err := payClient.QueryOrderVerifiedContext(ctx, "ORDER"); !errors.Is(err, context.Canceled) {
		t.Fatalf("verified query canceled context: %v", err)
	}
	if got := calls.Load(); got != 0 {
		t.Fatalf("canceled calls reached provider: %d", got)
	}
}

func TestYeepayInflightContextCancellation(t *testing.T) {
	for _, method := range []string{"post", "get", "verified-query"} {
		t.Run(method, func(t *testing.T) {
			entered := make(chan struct{}, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				entered <- struct{}{}
				select {
				case <-r.Context().Done():
				case <-time.After(300 * time.Millisecond):
				}
			}))
			defer server.Close()
			payClient := contextTestClient(t, server.URL)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			originalTransport := http.DefaultClient.Transport
			result := make(chan error, 1)
			go func() {
				switch method {
				case "post":
					_, err := payClient.PostFormContext(ctx, "/test", map[string]string{"id": "fixture"})
					result <- err
				case "get":
					_, err := payClient.GetQueryContext(ctx, "/test", map[string]string{"id": "fixture"})
					result <- err
				default:
					payClient.SetHttpClient(server.Client())
					_, err := payClient.QueryOrderVerifiedContext(ctx, "ORDER")
					result <- err
				}
			}()
			select {
			case <-entered:
				cancel()
			case err := <-result:
				t.Fatalf("provider request did not start: %v", err)
			case <-time.After(time.Second):
				t.Fatal("provider request was not started")
			}
			select {
			case err := <-result:
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("inflight cancel: %v", err)
				}
			case <-time.After(time.Second):
				t.Fatal("canceled request did not return")
			}
			if http.DefaultClient.Transport != originalTransport {
				t.Fatal("DefaultClient transport was mutated")
			}
		})
	}
}

func TestScopedYopClientPreservesHTTPPolicy(t *testing.T) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	base := &http.Client{
		Timeout: 7 * time.Second, Jar: jar,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport:     http.DefaultTransport,
	}
	scoped := paywire.Client(base)
	if scoped == base || scoped.Timeout != base.Timeout || scoped.Jar != jar ||
		scoped.CheckRedirect == nil || base.Transport != http.DefaultTransport {
		t.Fatal("per-request clone changed shared HTTP policy")
	}
}
