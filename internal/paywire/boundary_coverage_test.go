package paywire

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type paywireRoundTripFunc func(*http.Request) (*http.Response, error)

func (f paywireRoundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

type paywireErrorReader struct{}

func (paywireErrorReader) Read([]byte) (int, error) { return 0, errors.New("body read failed") }
func (paywireErrorReader) Close() error             { return nil }

func TestPaywireBoundaryErrors(t *testing.T) {
	headerPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Headers: map[string]string{"Proc-Type": "4,ENCRYPTED"}, Bytes: []byte("synthetic")})
	if _, err := keyDER(headerPEM); !errors.Is(err, ErrKey) {
		t.Fatalf("PEM headers accepted: %v", err)
	}
	if _, err := RSACertificate(make([]byte, 64<<10+1)); !errors.Is(err, ErrKey) {
		t.Fatalf("oversized certificate accepted: %v", err)
	}
	if _, err := RSACertificate([]byte("bad certificate material")); !errors.Is(err, ErrKey) {
		t.Fatalf("invalid certificate accepted: %v", err)
	}
	if value(json.NewDecoder(strings.NewReader("")), 0) {
		t.Fatal("empty decoder accepted")
	}
	if value(json.NewDecoder(strings.NewReader("{1:2}")), 0) {
		t.Fatal("non-string object key accepted")
	}
	if _, err := Form(make([]byte, Limit+1)); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("large form error=%v", err)
	}
	if _, err := Form([]byte("x=%zz")); !errors.Is(err, ErrMessage) {
		t.Fatalf("malformed form error=%v", err)
	}
	if err := Object([]byte("[]"), Limit); !errors.Is(err, ErrMessage) {
		t.Fatalf("array accepted as object: %v", err)
	}
	if err := Object([]byte(" {\"a\":1} "), Limit); err != nil {
		t.Fatalf("trimmed object rejected: %v", err)
	}

	badURL, _ := http.NewRequest(http.MethodGet, "file:///private", nil)
	if _, _, _, err := DoWithTimeout(nil, badURL, Limit, time.Second); !errors.Is(err, ErrEndpoint) {
		t.Fatalf("bad URL error=%v", err)
	}
	goodURL, _ := http.NewRequest(http.MethodGet, "https://gateway.invalid/query", nil)
	if _, _, _, err := DoWithTimeout(nil, goodURL, 0, time.Second); !errors.Is(err, ErrEndpoint) {
		t.Fatalf("zero limit error=%v", err)
	}

	client := &http.Client{Transport: paywireRoundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("private transport detail")
	})}
	if _, _, _, err := DoWithTimeout(client, goodURL, Limit, time.Second); !errors.Is(err, ErrTransport) || strings.Contains(err.Error(), "private") {
		t.Fatalf("transport error=%v", err)
	}
	readErrorClient := &http.Client{Transport: paywireRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: paywireErrorReader{}, Request: req}, nil
	})}
	if _, _, _, err := DoWithTimeout(readErrorClient, goodURL, Limit, time.Second); !errors.Is(err, ErrTransport) {
		t.Fatalf("read error=%v", err)
	}
	statusClient := &http.Client{Transport: paywireRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusBadGateway, Header: http.Header{"X-Leak": []string{"hidden"}}, Body: io.NopCloser(strings.NewReader("body")), Request: req}, nil
	})}
	status, header, body, err := DoWithTimeout(statusClient, goodURL, Limit, time.Second)
	if err != nil || status != http.StatusBadGateway || header != nil || body != nil {
		t.Fatalf("non-OK response: status=%d header=%v body=%q err=%v", status, header, body, err)
	}

	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	if _, _, _, err := DoWithTimeout(statusClient, goodURL.WithContext(ctx), Limit, time.Second); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("deadline error=%v", err)
	}
	if got := transportError(ctx, errors.New("private detail")); !errors.Is(got, context.DeadlineExceeded) {
		t.Fatalf("deadline classification=%v", got)
	}
	canceled, stop := context.WithCancel(context.Background())
	stop()
	if got := transportError(canceled, errors.New("private detail")); !errors.Is(got, context.Canceled) {
		t.Fatalf("cancel classification=%v", got)
	}

}
