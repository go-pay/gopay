package huiju

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func contextFastpayClient(t *testing.T, url string) *FastpayClient {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return &FastpayClient{
		MchNo: "SYNTHETIC", priv: key, platformPub: &key.PublicKey,
		baseURL: url, httpClient: &http.Client{Timeout: time.Second},
	}
}

func TestCanceledContextPreventsHuijuIO(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		calls.Add(1)
	}))
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	join := New("SYNTHETIC", "synthetic-key", false)
	join.BaseURL = server.URL + "/"
	if _, err := join.WithContext(ctx).UniPayApi(BodyMap{"p2_OrderNo": "SYNTHETIC", "p5_ProductName": "Test", "p3_Amount": "1.00", "p4_Cur": "1", "qa_TradeMerchantNo": "T", "q1_FrpCode": "WEIXIN_NATIVE"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("join canceled context: %v", err)
	}
	if _, err := join.QueryOrderVerifiedContext(ctx, "SYNTHETIC"); !errors.Is(err, context.Canceled) {
		t.Fatalf("verified query canceled context: %v", err)
	}
	fast := contextFastpayClient(t, server.URL)
	if _, err := fast.DoRequestContext(ctx, "/fastpay", "test.method", "1.0", map[string]any{"id": "synthetic"}, ""); !errors.Is(err, context.Canceled) {
		t.Fatalf("fastpay canceled context: %v", err)
	}
	if got := calls.Load(); got != 0 {
		t.Fatalf("canceled calls reached provider: %d", got)
	}
}

func TestHuijuInflightRequestCancellation(t *testing.T) {
	for _, name := range []string{"join", "fastpay"} {
		t.Run(name, func(t *testing.T) {
			entered := make(chan struct{}, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				entered <- struct{}{}
				select {
				case <-r.Context().Done():
				case <-time.After(300 * time.Millisecond):
				}
			}))
			defer server.Close()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			result := make(chan error, 1)
			var fast *FastpayClient
			if name == "fastpay" {
				fast = contextFastpayClient(t, server.URL)
			}
			go func() {
				if name == "join" {
					join := New("SYNTHETIC", "synthetic-key", false)
					join.BaseURL = server.URL + "/"
					_, err := join.WithContext(ctx).UniPayApi(BodyMap{"p2_OrderNo": "SYNTHETIC", "p5_ProductName": "Test", "p3_Amount": "1.00", "p4_Cur": "1", "qa_TradeMerchantNo": "T", "q1_FrpCode": "WEIXIN_NATIVE"})
					result <- err
					return
				}
				_, err := fast.DoRequestContext(ctx, "/fastpay", "test.method", "1.0", map[string]any{"id": "synthetic"}, "")
				result <- err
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
		})
	}
}
