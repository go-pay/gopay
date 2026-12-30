package yeepay

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/go-pay/gopay"
	"github.com/go-pay/gopay/internal/paywire"
	"github.com/yop-platform/yop-go-sdk/yop/request"
	"github.com/yop-platform/yop-go-sdk/yop/utils"
)

func TestJSONSigningAndWireContent(t *testing.T) {
	m, p := testKeys(t)
	const route = "/rest/v1.0/fixture"
	const raw = `{ "requestNo":"R","merchantNo":"M", "amount":1.20,"nested":{"remark":"中 + %&= \u0026"} }`
	const result = `{"requestNo":"R","merchantNo":"M","orderAmount":1.20}`
	ref := request.YopRequest{HttpMethod: "POST", Content: raw}
	if utils.UsePayloadForQueryParameters(ref) {
		t.Fatal("YOP reference treats JSON as a form")
	}
	c := signedYOPFixture(t, m, p, `{"result":`+result+"}")
	b := []byte(raw)
	req, err := c.BuildJSONRequest(t.Context(), route, b)
	if err != nil {
		t.Fatal(err)
	}
	b[0] = 'x'
	data, err := io.ReadAll(req.Body)
	req.Body.Close()
	if err != nil || string(data) != raw || req.URL.RawQuery != "" || req.Method != "POST" || req.Header.Get("Content-Type") != "application/json" || req.ContentLength != int64(len(raw)) {
		t.Fatal("JSON changed or leaked into URL")
	}
	sum := sha256.Sum256([]byte(ref.Content))
	digest := hex.EncodeToString(sum[:])
	auth := strings.Split(req.Header.Get("Authorization"), "/")
	if req.Header.Get("x-yop-content-sha256") != digest || len(auth) != 6 ||
		auth[4] != "x-yop-appkey;x-yop-content-sha256;x-yop-request-id" || !strings.HasSuffix(auth[5], "$SHA256") {
		t.Fatal("wrong JSON auth headers")
	}
	original := "yop-auth-v3/app_demo/" + auth[2] + "/1800\nPOST\n" + route + "\n\nx-yop-appkey:app_demo\nx-yop-content-sha256:" + digest + "\nx-yop-request-id:" + req.Header.Get("X-Yop-Request-Id")
	signed, err := base64.RawURLEncoding.DecodeString(strings.TrimSuffix(auth[5], "$SHA256"))
	source := sha256.Sum256([]byte(original))
	if err != nil || rsa.VerifyPKCS1v15(&m.PublicKey, crypto.SHA256, source[:], signed) != nil {
		t.Fatal("merchant signature does not cover original JSON")
	}
	got, err := c.PostJSONContext(t.Context(), route, []byte(raw))
	if err != nil || string(got) != result {
		t.Fatal("unexpected signed result", err)
	}
	if got, err = c.PostJSONContext(t.Context(), route, []byte(`{"requestNo":"OTHER"}`)); got != nil || !errors.Is(err, ErrIdentity) {
		t.Fatal("wrong request number accepted")
	}
}

func TestJSONRejectedBeforeSigning(t *testing.T) {
	service := &offlineService{}
	c, err := NewClientWithSecurity(Config{AppKey: "a", MerchantNo: "m", ParentMerchantNo: "p"}, service)
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{"", "null", "{}", "[]", `{"merchantNo":null}`, `{"requestNo":123}`, `{"MerchantNo":"m"}`,
		`{"merchantNo":"M"}`, `{"parentMerchantNo":"other"}`, `{"parentMerchantNo":""}`,
		`{"m":{"a":1,"A":2}}`, `{"a":1,"a":2}`, `{"a":1}{}`, strings.Repeat("x", paywire.Limit+1)} {
		if req, err := c.BuildJSONRequest(t.Context(), "/post", []byte(raw)); err == nil || req != nil {
			t.Fatal("ambiguous input signed")
		}
	}
	good := []byte(`{"merchantNo":"m","parentMerchantNo":"p"}`)
	if req, err := c.BuildJSONRequest(nil, "/post", good); req != nil || !errors.Is(err, ErrConfig) {
		t.Fatal("missing context")
	}
	if req, err := c.BuildJSONRequest(t.Context(), "/bad?x=y", good); req != nil || !errors.Is(err, paywire.ErrEndpoint) {
		t.Fatal("invalid endpoint")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if req, err := c.BuildJSONRequest(ctx, "/post", good); req != nil || !errors.Is(err, context.Canceled) || service.called != 0 {
		t.Fatal("request reached signer")
	}
	if b, err := c.PostJSONContext(t.Context(), "/post", good); b != nil || !errors.Is(err, gopay.SignatureErr) || service.called != 1 || strings.Contains(err.Error(), "unprintable") {
		t.Fatal("key service error exposed")
	}
}
