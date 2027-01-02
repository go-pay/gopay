package shouxinyi

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/go-pay/gopay/internal/paywire"
	"github.com/go-pay/gopay/shouxinyi/utils"
)

type rewriteTransport struct {
	target *url.URL
	base   http.RoundTripper
}

func (rt rewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	copyReq := req.Clone(req.Context())
	copyURL := *req.URL
	copyURL.Scheme, copyURL.Host = rt.target.Scheme, rt.target.Host
	copyReq.URL = &copyURL
	return rt.base.RoundTrip(copyReq)
}
func transportTestClient(t *testing.T, server *httptest.Server) (*Client, *rsa.PrivateKey) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	var client Client
	client.New("merchant", "partner", key, &key.PublicKey)
	target, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	client.SetHTTPClient(&http.Client{Timeout: time.Second, Transport: rewriteTransport{
		target: target, base: http.DefaultTransport,
	}})
	return &client, key
}

func encryptedReply(t *testing.T, w http.ResponseWriter, key *rsa.PrivateKey, payload string) {
	t.Helper()
	aesKey := "1234567890abcdef"
	encryptedKey, err := utils.PublicEncrypt(aesKey, &key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	data, err := utils.AesECBEncrypt(payload, aesKey)
	if err != nil {
		t.Fatal(err)
	}
	w.Header().Set("encryptKey", encryptedKey)
	_ = json.NewEncoder(w).Encode(ResponseBack{Data: data})
}

func signedReply(t *testing.T, key *rsa.PrivateKey) string {
	t.Helper()
	payload := `{"status":"SUCCESS","code":"0000","merchantId":"merchant","partnerId":"partner","requestId":"test-request"}`
	sorted, err := utils.GetMapSortJson(payload)
	if err != nil {
		t.Fatal(err)
	}
	signature, err := utils.Sign(utils.Sha1(sorted), key)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(map[string]string{"status": "SUCCESS", "code": "0000", "merchantId": "merchant", "partnerId": "partner", "requestId": "test-request", "hmac": signature})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func testRequest() *CommonReq { return &CommonReq{RequestId: "test-request"} }
func TestExecuteRequestContextTransport(t *testing.T) {
	cases := []struct {
		name    string
		status  int
		payload string
		wantErr string
	}{
		{"signed success", 200, "signed", ""},
		{"missing signature", 200, `{"status":"SUCCESS","code":"0000"}`, "缺少签名"},
		{"unsigned business error", 200, `{"status":"ERROR","merchantId":"merchant","code":"E1004008","error":"订单不存在"}`, "E1004008"},
		{"unsigned limit rejection", 200, `{"status":"ERROR","merchantId":"merchant","code":"BE000026","error":"超过渠道单笔或单日限额"}`, "BE000026"},
		{"unsigned error wrong merchant", 200, `{"status":"ERROR","merchantId":"other","code":"E1004008","error":"订单不存在"}`, "商户"},
		{"unsigned error wrong request", 200, `{"status":"ERROR","merchantId":"merchant","requestId":"other","code":"E1004008"}`, "订单号"},
		{"unsigned error missing code", 200, `{"status":"ERROR","merchantId":"merchant","error":"订单不存在"}`, "错误码"},
		{"unsigned failed", 200, `{"status":"FAILED","merchantId":"merchant"}`, "缺少签名"},
		{"error invalid signature", 200, `{"status":"ERROR","merchantId":"merchant","code":"E1004008","hmac":"invalid"}`, "签名"},
		{"invalid signature", 200, `{"status":"SUCCESS","hmac":"invalid"}`, "签名"},
		{"malformed payload", 200, "{", "解析响应"},
		{"bad wrapper", 200, "bad-wrapper", "封装"},
		{"wrapper error", 200, "wrapper-error", "报告错误"},
		{"missing data", 200, "missing-data", "缺少data"},
		{"missing header", 200, "missing-header", "缺少encryptKey"},
		{"oversize", 200, "oversize", "超过1MiB"},
		{"http error", 502, "sensitive-card-6222", "HTTP错误"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var key *rsa.PrivateKey
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.status != 200 {
					w.WriteHeader(tc.status)
					_, _ = w.Write([]byte(tc.payload))
					return
				}
				if tc.payload == "signed" {
					aesKey, err := utils.PrivateDecrypt(r.Header.Get("encryptKey"), key)
					if err != nil {
						t.Errorf("request key decrypt: %v", err)
						return
					}
					ciphertext, _ := io.ReadAll(r.Body)
					plain, err := utils.AesECBDecrypt(string(ciphertext), aesKey)
					if err != nil {
						t.Errorf("request data decrypt: %v", err)
						return
					}
					var sent CommonReq
					_ = json.Unmarshal([]byte(plain), &sent)
					sorted, _ := utils.GetDelJson(plain, "hmac")
					if err := utils.VerifySign(utils.Sha1(sorted), &key.PublicKey, sent.Hmac); err != nil {
						t.Errorf("request signature: %v", err)
						return
					}
				}
				switch tc.payload {
				case "missing-header":
					_, _ = w.Write([]byte(`{"data":"x"}`))
				case "oversize":
					_, _ = w.Write([]byte(strings.Repeat("x", maxResponseBody+1)))
				case "bad-wrapper":
					secret, _ := utils.PublicEncrypt("1234567890abcdef", &key.PublicKey)
					w.Header().Set("encryptKey", secret)
					_, _ = w.Write([]byte("{"))
				case "missing-data", "wrapper-error":
					secret, _ := utils.PublicEncrypt("1234567890abcdef", &key.PublicKey)
					w.Header().Set("encryptKey", secret)
					if tc.payload == "wrapper-error" {
						_, _ = w.Write([]byte(`{"error":"sensitive-card-6222"}`))
					} else {
						_, _ = w.Write([]byte(`{}`))
					}
				default:
					payload := tc.payload
					if payload == "signed" {
						payload = signedReply(t, key)
					}
					encryptedReply(t, w, key, payload)
				}
			}))
			defer server.Close()
			client, privateKey := transportTestClient(t, server)
			key = privateKey
			var result ResponseObject
			err := client.ExecuteRequestContext(context.Background(), "/test", testRequest(), &result)
			if tc.wantErr == "" {
				if err != nil || result.Hmac == "" {
					t.Fatalf("signed response failed: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("want %q error, got %v", tc.wantErr, err)
			}
			if tc.status != 200 {
				var httpErr *HTTPError
				if !errors.As(err, &httpErr) || httpErr.StatusCode != 502 || strings.Contains(err.Error(), "6222") || strings.Contains(err.Error(), "test-request") {
					t.Fatalf("unsafe HTTP error: %v", err)
				}
			}
		})
	}
}
func TestExecuteRequestContextCancellation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(100 * time.Millisecond):
		}
	}))
	defer server.Close()
	client, _ := transportTestClient(t, server)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var result ResponseObject
	if err := client.ExecuteRequestContext(ctx, "/test", testRequest(), &result); !errors.Is(err, context.Canceled) {
		t.Fatalf("want cancellation, got %v", err)
	}
	ctx, cancel = context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := client.ExecuteRequestContext(ctx, "/test", testRequest(), &result); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("want deadline, got %v", err)
	}
}

