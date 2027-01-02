package yeepay

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"

	"github.com/go-pay/gopay"
	"github.com/go-pay/gopay/internal/paywire"
)

type interruptedSigner struct {
	Security
	cancel context.CancelFunc
	fail   bool
}

func (s interruptedSigner) SignRequest(context.Context, SignInput) ([]byte, error) {
	s.cancel()
	if s.fail {
		return nil, errors.New("private signer diagnostic")
	}
	return []byte("unused"), nil
}

func TestRequestCancellationDuringSigning(t *testing.T) {
	for _, fail := range []bool{false, true} {
		ctx, cancel := context.WithCancel(t.Context())
		c, err := NewClientWithSecurity(Config{AppKey: "APP", MerchantNo: "M"}, interruptedSigner{cancel: cancel, fail: fail})
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		req, err := c.BuildRequest(ctx, http.MethodGet, orderQueryPath, nil)
		cancel()
		if req != nil || !errors.Is(err, context.Canceled) || strings.Contains(err.Error(), "private") {
			t.Fatal("cancellation lost after signing", err)
		}
	}
}

func TestRequestEvidenceSignaturePolicy(t *testing.T) {
	const body = `{"state":"SUCCESS","result":{"orderId":"DEMO","orderAmount":1.20}}`
	m, p := testKeys(t)
	c := signedYOPFixture(t, m, p, body)
	signed, err := c.RequestContext(t.Context(), "GET", orderQueryPath, nil, true)
	if err != nil || !signed.ResponseSigned || signed.RequestAuthenticated || string(signed.Result) != `{"orderId":"DEMO","orderAmount":1.20}` {
		t.Fatal("invalid signed evidence", err)
	}
	// No fixture below may reach the network, including the production-host case.
	c.ServerRoot = Gateway
	for _, tc := range []struct {
		name       string
		code       int
		signatures []string
		body       string
		want       error
	}{
		{"transport", 0, nil, "", paywire.ErrTransport},
		{"unavailable", 503, nil, "", nil},
		{"duplicate signature", 200, []string{"sig", "sig"}, body, gopay.VerifySignatureErr},
		{"bad optional signature", 200, []string{"invalid"}, body, gopay.VerifySignatureErr},
		{"invalid envelope", 200, nil, "[]", paywire.ErrMessage},
		{"unsigned acknowledgement", 200, nil, body, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			client, err := c.WithHttpClient(&http.Client{Transport: yeepayRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				calls++
				if tc.code == 0 {
					return nil, errors.New("private transport detail")
				}
				h := make(http.Header)
				for _, s := range tc.signatures {
					h.Add("X-Yop-Sign", s)
				}
				return &http.Response{Request: req, StatusCode: tc.code, Header: h, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})})
			if err != nil {
				t.Fatal(err)
			}
			got, err := client.RequestContext(t.Context(), "POST", orderQueryPath, nil, false)
			if calls != 1 || got.ResponseSigned {
				t.Fatal("unexpected retry or signature")
			}
			if tc.code == 503 {
				var e *HTTPError
				if !errors.As(err, &e) || e.StatusCode != 503 {
					t.Fatal("missing HTTP error", err)
				}
			} else if tc.want != nil {
				if !errors.Is(err, tc.want) || strings.Contains(err.Error(), "private") {
					t.Fatal("wrong error boundary", err)
				}
			} else if err != nil || got.RequestAuthenticated || string(got.Result) != string(signed.Result) {
				t.Fatal("incorrect unsigned outcome", err)
			}
			if err != nil && (got.Result != nil || got.RequestAuthenticated) {
				t.Fatal("unverified result escaped")
			}
		})
	}
	if _, err := c.RequestContext(t.Context(), "PATCH", orderQueryPath, nil, false); !errors.Is(err, paywire.ErrEndpoint) {
		t.Fatal(err)
	}
	if _, err := c.VerifyResponse(t.Context(), nil, make([]byte, paywire.Limit+1)); !errors.Is(err, paywire.ErrTooLarge) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.VerifyResponse(ctx, nil, nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestCashierEvidenceAllowsOnlySignedOrAuthenticatedUnsignedResponses(t *testing.T) {
	for _, tc := range []struct {
		name           string
		responseSigned bool
		requestAuth    bool
		wantErr        bool
	}{
		{name: "signed response", responseSigned: true},
		{name: "unsigned official HTTPS", requestAuth: true},
		{name: "unsigned custom endpoint", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := validateCashierEvidence(RequestEvidence{ResponseSigned: tc.responseSigned, RequestAuthenticated: tc.requestAuth})
			if (err != nil) != tc.wantErr {
				t.Fatalf("validateCashierEvidence() error=%v, wantErr=%v", err, tc.wantErr)
			}
		})
	}
}

