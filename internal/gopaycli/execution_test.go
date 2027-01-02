package gopaycli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-pay/gopay/huifu"
)

func TestCommandInputFailuresBeforeDispatch(t *testing.T) {
	missing := filepath.Join(privateDir(t), "missing")
	for _, tc := range []struct {
		args         []string
		body, reason string
	}{
		{[]string{"huifu", "dm-amount-query", "--account-file", missing}, "", "cannot read original receipt file"},
		{[]string{"huiju", "remit-notify", "--notify-file", missing}, "", "cannot read notification input"},
		{[]string{"huifu", "request", "--sys-id", "M", "--product-id", "PROD", "--path", huifu.ScanpayQueryPath, "--request-file", "-", "--amount", "1.00", "--live", "--confirm", "digest"}, hfQueryBody, "unexpected submission flags"},
	} {
		res := invoke(t, runner{}, tc.args, tc.body, 2)
		if res.Error != tc.reason || res.Sent || res.Valid || strings.Contains(res.Error, missing) {
			t.Error("wrong preflight outcome", res.Error)
		}
	}
	c := call{command: command{kind: query, name: "query"}}
	for _, d := range []time.Duration{time.Second, 5 * time.Minute} {
		if err := c.parse([]string{"--timeout", d.String()}); err != nil || c.timeout != d {
			t.Error("valid timeout rejected", err)
		}
	}
	if exampleBody("unknown") != nil {
		t.Fatal("invented command body")
	}
}

func TestExecutionFailureEvidence(t *testing.T) {
	for _, tc := range []struct {
		mode string
		code int
	}{
		{"missing identity", 2}, {"missing executor", 2}, {"missing signer", 2},
		{"incomplete", 4}, {"challenge", 5}, {"receipt", 1}, {"launch", 1}, {"issue write", 1},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			var stdout bytes.Buffer
			calls := 0
			dir := privateDir(t)
			dest := filepath.Join(dir, "already-exists")
			if err := os.WriteFile(dest, []byte("original"), 0600); err != nil {
				t.Fatal(err)
			}
			r := runner{out: &stdout, stateDir: dir, transport: roundTrip(func(req *http.Request) (*http.Response, error) { calls++; return reply(req, "fixture"), nil })}
			c := reservationCall(0)
			c.timeout = 5 * time.Second
			switch tc.mode {
			case "missing identity":
				c.scope = ""
			case "missing executor":
				c.kind = query
			case "missing signer":
				c.kind = issue
			case "issue write":
				c.kind = issue
				c.args = map[string]string{"issue": "true", "launch-file": dest}
				c.issueFile = func(context.Context, *http.Client) (any, error) { return map[string]string{"form": "private-url"}, nil }
			case "receipt":
				c.args["receipt-file"] = dest
			case "launch":
				c.args["launch-file"] = dest
			}
			c.args["confirm"] = c.digest()
			if tc.mode != "missing executor" {
				c.execute = func(ctx context.Context, h *http.Client) (evidence, error) {
					req, err := http.NewRequestWithContext(ctx, "POST", "https://fixture.invalid/", nil)
					if err != nil {
						t.Fatal(err)
					}
					response, err := h.Do(req)
					if err != nil {
						t.Fatal(err)
					}
					_ = response.Body.Close()
					switch tc.mode {
					case "incomplete":
						return evidence{Outcome: "succeeded", Transaction: "not a valid ID"}, nil
					case "challenge":
						return evidence{Outcome: "verification_required", FaceContinuation: true}, nil
					case "receipt":
						return evidence{Outcome: "accepted", receipt: map[string]string{"key": "private-token"}}, nil
					case "launch":
						return evidence{Outcome: "accepted", launch: map[string]string{"url": "private-url"}}, nil
					default:
						t.Fatal("unexpected dispatch")
						return evidence{}, io.EOF
					}
				}
			}
			err := r.perform(t.Context(), c)
			var result result
			if ExitCode(err) != tc.code || json.Unmarshal(stdout.Bytes(), &result) != nil || result.Error == "" || result.FaceContinuation ||
				strings.Contains(stdout.String(), "private-") || strings.Contains(stdout.String(), dest) {
				t.Fatal("unsafe failure", tc.mode, err)
			}
			if b, err := os.ReadFile(dest); err != nil || string(b) != "original" {
				t.Fatal("output overwritten")
			}
			sent := tc.mode == "incomplete" || tc.mode == "challenge" || tc.mode == "receipt" || tc.mode == "launch"
			if result.Sent != sent || (calls == 1) != sent || result.Unknown != (tc.mode == "incomplete") {
				t.Fatal("dispatch or uncertainty mismatch")
			}
			if sent || tc.mode == "issue write" {
				if err := reserve(dir, c); !os.IsExist(err) {
					t.Fatal("failure cleared original intent", err)
				}
			}
		})
	}
}
