package huiju

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestLegacyCloseConflictingCodes(t *testing.T) {
	for _, tc := range []struct {
		status, code string
		ok           bool
	}{
		{"100", "100", true}, {"100", "101", false}, {"100", "10083003", false}, {"100", "0", false}, {"101", "100", false}, {"100", "", false},
	} {
		c := New("M", "fixture-secret", true)
		c.SetHTTPClient(&http.Client{Transport: queryFixtureTransport(func(r *http.Request) (*http.Response, error) {
			sig := unionFixtureSign("M" + tc.status + tc.code)
			body := `{"r1_MerchantNo":"M","ra_Status":"` + tc.status + `","rb_Code":"` + tc.code + `","hmac":"` + sig + `"}`
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
		})})
		result, err := c.LegacyClose(t.Context(), "O", "WEIXIN_NATIVE", "")
		if (err == nil) != tc.ok || (result != nil) != tc.ok {
			t.Error("wrong signed close response", tc.status, tc.code)
		}
	}
}

func TestLegacyCloseUsesConfiguredSecurity(t *testing.T) {
	merchant, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	platform, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	keys, err := NewAggregateRSA(base64.StdEncoding.EncodeToString(x509.MarshalPKCS1PrivateKey(merchant)), base64.StdEncoding.EncodeToString(x509.MarshalPKCS1PublicKey(&platform.PublicKey)))
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	c, err := NewAggregateClient("M", keys, &http.Client{Transport: queryFixtureTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.String() != "https://www.joinpay.com/trade/closeOrder.action" || r.Method != "POST" || r.ParseForm() != nil || len(r.PostForm) != 5 || r.PostForm.Has("p0_Version") ||
			!RsaVerifyMD5("MORDERWEIXIN_APP2TRX", r.PostForm.Get("hmac"), &merchant.PublicKey) {
			t.Error("unexpected legacy close signature")
		}
		sig, err := RsaSignMD5("M100100OK", platform)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(map[string]string{"r1_MerchantNo": "M", "ra_Status": "100", "rb_Code": "100", "rc_CodeMsg": "OK", "hmac": sig})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(raw))), Request: r}, nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	if r, err := c.LegacyClose(t.Context(), "ORDER", "WEIXIN_APP2", "TRX"); err != nil || r["rb_Code"] != "100" || calls != 1 {
		t.Error("configured aggregate signer unavailable", err)
	}
	for _, product := range []string{"ALIPAY_OTHER", "WEIXIN_UNKNOWN", "UNIONPAY_APP", "WEIXIN_APP3", "WEIXIN_H5_PLUS"} {
		if r, err := c.LegacyClose(t.Context(), "ORDER", product, ""); r != nil || err == nil {
			t.Error("unsupported legacy product", product)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.LegacyClose(ctx, "ORDER", "WEIXIN_APP2", "TRX"); !errors.Is(err, context.Canceled) || calls != 1 {
		t.Error("bad cancellation", err)
	}
}
