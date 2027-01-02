// Package paywire contains the input and HTTP boundaries shared by payment
// protocols. Neither the raw wire bytes nor the URL belong in public errors.
package paywire

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
	"unicode/utf8"
)

const Limit = 1 << 20

var (
	ErrMessage   = errors.New("payment: invalid or ambiguous message")
	ErrEndpoint  = errors.New("payment: invalid gateway address")
	ErrTooLarge  = errors.New("payment: message exceeds size limit")
	ErrTransport = errors.New("payment: request outcome unknown")
)

// Object rejects duplicate keys (including escaped and case-folded aliases),
// trailing values, excessive nesting and invalid UTF-8. It leaves the original
// bytes untouched for protocols signing literal JSON or decimal amounts.
func Object(raw []byte, limit int) error {
	return validateContainer(raw, limit, '{')
}

func validateContainer(raw []byte, limit int, opening byte) error {
	if len(raw) > limit {
		return ErrTooLarge
	}
	if !utf8.Valid(raw) || !json.Valid(raw) || bytes.TrimSpace(raw)[0] != opening {
		return ErrMessage
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if !value(d, 0) {
		return ErrMessage
	}
	return nil
}

func value(d *json.Decoder, depth int) bool {
	if depth >= 64 {
		return false
	}
	token, err := d.Token()
	if err != nil {
		return false
	}
	delim, ok := token.(json.Delim)
	if !ok {
		return true
	}
	var seen map[string]bool
	if delim == '{' {
		seen = make(map[string]bool)
	}
	for d.More() {
		if seen != nil {
			k, err := d.Token()
			name, ok := k.(string)
			if err != nil || !ok {
				return false
			}
			name = strings.ToUpper(strings.ToLower(name))
			if seen[name] {
				return false
			}
			seen[name] = true
		}
		if !value(d, depth+1) {
			return false
		}
	}
	_, err = d.Token()
	return err == nil
}

// DecodeObject preserves the wire representation of JSON numbers.
func DecodeObject(raw []byte, limit int, dst any) error {
	return decodeContainer(raw, limit, '{', dst)
}

// DecodeArray applies the same size, duplicate field, depth and number checks to a JSON array.
// Callers must verify the signed outer message before decoding embedded detail arrays.
func DecodeArray(raw []byte, limit int, dst any) error {
	return decodeContainer(raw, limit, '[', dst)
}

func decodeContainer(raw []byte, limit int, opening byte, dst any) error {
	if err := validateContainer(raw, limit, opening); err != nil {
		return err
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if err := d.Decode(dst); err != nil {
		return ErrMessage
	}
	return nil
}

// Form reads exactly one value per key. Callers pass only the selected
// transport (URL query or POST body), never the merged Request.Form.
func Form(raw []byte) (url.Values, error) {
	if len(raw) > Limit {
		return nil, ErrTooLarge
	}
	v, err := url.ParseQuery(string(raw))
	if err != nil || len(v) == 0 {
		return nil, ErrMessage
	}
	seen := make(map[string]bool, len(v))
	for k, values := range v {
		name := strings.ToLower(k)
		if k == "" || seen[name] || len(values) != 1 || !utf8.ValidString(k) || !utf8.ValidString(values[0]) {
			return nil, ErrMessage
		}
		seen[name] = true
	}
	return v, nil
}

// BaseURL allows HTTPS or an explicit loopback fixture without credentials,
// query strings, escaped paths, traversal or fragments.
func BaseURL(s string) bool {
	u, err := url.Parse(s)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.ContainsAny(s, "#%\\") {
		return false
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && net.ParseIP(u.Hostname()).IsLoopback()) {
		return false
	}
	return u.Path == "" || path.Clean(u.Path) == u.Path || path.Clean(u.Path)+"/" == u.Path
}

// Path restricts provider operations to literal API routes. The authority and
// all query parameters are configured separately.
func Path(s string) bool {
	if len(s) < 2 || len(s) > 512 || s[0] != '/' || path.Clean(s) != s {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("/.-_", r)) {
			return false
		}
	}
	return true
}

// Client copies the caller's policy, retaining its transport/connection pool
// and shorter deadlines. A redirect must never forward a signed instruction.
func Client(in *http.Client) *http.Client {
	return ClientWithTimeout(in, 30*time.Second)
}

// ClientWithTimeout 沿用产品的超时上限和调用方更短的时限。
func ClientWithTimeout(in *http.Client, timeout time.Duration) *http.Client {
	if timeout <= 0 || timeout > time.Minute {
		timeout = 30 * time.Second
	}
	var c http.Client
	if in != nil {
		c = *in
	}
	if c.Timeout <= 0 || c.Timeout > timeout {
		c.Timeout = timeout
	}
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &c
}

// Do sends a single operation. Never include net/url.Error or request data in
// the returned error. Preserve cancellation for callers that use errors.Is.
func Do(client *http.Client, req *http.Request, limit int) (int, http.Header, []byte, error) {
	return DoWithTimeout(client, req, limit, 30*time.Second)
}

// DoWithTimeout 只改变产品的超时上限，沿用单次请求、不跟随重定向和错误脱敏策略。
func DoWithTimeout(client *http.Client, req *http.Request, limit int, timeout time.Duration) (int, http.Header, []byte, error) {
	if req == nil || req.URL == nil || !validTarget(req.URL) || limit < 1 {
		return 0, nil, nil, ErrEndpoint
	}
	if err := req.Context().Err(); err != nil {
		return 0, nil, nil, err
	}
	resp, err := ClientWithTimeout(client, timeout).Do(req)
	if err != nil {
		return 0, nil, nil, transportError(req.Context(), err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return resp.StatusCode, nil, nil, nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, int64(limit)+1))
	if err != nil {
		return 0, nil, nil, transportError(req.Context(), err)
	}
	if len(body) > limit {
		return 0, nil, nil, ErrTooLarge
	}
	return resp.StatusCode, resp.Header, body, nil
}

func validTarget(u *url.URL) bool {
	v := *u
	v.RawQuery = ""
	return BaseURL(v.String())
}

func transportError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return context.DeadlineExceeded
	}
	if errors.Is(err, context.Canceled) {
		return context.Canceled
	}
	return ErrTransport
}