func TestExecuteRequestContextNilInputs(t *testing.T) {
	var client Client
	var result ResponseObject
	if err := client.ExecuteRequestContext(context.Background(), "/test", testRequest(), &result); err == nil {
		t.Fatal("missing key accepted")
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	client.New("merchant", "partner", key, &key.PublicKey)
	if err := client.ExecuteRequestContext(context.Background(), "/test", (*CommonReq)(nil), &result); err == nil {
		t.Fatal("nil request accepted")
	}
	if err := client.ExecuteRequestContext(context.Background(), "/test", testRequest(), (*ResponseObject)(nil)); err == nil {
		t.Fatal("nil response accepted")
	}
}

func TestBusinessErrorPreservesObservedFieldsWithoutLeakingCause(t *testing.T) {
	err := businessResponseError(`{"status":"ERROR","merchantId":"merchant","code":"E1004008","error":"订单不存在","cause":"private-bank-field"}`, "merchant", "", "requested-id")
	var business *BusinessError
	if !errors.As(err, &business) || business.Code != "E1004008" {
		t.Fatalf("typed business error lost: %v", err)
	}
	if business.RequestID != "" {
		t.Fatal("request context was invented as a provider-returned request ID")
	}
	if strings.Contains(err.Error(), "private-bank-field") || strings.Contains(err.Error(), "订单不存在") {
		t.Fatal("provider diagnostic cause leaked into public error")
	}
}

func TestNewClientRejectsUnsafeGatewayAddress(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	for _, baseURL := range []string{
		"http://gateway.example",
		"https://gateway.example/?next=https://other.example",
		"https://gateway.example/../other",
		"https://gateway.example/path#fragment",
	} {
		if client, err := NewClient("merchant", "partner", key, &key.PublicKey, baseURL); client != nil || err == nil {
			t.Fatalf("unsafe 首信易 gateway was accepted: %q", baseURL)
		}
	}
}

func TestNewClientRejectsUnsafeHeaderIdentity(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		merchant, partner string
	}{
		{merchant: " merchant", partner: "partner"},
		{merchant: "merchant\r\nInjected", partner: "partner"},
		{merchant: "merchant", partner: " partner"},
		{merchant: "merchant", partner: "partner\nInjected"},
	} {
		if client, err := NewClient(tc.merchant, tc.partner, key, &key.PublicKey, "https://fixture.invalid"); client != nil || err == nil {
			t.Fatalf("unsafe 首信易 header identity was accepted: %#v", tc)
		}
	}
}

func TestExecuteRequestRejectsUnsafePath(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	client, err := NewClient("merchant", "partner", key, &key.PublicKey, "https://fixture.invalid")
	if err != nil {
		t.Fatal(err)
	}
	var response ResponseObject
	for _, path := range []string{"", "test", "/test?query=1", "/test/../other", "/路径"} {
		if err := client.ExecuteRequestContext(t.Context(), path, testRequest(), &response); err == nil {
			t.Fatalf("unsafe 首信易 path was accepted: %q", path)
		}
	}
}

func TestShouxinyiRejectsDuplicateResponseAndWrongIdentity(t *testing.T) {
	client := &Client{MerchantID: "merchant", PartnerID: "partner"}
	if err := client.authenticate([]byte(`{"status":"SUCCESS","status":"FAILED"}`), false); !errors.Is(err, paywire.ErrMessage) {
		t.Fatal("duplicate response field was accepted")
	}
	if err := bindResponseIdentity(`{"status":"SUCCESS","merchantId":"other","requestId":"test-request"}`, "merchant", "partner", "test-request"); err == nil {
		t.Fatal("response from another merchant was accepted")
	}
	if err := bindResponseIdentity(`{"status":"SUCCESS","merchantId":"merchant","requestId":"other"}`, "merchant", "partner", "test-request"); err == nil {
		t.Fatal("response for another request was accepted")
	}
}
