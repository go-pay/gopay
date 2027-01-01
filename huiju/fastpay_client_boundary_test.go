package huiju

import (
	"context"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/go-pay/gopay"
	"github.com/go-pay/gopay/internal/paywire"
)

type cancelFastpaySigner struct {
	FastpaySecurity
	cancel context.CancelFunc
	fail   bool
}

func (s cancelFastpaySigner) SealFastpay(ctx context.Context, method, version string, biz map[string]any, private map[string]string) (map[string]string, error) {
	p, err := s.FastpaySecurity.SealFastpay(ctx, method, version, biz, private)
	s.cancel()
	if s.fail {
		return nil, io.ErrClosedPipe
	}
	return p, err
}
func (s cancelFastpaySigner) VerifyFastpay(context.Context, map[string]string) error {
	s.cancel()
	if s.fail {
		return io.ErrClosedPipe
	}
	return nil
}

func TestFastpayClientInputAndCancellation(t *testing.T) {
	f := newFixtureGateway(t)
	ctx := t.Context()
	p := base64.StdEncoding.EncodeToString(x509.MarshalPKCS1PrivateKey(f.m))
	pub := base64.StdEncoding.EncodeToString(x509.MarshalPKCS1PublicKey(&f.p.PublicKey))
	if _, err := NewFastpayClient(" M", p, pub, ""); err == nil {
		t.Error("accepted ambiguous merchant")
	}
	if _, err := NewFastpayRSA("M", "bad", pub, "2"); err == nil {
		t.Error("bad merchant key")
	}
	if _, err := NewFastpayClient("M", p, "bad", ""); err == nil {
		t.Error("bad platform key")
	}
	if _, err := NewFastpayRSA("M", p, pub, "bad"); err == nil {
		t.Error("bad sign type")
	}
	if _, err := NewFastpayWithSecurity("M", "2", "", nil, nil); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	var nilClient *FastpayClient
	if nilClient.WithContext(ctx) != nil {
		t.Error("nil client acquired context")
	}
	if _, err := nilClient.verified(ctx, nil); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	if _, err := nilClient.buildSignedParams("", "", nil, ""); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	if _, err := nilClient.DoRequestContext(ctx, "/query", "query", "1.0", nil, ""); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	c, err := NewFastpayClient("M", p, pub, "")
	if err != nil || c.httpClient.CheckRedirect(nil, nil) != http.ErrUseLastResponse {
		t.Fatal("redirect policy", err)
	}
	if _, err := c.buildSignedParams("query", "1.0", map[string]any{"x": func() {}}, ""); err == nil {
		t.Error("unsupported payload accepted")
	}
	if _, err := c.buildRequestBody("query", "1.0", nil, "bad"); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	c.entropy = iotest.ErrReader(io.ErrUnexpectedEOF)
	if _, err := c.buildSignedParams("query", "1.0", nil, ""); !errors.Is(err, gopay.SignatureErr) {
		t.Error(err)
	}
	if _, err := (localSecurity{c}).SealFastpay(ctx, "fixture", "1.0", map[string]any{}, map[string]string{"field": "x"}); !errors.Is(err, gopay.SignatureErr) {
		t.Error(err)
	}
	if _, err := (localSecurity{c}).SealBatchRemit(ctx, batchFixture()); !errors.Is(err, gopay.SignatureErr) {
		t.Error(err)
	}
	c.entropy = nil
	broken := *c
	broken.signType = "3"
	broken.priv = nil
	if _, err := broken.buildSignedParams("query", "1.0", nil, ""); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	broken = *c
	broken.platformPub = nil
	if broken.verifyMessage("text", "signature") {
		t.Error("missing platform key")
	}
	if _, err := broken.buildSignedParams("query", "1.0", nil, rand.Text()[:16]); err == nil {
		t.Error("missing key accepted")
	}
	if _, err := c.sendSigned(ctx, "/query\n", "query", nil, nil); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	for _, fail := range []bool{true, false} {
		canceled, cancel := context.WithCancel(ctx)
		local := *f.client
		local.security = cancelFastpaySigner{f.client.security, cancel, fail}
		if _, err := local.seal(canceled, MethodFaceQuery, "1.0", map[string]any{"mch_order_no": "O"}, nil); !errors.Is(err, context.Canceled) {
			t.Error("seal ignored cancellation", err)
		}
		cancel()
	}
	for _, fail := range []bool{true, false} {
		canceled, cancel := context.WithCancel(ctx)
		local := *f.client
		local.security = cancelFastpaySigner{f.client.security, cancel, fail}
		if _, err := local.verified(canceled, f.sign(t, `{"mch_order_no":"O"}`, nil)); !errors.Is(err, context.Canceled) {
			t.Error("verify ignored cancellation", err)
		}
		cancel()
	}
}

