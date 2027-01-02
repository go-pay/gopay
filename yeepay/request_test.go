package yeepay

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/go-pay/gopay"
	"github.com/go-pay/gopay/internal/paywire"
	"github.com/yop-platform/yop-go-sdk/yop/utils"
)

// This reconstructs the wire independently of SignInput.Canonical. It checks
// the commercial SDK's form encoding and the documented canonical encoding.
func TestBuildRequestMatchesOfficialYOPEncoding(t *testing.T) {
	m, p := testKeys(t)
	c := signedYOPFixture(t, m, p, "{}")
	params := map[string]string{"orderId": "O", "memo": "支付 +&%/?", "empty": "", "merchantNo": "M"}
	canonical := utils.GetCanonicalQueryString(map[string][]string{"merchantNo": {"M"}, "orderId": {"O"}, "memo": {"支付 +&%/?"}})
	if canonical != "memo=%E6%94%AF%E4%BB%98%20%2B%26%25%2F%3F&merchantNo=M&orderId=O" {
		t.Fatal("unexpected reference protocol")
	}
	for _, method := range []string{"GET", "POST"} {
		req, err := c.BuildRequest(t.Context(), method, "/rest/v1.0/test", params)
		if err != nil {
			t.Fatal(err)
		}
		if err := req.ParseForm(); err != nil {
			t.Fatal(err)
		}
		query, body := canonical, ""
		expected := utils.Normalize(params["memo"])
		if method == "POST" {
			query, body = "", canonical
			expected = url.QueryEscape(params["memo"])
		}
		if req.Form.Get("memo") != expected || req.Form.Has("empty") || len(req.Form) != 3 {
			t.Fatal("wire values mismatch")
		}
		h := sha256.Sum256([]byte(body))
		content := hex.EncodeToString(h[:])
		id := req.Header.Get("x-yop-request-id")
		if len(id) != 36 || req.Header.Get("x-yop-appkey") != "app_demo" || req.Header.Get("x-yop-content-sha256") != content {
			t.Fatal("headers mismatch")
		}
		parts := strings.Split(req.Header.Get("Authorization"), "/")
		if len(parts) != 6 || parts[0] != "YOP-RSA2048-SHA256 yop-auth-v3" || parts[1] != "app_demo" || parts[3] != "1800" || parts[4] != "x-yop-appkey;x-yop-content-sha256;x-yop-request-id" || !strings.HasSuffix(parts[5], "$SHA256") {
			t.Fatal("unexpected auth header")
		}
		if _, err := time.Parse(time.RFC3339, parts[2]); err != nil {
			t.Fatal(err)
		}
		src := "yop-auth-v3/app_demo/" + parts[2] + "/1800\n" + method + "\n/rest/v1.0/test\n" + query + "\nx-yop-appkey:app_demo\nx-yop-content-sha256:" + content + "\nx-yop-request-id:" + id
		signed, err := base64.RawURLEncoding.DecodeString(strings.TrimSuffix(parts[5], "$SHA256"))
		digest := sha256.Sum256([]byte(src))
		if err != nil || rsa.VerifyPKCS1v15(&m.PublicKey, crypto.SHA256, digest[:], signed) != nil {
			t.Fatal("request not verifiable by merchant public key")
		}
	}
	if len(params) != 4 {
		t.Fatal("mutated caller input")
	}
}

type offlineService struct {
	Security
	called int
}

func (s *offlineService) SignRequest(ctx context.Context, i SignInput) ([]byte, error) {
	s.called++
	if i.AppKey != "a" || i.MerchantNo != "m" {
		return nil, ErrIdentity
	}
	return nil, errors.New("unprintable key service detail")
}

func TestSecurityAndHTTPFailures(t *testing.T) {
	service := &offlineService{}
	for _, cfg := range []Config{{}, {AppKey: "a", MerchantNo: "m", ServerRoot: "http://test.invalid"}, {AppKey: "a/b", MerchantNo: "m"}} {
		if _, err := NewClientWithSecurity(cfg, service); err == nil {
			t.Fatal("invalid config")
		}
	}
	if _, err := NewRSA("malformed", ""); err == nil {
		t.Fatal("invalid key")
	}
	c, err := NewClientWithSecurity(Config{AppKey: "a", MerchantNo: "m"}, service)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.GetQuery("/query", map[string]string{"merchantNo": "other"}); err == nil || service.called != 0 {
		t.Fatal("wrong merchant signed")
	}
	if _, err := c.GetQuery("//example.invalid", nil); err == nil || service.called != 0 {
		t.Fatal("invalid path signed")
	}
	if _, err := c.PostForm("/test", nil); !errors.Is(err, gopay.SignatureErr) || service.called != 1 || strings.Contains(err.Error(), "unprintable") {
		t.Fatal("unexpected signing failure")
	}
	m, p := testKeys(t)
	if _, err := NewRSA(base64.StdEncoding.EncodeToString(x509.MarshalPKCS1PrivateKey(m)), "bad"); err == nil {
		t.Fatal("bad public key")
	}
	c = signedYOPFixture(t, m, p, "{}")
	for _, status := range []int{200, 307, 502} {
		calls := 0
		c.SetHttpClient(&http.Client{Transport: yeepayRoundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls++
			return &http.Response{StatusCode: status, Header: http.Header{"Location": {"https://elsewhere.invalid"}}, Body: io.NopCloser(strings.NewReader(strings.Repeat("x", (1<<20)+1))), Request: r}, nil
		})})
		data, err := c.QueryOrderVerified("O")
		if err == nil || data != nil || calls != 1 {
			t.Fatal("unsafe transport result")
		}
		if status != 200 {
			var e *HTTPError
			if !errors.As(err, &e) || e.StatusCode != status {
				t.Fatal(err)
			}
		}
	}
}

func TestYOPRequestEndpointBoundary(t *testing.T) {
	signer := &offlineService{}
	c, err := NewClientWithSecurity(Config{AppKey: "a", MerchantNo: "m"}, signer)
	if err != nil {
		t.Fatal(err)
	}
	for _, route := range []string{"//other.invalid/path", "/a/../b", "/path?key=value", "/path#fragment", "/bad%2Fpath"} {
		if r, err := c.BuildRequest(t.Context(), "GET", route, nil); r != nil || !errors.Is(err, paywire.ErrEndpoint) {
			t.Fatal("invalid form route", err)
		}
		if r, err := c.BuildJSONRequest(t.Context(), route, []byte(`{"merchantNo":"m"}`)); r != nil || !errors.Is(err, paywire.ErrEndpoint) {
			t.Fatal("invalid JSON route", err)
		}
	}
	if signer.called != 0 {
		t.Fatal("signed a rejected endpoint")
	}
}
