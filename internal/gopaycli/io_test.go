package gopaycli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestInputFilesAndSecretSources(t *testing.T) {
	dir := privateDir(t)
	f := filepath.Join(dir, "secret-file")
	t.Setenv("GOPAY_TEST_SOURCE", " ENV \n")
	if value, err := readKey("", "GOPAY_TEST_SOURCE"); err != nil || value != "ENV" {
		t.Fatal("env source")
	}
	if err := os.WriteFile(f, []byte("0file\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if value, err := readKey(f, "GOPAY_TEST_SOURCE"); err != nil || value != "0file" {
		t.Fatal("file should win")
	}
	for _, path := range []string{"-", dir, filepath.Join(dir, "missing")} {
		if _, err := readKey(path, "GOPAY_TEST_SOURCE"); err == nil || strings.Contains(err.Error(), dir) {
			t.Fatal("invalid file admitted")
		}
	}
	for _, b := range [][]byte{nil, []byte(" \n"), bytes.Repeat([]byte("S"), keyLimit+1)} {
		if err := os.WriteFile(f, b, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := readKey(f, "GOPAY_TEST_SOURCE"); err == nil {
			t.Fatal("invalid secret source fell through")
		}
	}
	if _, err := (runner{}).read("-", 32); err == nil {
		t.Fatal("no stdin")
	}
	if safeLaunchPath(f) || safeLaunchPath("-") || safeLaunchPath(filepath.Join(dir, "missing", "launch.json")) {
		t.Fatal("unsafe launch destination")
	}
	if err := saveLaunch(f, map[string]string{"key": "x"}); err == nil {
		t.Fatal("overwrote existing file")
	}
	if !httpsURL("https://merchant.invalid/") || httpsURL("https://user@other.invalid") || httpsURL("http://merchant.invalid") {
		t.Fatal("URL validation")
	}
}

func TestLivePreflightNeverSendsBeforeConfirmationAndKeyValidation(t *testing.T) {
	a := aggregateArgs()
	t.Setenv("GOPAY_HUIJU_API_KEY", "")
	dir := privateDir(t)
	r := runner{stateDir: dir}
	p := invoke(t, r, a, "", 0)
	live := append(a, "--live", "--confirm", p.Confirmation)
	if res := invoke(t, r, live, "", 2); res.Sent || res.Unknown || res.Outcome != "not_sent" {
		t.Fatal("key failure reported as sent")
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatal("key failure reserved operation")
	}
	t.Setenv("GOPAY_HUIJU_API_KEY", "fixture-secret")
	for _, path := range []string{"relative", filepath.Join(dir, "non-directory")} {
		if filepath.IsAbs(path) {
			if err := os.WriteFile(path, []byte("x"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		if res := invoke(t, runner{stateDir: path}, live, "", 5); res.Sent || res.Outcome != "blocked" {
			t.Fatal("state failure admitted")
		}
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(dir, 0755); err != nil {
			t.Fatal(err)
		}
		invoke(t, r, live, "", 5)
	}
}

func TestTransportRefusesWrongGatewayAndSecondAttempt(t *testing.T) {
	calls := 0
	var r = runner{transport: roundTrip(func(req *http.Request) (*http.Response, error) { calls++; return reply(req, "ok"), nil })}
	var c = call{host: "expected.invalid", command: command{kind: query}, args: map[string]string{"live": "true"}}
	tx := newTransport(r, &c)
	for i, uri := range []string{"http://expected.invalid", "https://other.invalid", "https://user@expected.invalid", "https://expected.invalid", "https://expected.invalid"} {
		req, err := http.NewRequestWithContext(t.Context(), "GET", uri, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := tx.RoundTrip(req)
		if (err == nil) != (i == 3) {
			t.Errorf("unintended dispatch at %d", i)
		}
		if resp != nil {
			_ = resp.Body.Close()
		}
	}
	if calls != 1 {
		t.Error("expected a single request")
	}
}

func TestOutputFailureDoesNotClearReservation(t *testing.T) {
	t.Setenv("GOPAY_HUIJU_API_KEY", "fixture-secret")
	args := aggregateArgs()
	r := runner{stateDir: privateDir(t), out: writerError{}, transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		return nil, errors.New("provider-body")
	})}
	p := invoke(t, r, args, "", 0)
	live := append(args, "--live", "--confirm", p.Confirmation)
	if err := r.run(context.Background(), live); ExitCode(err) != 1 || errors.Is(err, io.ErrClosedPipe) {
		t.Fatal("wrong output failure")
	}
	invoke(t, r, live, "", 5)
}

func TestAmountSyntax(t *testing.T) {
	for _, s := range []string{"0.00", "0.0", "1.000", "1.", "-1", "1e0", "01.00", " 1.00", ".00"} {
		if sameYuan(s, "1.00") || validYuan(s) {
			t.Error("accepted invalid amount", s)
		}
	}
	if !sameYuan("1", "1.00") || !sameYuan("1.1", "1.10") || sameYuan("1", "0") || sameYuan("100", "1.00") {
		t.Error("incorrect decimal equivalence")
	}
}
