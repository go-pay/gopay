package gopaycli

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
)

func privateDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	return dir
}

func gatewayKeys(t *testing.T, provider string) (*rsa.PrivateKey, *rsa.PrivateKey) {
	t.Helper()
	merchant, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	platform, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	priv, err := x509.MarshalPKCS8PrivateKey(merchant)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := x509.MarshalPKIXPublicKey(&platform.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOPAY_"+provider+"_MERCHANT_PRIVATE_KEY", base64.StdEncoding.EncodeToString(priv))
	t.Setenv("GOPAY_"+provider+"_PLATFORM_PUBLIC_KEY", base64.StdEncoding.EncodeToString(pub))
	return merchant, platform
}

func sign256(t *testing.T, key *rsa.PrivateKey, data string, enc *base64.Encoding) string {
	t.Helper()
	sum := sha256.Sum256([]byte(data))
	b, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	return enc.EncodeToString(b)
}

func reply(r *http.Request, body string) *http.Response {
	return &http.Response{Request: r, StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// 在命令入口下替换 RoundTripper。参数解析、客户端、签验、报文编码都运行实际代码。
func online(t *testing.T, args []string, input string, handler func(*http.Request) *http.Response, exit int) result {
	t.Helper()
	calls := 0
	r := runner{stateDir: privateDir(t), transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		calls++
		if calls > 1 {
			t.Fatal("unexpected retry")
		}
		if _, ok := req.Context().Deadline(); !ok {
			t.Error("request without deadline")
		}
		return handler(req), nil
	})}
	p := invoke(t, r, args, input, 0)
	live := append(slices.Clone(args), "--live")
	if p.Confirmation != "" {
		live = append(live, "--confirm", p.Confirmation)
	}
	res := invoke(t, r, live, input, exit)
	if calls != 1 || !res.Live || !res.Sent || res.Mode != "live" || res.Confirmation != "" {
		t.Fatal("expected exactly one live dispatch")
	}
	return res
}

func TestNetworkBoundaries(t *testing.T) {
	t.Setenv("GOPAY_HUIJU_API_KEY", "fixture-secret")
	for _, code := range []int{302, 307, 502, 200} {
		res := online(t, aggregateArgs(), "", func(r *http.Request) *http.Response {
			res := reply(r, "provider-body")
			res.StatusCode = code
			res.Header.Set("Location", "https://private-url.invalid/")
			return res
		}, 4)
		if !res.Unknown || res.Accepted {
			t.Error("unverified response reported as decisive")
		}
	}
}

func TestRunnerRejectsCancelledOrIncompleteInvocation(t *testing.T) {
	var out bytes.Buffer
	if Run(nil, nil, nil, &out) == nil || Run(t.Context(), nil, nil, nil) == nil {
		t.Fatal("nil input")
	}
	if ExitCode(io.ErrClosedPipe) != 1 {
		t.Fatal("IO exit")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := Run(ctx, aggregateArgs(), nil, &out); ExitCode(err) != 2 {
		t.Error("cancelled invocation")
	}
	if err := Run(t.Context(), []string{"version"}, nil, writerError{}); ExitCode(err) != 1 {
		t.Error("writer failure lost")
	}
}

type writerError struct{}

func (writerError) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }
