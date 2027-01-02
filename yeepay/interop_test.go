package yeepay

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/go-pay/gopay"
	"github.com/go-pay/gopay/internal/paywire"
	"github.com/yop-platform/yop-go-sdk/yop/utils"
)

type captureSecurity struct {
	Security
	input SignInput
}

func (s *captureSecurity) SignRequest(ctx context.Context, i SignInput) ([]byte, error) {
	s.input = i
	return []byte("test signature"), nil
}

// Compare against the locked YOP implementation, including the percent cases
// from yop-go-sdk #12 and the ordering of a key that prefixes another key.
func TestYOPCanonicalParameters(t *testing.T) {
	var signer captureSecurity
	c, err := NewClientWithSecurity(Config{AppKey: "app", MerchantNo: "M"}, &signer)
	if err != nil {
		t.Fatal(err)
	}
	var values = url.Values{"a": {"中文%%"}, "a-1": {"a%3D%3D"}, "a.2": {"A + B&x=1"}, "memo": {"#/?~:*"}}
	params := make(map[string]string)
	for k := range values {
		params[k] = values.Get(k)
	}
	const want = "a-1=a%253D%253D&a.2=A%20%2B%20B%26x%3D1&a=%E4%B8%AD%E6%96%87%25%25&memo=%23%2F%3F~%3A%2A"
	if utils.GetCanonicalQueryString(values) != want {
		t.Fatal("YOP reference format changed")
	}
	for _, method := range []string{"GET", "POST"} {
		req, err := c.BuildRequest(t.Context(), method, "/rest/v1.0/test", params)
		if err != nil {
			t.Fatal(err)
		}
		var wire string
		if method == "GET" {
			if signer.input.Query != want {
				t.Fatal("canonical query does not match YOP")
			}
			reference, err := url.ParseQuery(utils.EncodeParameters(values, false))
			if err != nil || req.URL.RawQuery != reference.Encode() {
				t.Fatal("GET percent encoding mismatch")
			}
		} else {
			if signer.input.Query != "" {
				t.Fatal("POST put parameters in query")
			}
			wire = want
			if err := req.ParseForm(); err != nil {
				t.Fatal(err)
			}
			for k := range values {
				if req.PostForm.Get(k) != url.QueryEscape(params[k]) {
					t.Fatal("POST percent encoding mismatch")
				}
			}
		}
		hash := sha256.Sum256([]byte(wire))
		if signer.input.ContentSHA256 != hex.EncodeToString(hash[:]) {
			t.Fatal("canonical payload mismatch")
		}
	}
	for _, params := range []map[string]string{{"orderId": "a", "ORDERID": "b"}, {"a": "\xff"}, {"parentMerchantNo": "other"}} {
		signer.input = SignInput{}
		if req, err := c.BuildRequest(t.Context(), "GET", "/read", params); err == nil || req != nil || signer.input.AppKey != "" {
			t.Fatal("invalid params signed")
		}
	}
}

type trackedBody struct {
	io.Reader
	closed bool
}

func (b *trackedBody) Close() error { b.closed = true; return nil }

func TestYOPResponseClosesOnAllOutcomes(t *testing.T) {
	merchant, platform := testKeys(t)
	for _, tc := range []struct {
		name   string
		status int
		raw    string
		want   error
	}{
		{"valid", 200, `{"result":{"code":"00000"}}`, nil},
		{"malformed", 200, `{"result":false}`, paywire.ErrMessage},
		{"oversize", 200, strings.Repeat("x", paywire.Limit+1), paywire.ErrTooLarge},
		{"failure", 502, "sensitive", &HTTPError{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := signedYOPFixture(t, merchant, platform, tc.raw)
			original := c.httpClient.Transport
			var body trackedBody
			c.SetHttpClient(&http.Client{Transport: yeepayRoundTripFunc(func(r *http.Request) (*http.Response, error) {
				res, err := original.RoundTrip(r)
				if err != nil {
					return nil, err
				}
				body.Reader = res.Body
				res.Body = &body
				res.StatusCode = tc.status
				return res, nil
			})})
			_, err := c.GetQueryContext(t.Context(), "/example", nil)
			if !body.closed {
				t.Fatal("unclosed response")
			}
			var httpErr *HTTPError
			if tc.status != 200 {
				if !errors.As(err, &httpErr) || httpErr.StatusCode != tc.status {
					t.Fatal("unclassified error")
				}
			} else if !errors.Is(err, tc.want) {
				t.Fatal(err)
			}
		})
	}
}

func TestYOPInvalidPrivateKeyReturnsError(t *testing.T) {
	if s, err := NewRSA("QUJDRA==", ""); s != nil || !errors.Is(err, ErrConfig) {
		t.Fatal("invalid PKCS key")
	}
	if _, err := NewClientWithSecurity(Config{MerchantNo: "M", AppKey: "a"}, nil); !errors.Is(err, ErrConfig) {
		t.Fatal(err)
	}
	m, p := testKeys(t)
	c := signedYOPFixture(t, m, p, `{"result":{}}`)
	if _, err := c.VerifyResponse(t.Context(), http.Header{"X-Yop-Sign": {"a", "a"}}, []byte("{}")); !errors.Is(err, gopay.VerifySignatureErr) {
		t.Fatal("duplicate signature accepted")
	}
}
