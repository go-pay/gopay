package yeepay

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/go-pay/gopay/internal/paywire"
)

func TestCashierRestrictsTokenExchange(t *testing.T) {
	var outside atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { outside.Add(1) }))
	defer target.Close()
	for _, location := range []string{target.URL + "/newpc/request/private", "/unsafe?next=/newpc/request/private", "/newpc/request/a/b", "/newpc/request/a%2Fb", "/newpc/request/"} {
		t.Run("invalid redirect", func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Location", location)
				w.WriteHeader(302)
			}))
			defer srv.Close()
			qr, err := FetchCashierQRCodeURLContext(t.Context(), srv.Client(), srv.URL, srv.URL+"/cashier/uc?token=private", "ALIPAY")
			if err == nil || qr != "" || strings.Contains(err.Error(), "private") {
				t.Fatal("unsafe redirect")
			}
		})
	}
	if outside.Load() != 0 {
		t.Fatal("followed redirect to another origin")
	}
}

func TestCashierChecksBeforeRequest(t *testing.T) {
	var calls int
	var client = &http.Client{Transport: yeepayRoundTripFunc(func(r *http.Request) (*http.Response, error) { calls++; return nil, errors.New("sensitive") })}
	const entry = CashierSiteBaseURL + "/cashier/uc?token=fixture"
	for _, v := range []struct{ base, entry, product string }{
		{CashierSiteBaseURL, "https://example.invalid/cashier/uc?token=x", "ALIPAY"},
		{"http://cash.yeepay.com", entry, "ALIPAY"},
		{"https://example.invalid", "https://example.invalid/cashier/uc?token=x", "ALIPAY"},
		{CashierSiteBaseURL, entry + "&token=x", "ALIPAY"},
		{CashierSiteBaseURL, entry, "OTHER"},
		{CashierSiteBaseURL, CashierSiteBaseURL + "/newpc/request/other", "ALIPAY"},
	} {
		if _, err := FetchCashierQRCodeURL(client, v.base, v.entry, v.product); err == nil {
			t.Fatal("invalid input")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := FetchCashierQRCodeURLContext(ctx, client, CashierSiteBaseURL, entry, "ALIPAY"); !errors.Is(err, context.Canceled) || calls != 0 {
		t.Fatal("unexpected network access")
	}
}

func TestCashierProtocolBoundaries(t *testing.T) {
	const good = `{"bizStatus":"success","data":{"qrCodeUrl":"https://qr.alipay.com/pay","payType":"ALIPAY"}}`
	for _, tc := range []struct {
		name, body string
		status     int
		want       error
	}{
		{"ok", good, 200, nil},
		{"duplicate", strings.Replace(good, `"data":`, `"data":null,"DATA":`, 1), 200, paywire.ErrMessage},
		{"too large", good + strings.Repeat(" ", 64<<10), 200, paywire.ErrTooLarge},
		{"mismatch", strings.Replace(good, "ALIPAY", "WECHAT", 1), 200, ErrIdentity},
		{"unsafe scheme", strings.Replace(good, "https:", "file:", 1), 200, paywire.ErrMessage},
		{"foreign qr", strings.Replace(good, "qr.alipay.com", "example.invalid", 1), 200, paywire.ErrMessage},
		{"remote error", `{"bizStatus":"failed","errorcode":"private","errormsg":"private"}`, 200, ErrGateway},
		{"redirect", "private", 302, &HTTPError{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			var h = &http.Client{Transport: yeepayRoundTripFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				if _, ok := r.Context().Deadline(); !ok {
					t.Fatal("missing context deadline")
				}
				if calls == 1 {
					return &http.Response{Request: r, StatusCode: 302, Header: http.Header{"Location": {"/newpc/request/test?x=ignored"}}, Body: http.NoBody}, nil
				}
				if r.URL.Path != cashierQRCodeAPIPath || r.URL.Query().Get("token") != "test" || r.URL.Query().Get("payType") != "ALIPAY" {
					t.Fatal("unexpected token request")
				}
				return &http.Response{Request: r, StatusCode: tc.status, Header: http.Header{"Location": {"https://example.invalid/"}}, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})}
			qr, err := FetchCashierQRCodeURL(h, CashierSiteBaseURL, CashierSiteBaseURL+"/cashier/uc?token=initial", "ALIPAY")
			var httpErr *HTTPError
			if tc.status != 200 {
				if !errors.As(err, &httpErr) || httpErr.StatusCode != tc.status {
					t.Fatal("status lost")
				}
			} else if !errors.Is(err, tc.want) {
				t.Fatal(err)
			}
			if calls != 2 || h.CheckRedirect != nil || err != nil && (qr != "" || strings.Contains(err.Error(), "private")) || err == nil && qr != "https://qr.alipay.com/pay" {
				t.Fatal("unsafe response or HTTP policy mutated")
			}
		})
	}
	const wx = `{"bizStatus":"success","data":{"qrCodeUrl":"weixin://wxpay/bizpayurl?pr=test"}}`
	if qr, err := parseCashierQRCode([]byte(wx), "WECHAT", false); err != nil || qr == "" {
		t.Error(err)
	}
}
