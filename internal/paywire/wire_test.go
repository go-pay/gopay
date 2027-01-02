package paywire

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRejectAmbiguousMessages(t *testing.T) {
	for _, s := range []string{`{"amount":1,"amount":2}`, `{"amount":1,"\u0061mount":2}`, `{"a":[{"ID":1,"id":2}]}`, `{"k":1,"K":2}`, `{}` + `{}`, `null`, `[]`, "", string([]byte{0xff}), `{"data":` + strings.Repeat("[", 65) + strings.Repeat("]", 65) + "}"} {
		if Object([]byte(s), Limit) == nil {
			t.Fatal("ambiguous JSON accepted")
		}
	}
	var m map[string]any
	if err := DecodeObject([]byte(`{"x":1.230,"nested":[{},true,null,1]}`), Limit, &m); err != nil || m["x"].(interface{ String() string }).String() != "1.230" {
		t.Fatal("loss of lexical precision")
	}
	if !errors.Is(Object([]byte("{}"), 1), ErrTooLarge) || DecodeObject([]byte("{}"), 2, new(int)) == nil {
		t.Fatal("bad bounds or destination")
	}
	for _, raw := range []string{"x=a&x=b", "x=a&X=b", "x=1&%78=2", "x=%zz", "=a", "x=%FF", ""} {
		if _, err := Form([]byte(raw)); err == nil {
			t.Fatal(raw)
		}
	}
	if v, err := Form([]byte("x=a%2Bb%2520")); err != nil || v.Get("x") != "a+b%20" {
		t.Fatal("form decoded twice")
	}
}
func TestLiteralRoutesAndOrigin(t *testing.T) {
	for _, s := range []string{"", "http://merchant.invalid", "https://a/@#/", "https://a/%2f", "https://user@a", "https://a/../b", "https://a/?q=x", "https://a?", "file:///etc", "https://a//b"} {
		if BaseURL(s) {
			t.Error(s)
		}
	}
	for _, s := range []string{"https://a", "https://a/yop-center", "http://127.0.0.1:65534", "http://[::1]:9090/"} {
		if !BaseURL(s) {
			t.Error(s)
		}
	}
	for _, s := range []string{"/", "//a", "/../v3", "/x?foo", "/v1%2e", "/x#fragment", "/a\\b", "no-slash"} {
		if Path(s) {
			t.Error(s)
		}
	}
	if !Path("/rest/v1.0/pre-pay") {
		t.Error("provider route")
	}
}

func TestTransportPreservesLimitsWithoutRedirect(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			http.Redirect(w, r, "/forwarded", 307)
		case "/size":
			io.WriteString(w, "12345")
		default:
			t.Error("redirect followed")
		}
	}))
	defer s.Close()
	base := s.Client()
	base.Timeout = time.Second
	req, _ := http.NewRequest("GET", s.URL, nil)
	if code, _, _, err := Do(base, req, 8); err != nil || code != 307 || base.CheckRedirect != nil || Client(base).Timeout != time.Second {
		t.Errorf("redirect %d %v", code, err)
	}
	req, _ = http.NewRequest("GET", s.URL+"/size", nil)
	if _, _, _, err := Do(base, req, 4); !errors.Is(err, ErrTooLarge) {
		t.Fatal(err)
	}
	if _, _, data, err := Do(base, req, 5); err != nil || string(data) != "12345" {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, _, err := Do(base, req.WithContext(ctx), 4); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, _, _, err := Do(nil, nil, 4); !errors.Is(err, ErrEndpoint) {
		t.Fatal(err)
	}
	for _, err := range []error{context.Canceled, context.DeadlineExceeded, errors.New("private")} {
		if got := transportError(t.Context(), err); got == nil || strings.Contains(got.Error(), "private") {
			t.Fatal(got)
		}
	}
}

func TestDecodeArray(t *testing.T) {
	var rows []map[string]any
	const data = `[{"amount":1.20},{"amount":"2.00"}]`
	if err := DecodeArray([]byte(data), len(data), &rows); err != nil || len(rows) != 2 || rows[0]["amount"] != json.Number("1.20") || rows[1]["amount"] != "2.00" {
		t.Fatal("lost number or ordering")
	}
	if err := DecodeArray([]byte(data), len(data)-1, &rows); !errors.Is(err, ErrTooLarge) {
		t.Error(err)
	}
	for _, bad := range []string{`[{"x":1,"X":2}]`, `[{"row":{"id":1,"\u0069d":2}}]`, `[]{}`, `"[]"`, `null`, `[1]`, `{}`, ""} {
		if err := DecodeArray([]byte(bad), Limit, &rows); !errors.Is(err, ErrMessage) {
			t.Error("invalid array accepted")
		}
	}
}

func FuzzContainers(f *testing.F) {
	for _, v := range []string{`{"a":1}`, `[]`, `[{"amount":1.20}]`, `{"a":1,"A":2}`, `null`, ""} {
		f.Add([]byte(v))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		var obj map[string]any
		var arr []any
		objectOK := DecodeObject(data, 4096, &obj) == nil
		arrayOK := DecodeArray(data, 4096, &arr) == nil
		if objectOK && arrayOK || (objectOK || arrayOK) && (!json.Valid(data) || len(data) > 4096) {
			t.Fatal("invalid container")
		}
	})
}

func TestClientWithTimeout(t *testing.T) {
	for _, tc := range []struct{ in, limit, want time.Duration }{
		{90, 60, 60}, {10, 60, 10}, {0, 60, 60}, {0, 0, 30}, {90, 61, 30},
	} {
		in := &http.Client{Timeout: tc.in * time.Second}
		c := ClientWithTimeout(in, tc.limit*time.Second)
		if c.Timeout != tc.want*time.Second || c.CheckRedirect(nil, nil) != http.ErrUseLastResponse || in.CheckRedirect != nil || in.Timeout != tc.in*time.Second {
			t.Fatal("changed caller policy or lost timeout limit")
		}
	}
}