func TestCashierOrderContextPropagatesRequestError(t *testing.T) {
	m, p := testKeys(t)
	c := signedYOPFixture(t, m, p, `{"result":{"code":"00000","uniqueOrderNo":"Y","cashierUrl":"https://cash.yeepay.com/cashier/uc?token=test"}}`)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := c.CashierOrderContext(ctx, Order{OrderID: "O", Amount: "1.00", GoodsName: "demo", NotifyURL: "https://notify.invalid"})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("CashierOrderContext() error=%v, want context.Canceled", err)
	}
}

func TestCashierOrderContextRejectsUnsignedNonOfficialEndpoint(t *testing.T) {
	m, p := testKeys(t)
	c := signedYOPFixture(t, m, p, `{"result":{"code":"00000","uniqueOrderNo":"Y","cashierUrl":"https://cash.yeepay.com/cashier/uc?token=test"}}`)
	client, err := c.WithHttpClient(&http.Client{Transport: yeepayRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{Request: req, StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"state":"SUCCESS","result":{"code":"00000","orderId":"O","orderAmount":"1.00","uniqueOrderNo":"Y","cashierUrl":"https://cash.yeepay.com/cashier/uc?token=test"}}`))}, nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.CashierOrderContext(t.Context(), Order{OrderID: "O", Amount: "1.00", GoodsName: "demo", NotifyURL: "https://notify.invalid"})
	if !errors.Is(err, paywire.ErrEndpoint) {
		t.Fatalf("CashierOrderContext() error=%v, want paywire.ErrEndpoint", err)
	}
}

func TestAuthenticatedEndpointUsesClientTransport(t *testing.T) {
	client, err := NewClientWithSecurity(Config{AppKey: "APP", MerchantNo: "M"}, &captureSecurity{})
	if err != nil || !client.AuthenticatedEndpoint() || (*Client)(nil).AuthenticatedEndpoint() {
		t.Fatal("default HTTPS policy missing", err)
	}
	dial := func(string, string) (net.Conn, error) { t.Fatal("network dispatch"); return nil, nil }
	for _, tc := range []struct {
		name      string
		transport http.RoundTripper
		ok        bool
	}{
		{"standard", &http.Transport{}, true},
		{"verified TLS", &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}}, true},
		{"wrong TLS name", &http.Transport{TLSClientConfig: &tls.Config{ServerName: "other.invalid"}}, false},
		{"certificate verification disabled", &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}, false},
		{"custom dialer", &http.Transport{DialTLS: dial}, false},
		{"custom context dialer", &http.Transport{DialTLSContext: func(_ context.Context, n, a string) (net.Conn, error) { return dial(n, a) }}, false},
		{"opaque", yeepayRoundTripFunc(func(*http.Request) (*http.Response, error) { t.Fatal("network dispatch"); return nil, nil }), false},
		{"typed nil", (*http.Transport)(nil), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clone, err := client.WithHttpClient(&http.Client{Transport: tc.transport})
			if err != nil || clone.AuthenticatedEndpoint() != tc.ok || !client.AuthenticatedEndpoint() {
				t.Fatal("transport policy was lost or shared", err)
			}
		})
	}
}

func TestMissingSignedIdentity(t *testing.T) {
	c := &Client{MerchantNo: "M", ParentMerchantNo: "P"}
	original := map[string]string{"orderId": "O", "requestNo": "R", "refundRequestId": "F", "batchNo": "B"}
	for _, tc := range []struct{ route, body string }{
		{"/rest/v1.0/balance/transfer_send", `{"errorCode":"BAC001","orderId":"O","batchNo":"OTHER"}`},
		{refundPath, `{"code":"OPR00000"}`},
		{orderQueryPath, `{"code":"OPR00000","orderId":"O","status":"SUCCESS"}`},
		{accountPayoutQueryPath, `{"returnCode":"UA00000","merchantNo":"M","status":"SUCCESS"}`},
		{refundQueryPath, `{"code":"OPR00000","merchantNo":"M","orderId":"O","status":"SUCCESS"}`},
		{orderQueryPath, `{"code":"OPR00000","merchantNo":"M","status":"SUCCESS"}`},
	} {
		if got, err := c.checkResult(tc.route, original, json.RawMessage(tc.body)); got != nil || !errors.Is(err, ErrIdentity) {
			t.Fatal("unbound result", tc.route, err)
		}
	}
	if err := resultCode(accountPayoutPath, resultFields{Code: "FAILED", ReturnCode: "UA00000"}); !errors.Is(err, ErrGateway) {
		t.Fatal("conflicting codes", err)
	}
}

func TestInvalidSignedAmountTypes(t *testing.T) {
	m, p := testKeys(t)
	fixture := func(data string) *Client { return signedYOPFixture(t, m, p, `{"result":`+data+`}`) }
	c := fixture(`{"code":"OPR00000","merchantNo":"M","status":"SUCCESS","orderId":"O","orderAmount":{}}`)
	if v, err := c.QueryOrderDetail(t.Context(), "O", "1.20"); v != nil || !errors.Is(err, paywire.ErrMessage) {
		t.Fatal(err)
	}
	c = fixture(`{"code":"OPR00000","merchantNo":"M","status":"SUCCESS","orderId":"O","refundRequestId":"F","refundAmount":[]}`)
	if v, err := c.QueryRefundDetail(t.Context(), RefundRequest{OrderID: "O", RefundRequestID: "F", Amount: "1.20"}); v != nil || !errors.Is(err, paywire.ErrMessage) {
		t.Fatal(err)
	}
	c = fixture(`{"returnCode":"UA00000","merchantNo":"M","requestNo":"R","status":"SUCCESS","orderAmount":true}`)
	if v, err := c.QueryPayoutDetail(t.Context(), "R", "1.20"); v != nil || !errors.Is(err, paywire.ErrMessage) {
		t.Fatal(err)
	}
}

func TestUnavailableClient(t *testing.T) {
	var c *Client
	ctx := t.Context()
	if got, err := NewClient("A", "M", "", "invalid", "bad", ""); got != nil || !errors.Is(err, ErrConfig) {
		t.Fatal(err)
	}
	if got, err := c.WithHttpClient(nil); got != nil || !errors.Is(err, ErrConfig) {
		t.Fatal(err)
	}
	if got, err := c.BuildRequest(ctx, "GET", orderQueryPath, nil); got != nil || !errors.Is(err, ErrConfig) {
		t.Fatal(err)
	}
	if _, err := c.RequestContext(ctx, "GET", orderQueryPath, nil, true); !errors.Is(err, ErrConfig) {
		t.Fatal(err)
	}
	if _, err := c.VerifyResponse(ctx, nil, nil); !errors.Is(err, ErrConfig) {
		t.Fatal(err)
	}
	if _, err := c.open(ctx, ""); !errors.Is(err, ErrConfig) {
		t.Fatal(err)
	}
	if err := c.notification(ctx, nil, nil); !errors.Is(err, ErrConfig) {
		t.Fatal(err)
	}
	if _, err := c.QueryOrderVerifiedContext(ctx, "O"); !errors.Is(err, ErrIdentity) {
		t.Fatal(err)
	}
	if _, err := c.QueryPayoutVerifiedContext(ctx, "P"); !errors.Is(err, ErrIdentity) {
		t.Fatal(err)
	}
	if _, err := c.Refund(ctx, RefundRequest{}); !errors.Is(err, ErrConfig) {
		t.Fatal(err)
	}
	if _, err := c.QueryRefund(ctx, "O", "F"); !errors.Is(err, ErrConfig) {
		t.Fatal(err)
	}
	if _, err := c.AccountPreparation("accountBalance", nil); err == nil {
		t.Fatal("missing account client")
	}
	if _, err := c.CreateIndividualPayout(nil); err == nil {
		t.Fatal("missing supplier client")
	}
	if _, err := c.CashierOrder(ctx, Order{}); !errors.Is(err, ErrConfig) {
		t.Fatal(err)
	}
	if _, err := c.VerifyRechargeResponse(ctx, nil, nil, RechargeOrder{}); !errors.Is(err, ErrConfig) {
		t.Fatal(err)
	}
	if message := (&BusinessError{Code: "unsafe code", Message: "private"}).Error(); message != "易宝业务失败" {
		t.Fatal("unsafe business error")
	}
}