func TestFastpayEnvelopeLimits(t *testing.T) {
	f := newFixtureGateway(t)
	src := f.client.security.(localSecurity).client
	c, err := src.WithTransport(queryFixtureTransport(func(*http.Request) (*http.Response, error) { t.Fatal("oversize request sent"); return nil, nil }))
	if err != nil {
		t.Fatal(err)
	}
	// The business JSON fits but quoting it again inside the signed envelope exceeds 1 MiB.
	data := map[string]any{"mch_order_no": "O", "memo": strings.Repeat("\\", maxGatewayBody/3)}
	if _, err = c.buildRequestBody(MethodFaceQuery, "1.0", data, ""); !errors.Is(err, paywire.ErrTooLarge) {
		t.Error("oversize envelope", err)
	}
	if _, err = c.DoRequestContext(t.Context(), "/query", MethodFaceQuery, "1.0", data, ""); !errors.Is(err, ErrInput) {
		t.Error("oversize protected request", err)
	}
	for _, raw := range []string{`{"not a key":"x"}`, `{"mch_no":42}`, `{"resp_code":""}`, `{}`} {
		if n, err := f.client.VerifyNotify([]byte(raw)); err == nil || n != nil {
			t.Error("invalid notice")
		}
	}
	if v := rawJSONToString(json.RawMessage(" 2 ")); v != "2" {
		t.Error("numeric sign type lost")
	}
	if n, err := f.client.VerifyNotify(f.sign(t, "{}", map[string]string{"resp_code": "SUCCESS"})); err == nil || n != nil {
		t.Error("sync response in notice")
	}
	if n, err := f.client.VerifyNotify(f.sign(t, `{"mch_order_no":"O"}`, nil)); err != nil || n.Data["mch_order_no"] != "O" {
		t.Error(err)
	}
}

func TestFastpaySyncRejectsUnexpectedFields(t *testing.T) {
	f := newFixtureGateway(t)
	for _, tc := range []struct {
		method, code, data string
		invalid            bool
	}{
		{MethodFastpayQuery, "SUCCESS", `{"mch_order_no":"O"}`, false},
		{MethodFastpayQuery, "SUCCESS", `{"mch_order_no":1}`, false},
		{MethodFastpayQuery, "SUCCESS", `{"mch_order_no":"O","mch_no_trade":"unknown"}`, false},
		{MethodFastpayQuery, "OTHER", `{}`, false},
		{MethodFastpayRefundQuery, "SUCCESS", `{}`, false},
		{MethodFastpayQuery, "SUCCESS", `{}`, true},
	} {
		raw := f.sign(t, tc.data, map[string]string{"resp_code": tc.code})
		if tc.invalid {
			raw = []byte("{}")
		}
		c, err := f.client.WithTransport(queryFixtureTransport(func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Request: r, Body: io.NopCloser(strings.NewReader(string(raw)))}, nil
		}))
		if err != nil {
			t.Fatal(err)
		}
		r, err := c.sendSigned(t.Context(), "/query", tc.method, map[string]any{"mch_order_no": "O"}, nil)
		want := tc.code == "SUCCESS" && tc.data == `{"mch_order_no":"O"}`
		if (err == nil) != want || (r != nil) != want {
			t.Error("unexpected inquiry outcome", err)
		}
	}
}

func TestFastpayPresealedFields(t *testing.T) {
	f := newFixtureGateway(t)
	key := rand.Text()[:16]
	data := map[string]any{"mch_order_no": "O"}
	if _, err := f.client.DoRequestContext(t.Context(), "/query", MethodFastpayQuery, "1.1", data, key); !errors.Is(err, ErrInput) {
		t.Error("external signer received key material", err)
	}
	base := f.client.security.(localSecurity).client
	c, err := base.WithTransport(queryFixtureTransport(func(r *http.Request) (*http.Response, error) {
		var wire map[string]string
		if json.NewDecoder(r.Body).Decode(&wire) != nil || wire["sec_key"] == "" || wire["sec_key"] == key || strings.Contains(wire["data"], key) {
			t.Fatal("request key leaked")
		}
		raw := f.sign(t, `{"mch_order_no":"O"}`, map[string]string{"resp_code": "SUCCESS"})
		return &http.Response{StatusCode: 200, Request: r, Body: io.NopCloser(strings.NewReader(string(raw)))}, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.DoRequestContext(t.Context(), "/query", MethodFastpayQuery, "1.1", data, "bad"); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	if v, err := c.DoRequestContext(t.Context(), "/query", MethodFastpayQuery, "1.1", data, key); err != nil || !v.AcceptOK() {
		t.Error(err)
	}
}
