package gopaycli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/go-pay/gopay"
	"github.com/go-pay/gopay/huifu"
)

const (
	payoutBody   = `{"receiveType":"REAL_TIME","receiverAccountNo":"private-account","receiverAccountName":"private-name","bankAccountType":"DEBIT_CARD","receiverBankCode":"BANK"}`
	transferBody = `{"name":"private-name","bankCardNum":"private-account"}`
	remitBody    = `{"receiver_account_no":"private-account","receiver_name":"private-name","receiver_account_type":"201","paid_use":"204","paid_desc":"采购"}`
	hfQueryBody  = `{"org_req_date":"20261011","org_req_seq_id":"REQ","huifu_id":"M"}`
	hfPayBody    = `{"req_date":"20261011","req_seq_id":"REQ","huifu_id":"M","goods_desc":"demo","trade_type":"ALIPAY","trans_amt":"1.00"}`
)

func payoutArgs() []string {
	return strings.Fields("yeepay payout-submit --merchant-no M --request-no R --amount 1.00 --app-key app --request-file -")
}
func aggregateArgs() []string {
	return strings.Fields("huiju aggregate-prepay --merchant-no M --order-no O --amount 1.00 --product-name demo --trade-merchant-no T")
}
func remitArgs() []string {
	return strings.Fields("huiju remit-submit --merchant-no M --order-no O --amount 1.00 --request-file -")
}
func transferArgs() []string {
	return strings.Fields("shouxinyi transfer-submit --merchant-id M --request-id R --amount-fen 100 --notify-url https://notify.invalid/pay --request-file -")
}
func hfArgs() []string {
	return []string{"huifu", "request", "--sys-id", "M", "--product-id", "PROD", "--operation", "submit", "--path", huifu.JSPayPath, "--request-file", "-"}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func invoke(t *testing.T, r runner, args []string, input string, code int) result {
	t.Helper()
	var out bytes.Buffer
	r.in, r.out = strings.NewReader(input), &out
	if r.transport == nil {
		r.transport = roundTrip(func(*http.Request) (*http.Response, error) {
			t.Error("unexpected dispatch")
			return nil, errors.New("unexpected request")
		})
	}
	err := r.run(t.Context(), args)
	if got := ExitCode(err); got != code {
		t.Fatalf("%s %s exit=%d want=%d, %v", args[0], args[1], got, code, err)
	}
	var res result
	if json.Unmarshal(out.Bytes(), &res) != nil || res.Outcome == "" {
		t.Fatal("expected one JSON document")
	}
	for _, token := range []string{"private-account", "private-name", "secret-file", "private-url", "private-signer", "private-token", "provider-body", "untrusted-argument", "fixture-secret"} {
		if strings.Contains(out.String(), token) || err != nil && strings.Contains(err.Error(), token) {
			t.Fatal("unsafe output")
		}
	}
	if (code != 0) != (res.Error != "") {
		t.Fatal("exit code and error field disagree")
	}
	return res
}

func runJSON(t *testing.T, args ...string) map[string]any {
	t.Helper()
	var out bytes.Buffer
	if err := Run(t.Context(), args, nil, &out); err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if json.Unmarshal(out.Bytes(), &v) != nil {
		t.Fatal("missing JSON")
	}
	return v
}

func TestVersionCommand(t *testing.T) {
	if runJSON(t, "version")["version"] != gopay.Version {
		t.Fatal("version skew")
	}
}
func TestHelpCoversCommands(t *testing.T) {
	help := runJSON(t, "help")
	names := help["commands"].([]any)
	if len(names) != len(commands())+2 {
		t.Fatal("incomplete help")
	}
	seen := make(map[string]bool)
	for _, cmd := range commands() {
		if !slices.Contains(names, any(cmd.name)) || seen[cmd.name] {
			t.Fatal("missing or duplicate command", cmd.name)
		}
		seen[cmd.name] = true
		args := strings.Fields(cmd.name)
		if runJSON(t, append(args, "--help")...)["command"] != cmd.name {
			t.Fatal(cmd.name)
		}
		if runJSON(t, "help", args[0], args[1])["summary"] == "" {
			t.Fatal("missing usage")
		}
		if !slices.Contains(runJSON(t, args[0])["commands"].([]any), any(cmd.name)) {
			t.Fatal(cmd.name)
		}
		invoke(t, runner{}, args, "", 2)
	}
	for _, args := range [][]string{nil, {"-h"}, {"--help"}, {"help", "huifu"}} {
		if runJSON(t, args...)["commands"] == nil {
			t.Fatal("no help")
		}
	}
}

func TestPayoutSubmitDefaultsToDryRun(t *testing.T) {
	args := payoutArgs()
	res := invoke(t, runner{}, args, payoutBody, 0)
	if res.Command != "yeepay payout-submit" || res.Mode != "dry-run" || res.Live || res.Accepted || res.Sent || !res.Valid || res.Outcome != "validated" || len(res.Confirmation) != 64 {
		t.Fatal("dry-run misrepresented as money movement")
	}
}
func TestHuijuRemitDryRun(t *testing.T) {
	for _, name := range []string{"remit-submit", "remit-query"} {
		a := remitArgs()
		a[1] = name
		res := invoke(t, runner{}, a, remitBody, 0)
		if res.Unit != "yuan" || res.Sent || res.Reference != "O" {
			t.Error("bad remit plan")
		}
	}
}
func TestReadOnlyCommandsDefaultToDryRun(t *testing.T) {
	for _, line := range []string{
		"yeepay payout-query --merchant-no M --request-no R --amount 1.00",
		"huiju aggregate-query --merchant-no M --order-no O --amount 1.00",
		"huiju refund-query --merchant-no M --refund-no R --amount 1.00",
		"yeepay order-query --merchant-no M --order-no O --amount 1.00",
		"huifu scanpay-query --sys-id M --product-id P --request-no R --request-date 20261011 --amount 1.00",
		"shouxinyi transfer-query --merchant-id M --request-id Q --amount-fen 10",
	} {
		res := invoke(t, runner{}, strings.Fields(line), "", 0)
		if !res.Valid || res.Confirmation != "" || res.Sent || res.Accepted {
			t.Fatal("query required money movement")
		}
	}
}

func TestHuifuAndShouxinyiDryRunCommands(t *testing.T) {
	file := filepath.Join(t.TempDir(), "request.json")
	if err := os.WriteFile(file, []byte(hfQueryBody), 0600); err != nil {
		t.Fatal(err)
	}
	r := invoke(t, runner{}, []string{"huifu", "request", "--sys-id", "M", "--product-id", "PROD", "--path", huifu.ScanpayQueryPath, "--amount", "1.00", "--request-file", file}, "", 0)
	if r.Provider != "huifu" || r.Reference != "REQ" || r.Environment != "test" || r.Accepted {
		t.Fatal("incorrect query plan")
	}
	r = invoke(t, runner{}, transferArgs(), transferBody, 0)
	if r.Unit != "fen" || r.Amount != "100" || r.Sent {
		t.Fatal("wrong transfer plan")
	}
}

func TestFinancialSubmitRequiresExplicitConfirmation(t *testing.T) {
	for _, tc := range []struct {
		args []string
		body string
	}{
		{payoutArgs(), payoutBody}, {remitArgs(), remitBody}, {aggregateArgs(), ""}, {transferArgs(), transferBody}, {hfArgs(), hfPayBody},
	} {
		p := invoke(t, runner{}, tc.args, tc.body, 0)
		if len(p.Confirmation) != 64 {
			t.Fatal("missing confirmation")
		}
		for _, extra := range [][]string{{"--live"}, {"--live", "--confirm", "LIVE"}, {"--confirm", p.Confirmation}, {"--live", "--dry-run"}, {"--live", "--live"}, {"--live=false"}} {
			res := invoke(t, runner{}, append(slices.Clone(tc.args), extra...), tc.body, 2)
			if res.Sent || res.Unknown || res.Accepted {
				t.Fatal("unsafe live attempt")
			}
		}
	}
}

func TestOperatorInputRejectedBeforeNetwork(t *testing.T) {
	for _, line := range []string{
		"unknown untrusted-argument", "help untrusted-argument", "version extra", "version --live", "huiju aggregate-query --amount 0.00 --order-no O --merchant-no M",
		"shouxinyi transfer-query --merchant-id M --request-id R --amount-fen 000", "shouxinyi transfer-query --merchant-id M --request-id R --amount 0.01",
		"yeepay payout-query --merchant-no M --amount 1.00 --request-no R --server-root https://private-url.invalid",
		"huiju aggregate-query --order-no O --merchant-no M --amount 1.00 --timeout untrusted-argument",
		"huifu scanpay-query --product-id P --sys-id M --request-date 20260230 --amount 1.00 --request-no R",
		"huiju refund-submit --merchant-no M --order-no O --refund-no R --amount 1.00 --version 2.3",
		"huiju aggregate-query --merchant-no M --order-no O --amount 1.00 --timeout 501ms",
	} {
		invoke(t, runner{}, strings.Fields(line), "", 2)
	}
	for _, extra := range [][]string{{"--receiver-account-no", "private-account"}, {"--merchant-no", "M"}, {"--amount=2.00"}, {"--timeout", "9m"}, {"--timeout=0s"}, {"bad"}, {"--base-url", "https://private-url.invalid"}} {
		invoke(t, runner{}, append(payoutArgs(), extra...), payoutBody, 2)
	}
	for _, body := range []string{"", `{}`, `null`, payoutBody + "{}", strings.Repeat("x", requestLimit+1), strings.Replace(payoutBody, `"receiveType"`, `"RECEIVETYPE":"x","receiveType"`, 1), strings.Replace(payoutBody, `"private-name"`, `1`, 1), strings.Replace(payoutBody, `"private-name"`, `null`, 1), strings.Replace(payoutBody, "{", `{"unknown":"private-token",`, 1)} {
		invoke(t, runner{}, payoutArgs(), body, 2)
	}
}

func TestOperationErrorMarksTransportAsUnknown(t *testing.T) {
	t.Setenv("GOPAY_HUIJU_API_KEY", "fixture-secret")
	dir := privateDir(t)
	var calls atomic.Int32
	r := runner{stateDir: dir, transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		calls.Add(1)
		if req.URL.String() != "https://trade.joinpay.com/tradeRt/uniPay" {
			t.Error("wrong host")
		}
		return nil, errors.New("provider-body")
	})}
	args := aggregateArgs()
	p := invoke(t, r, args, "", 0)
	live := append(args, "--live", "--confirm", p.Confirmation)
	res := invoke(t, r, live, "", 4)
	if !res.Sent || !res.Unknown || res.Outcome != "unknown" || res.Accepted {
		t.Fatal("uncertain result lost")
	}
	res = invoke(t, r, live, "", 5)
	if res.Sent || res.Unknown || res.Outcome != "blocked" || calls.Load() != 1 {
		t.Fatal("replayed after timeout")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatal("no submission reservation")
	}
	b, err := os.ReadFile(filepath.Join(dir, entries[0].Name()))
	if err != nil || string(b) != p.Confirmation+"\n" {
		t.Fatal("unsafe or incomplete record")
	}
}

