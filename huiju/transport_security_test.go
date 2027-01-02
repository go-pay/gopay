package huiju

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func syntheticFastpayClient(t *testing.T, server *httptest.Server, key *rsa.PrivateKey) *FastpayClient {
	t.Helper()
	return &FastpayClient{
		MchNo: "SYNTHETIC_MERCHANT", priv: key, platformPub: &key.PublicKey,
		baseURL: server.URL, httpClient: &http.Client{Timeout: time.Second},
	}
}

func TestFastpayHTTPErrorDoesNotExposeBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("synthetic-card-4111111111111111"))
	}))
	defer server.Close()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	_, err = syntheticFastpayClient(t, server, key).DoRequest("/fastpay", "test.method", "1.0", map[string]any{"id": "synthetic"}, "")
	var httpErr *GatewayHTTPError
	if !errors.As(err, &httpErr) || httpErr.StatusCode != http.StatusBadGateway {
		t.Fatalf("expected safe HTTP error, got %v", err)
	}
	if strings.Contains(err.Error(), "4111111111111111") {
		t.Fatalf("response body leaked through error: %v", err)
	}
}

func TestFastpaySignedBusinessFailurePreserved(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fields := map[string]string{
			"resp_code": "SUCCESS", "biz_code": "SYNTHETIC_FAILURE",
			"mch_no": "SYNTHETIC_MERCHANT", "sign_type": "2",
			"biz_msg": "rejected", "data": `{"order_status":"FAIL"}`,
		}
		sign, err := RsaSignMD5(FastpaySignString(fields), key)
		if err != nil {
			t.Error(err)
			return
		}
		fields["sign"] = sign
		_ = json.NewEncoder(w).Encode(fields)
	}))
	defer server.Close()
	result, err := syntheticFastpayClient(t, server, key).DoRequest("/fastpay", "test.method", "1.0", map[string]any{"id": "synthetic"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if result.RespCode != "SUCCESS" || result.BizCode != "SYNTHETIC_FAILURE" ||
		result.Data["order_status"] != "FAIL" || result.Raw == "" {
		t.Fatalf("business response fields lost: %+v", result)
	}
}

func TestJoinClientRejectsUntrustedTLS(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"statusCode":2001}`))
	}))
	defer server.Close()
	client := New("SYNTHETIC_MERCHANT", "synthetic-key", true)
	client.BaseURL = server.URL + "/"
	_, err := client.UniPayApi(BodyMap{"p2_OrderNo": "SYNTHETIC_ORDER", "p5_ProductName": "Test", "p3_Amount": "1.00", "p4_Cur": "1", "qa_TradeMerchantNo": "T", "q1_FrpCode": "WEIXIN_NATIVE"})
	if err == nil {
		t.Fatal("untrusted TLS certificate was accepted")
	}
}

func TestFastpayTransportIsProductScoped(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	var parentCalls, productCalls atomic.Int32
	parent := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parentCalls.Add(1)
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer parent.Close()
	c := syntheticFastpayClient(t, parent, key)
	c.httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	rt := queryFixtureTransport(func(r *http.Request) (*http.Response, error) {
		productCalls.Add(1)
		if r.URL.Path != "/remit" {
			t.Fatal("non-remit request in dedicated transport")
		}
		return nil, errors.New("dedicated transport unavailable")
	})
	scoped, err := c.WithTransport(rt)
	if err != nil || scoped == c || scoped.httpClient == c.httpClient ||
		scoped.httpClient.Timeout != c.httpClient.Timeout || scoped.httpClient.CheckRedirect(nil, nil) != http.ErrUseLastResponse {
		t.Fatal("client copy lost timeout or redirect protection")
	}
	if _, err = scoped.WithContext(t.Context()).DoRequest("/remit", MethodRemitQuery, "2.0", nil, ""); !errors.Is(err, ErrInput) || productCalls.Load() != 0 || parentCalls.Load() != 0 {
		t.Fatal("empty query reached a transport")
	}
	if _, err = scoped.WithContext(t.Context()).DoRequest("/remit", MethodRemitQuery, "2.0", map[string]any{"merchant_order_no": "ORIGINAL"}, ""); err == nil || productCalls.Load() != 1 || parentCalls.Load() != 0 {
		t.Fatal("failed product transport must not fall through to default")
	}
	if _, err = c.DoRequest("/query", "fastPay.query", "1.1", map[string]any{"mch_order_no": "O", "org_mch_req_time": "2026-01-01 00:00:00"}, ""); err == nil || parentCalls.Load() != 1 || productCalls.Load() != 1 {
		t.Fatal("original client transport changed")
	}
	if _, err = c.WithTransport(nil); err == nil {
		t.Fatal("nil transport must not select the default client")
	}
}