func TestConcurrentReplayProtection(t *testing.T) {
	t.Setenv("GOPAY_HUIJU_API_KEY", "fixture-secret")
	var calls, blocked, unknown atomic.Int32
	r := runner{stateDir: privateDir(t), transport: roundTrip(func(*http.Request) (*http.Response, error) {
		calls.Add(1)
		return nil, context.DeadlineExceeded
	})}
	a := aggregateArgs()
	p := invoke(t, r, a, "", 0)
	a = append(a, "--live", "--confirm", p.Confirmation)
	var g sync.WaitGroup
	for range 12 {
		g.Go(func() {
			rr := r
			rr.out = io.Discard
			switch ExitCode(rr.run(t.Context(), a)) {
			case 4:
				unknown.Add(1)
			case 5:
				blocked.Add(1)
			default:
				t.Error("unexpected submit outcome")
			}
		})
	}
	g.Wait()
	if calls.Load() != 1 || unknown.Load() != 1 || blocked.Load() != 11 {
		t.Errorf("dispatch=%d, blocked=%d, unknown=%d", calls.Load(), blocked.Load(), unknown.Load())
	}
}

func TestConfirmationBoundToRequest(t *testing.T) {
	a := payoutArgs()
	p := invoke(t, runner{}, a, payoutBody, 0)
	for _, pair := range [][2]string{{"private-name", "private-other"}, {"private-account", "other-account"}, {"BANK", "NEWBANK"}} {
		body := strings.Replace(payoutBody, pair[0], pair[1], 1)
		res := invoke(t, runner{}, append(a, "--live", "--confirm", p.Confirmation), body, 2)
		if res.Outcome != "blocked" {
			t.Error("confirmation not bound to receiver")
		}
	}
	for _, pair := range [][2]string{{"M", "N"}, {"R", "Q"}, {"1.00", "9.00"}, {"app", "app2"}} {
		args := slices.Clone(a)
		args[slices.Index(args, pair[0])] = pair[1]
		res := invoke(t, runner{}, append(args, "--live", "--confirm", p.Confirmation), payoutBody, 2)
		if res.Outcome != "blocked" {
			t.Error("confirmation not bound to payment")
		}
	}
}
