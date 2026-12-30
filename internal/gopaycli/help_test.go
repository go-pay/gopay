package gopaycli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/go-pay/gopay"
	"github.com/go-pay/gopay/huiju"
)

func loadUsage(t *testing.T, filter ...string) []commandHelp {
	t.Helper()
	var output bytes.Buffer
	var catalog struct {
		Version  string
		Commands []commandHelp
	}
	args := append([]string{"help"}, filter...)
	if err := Run(t.Context(), append(args, "--all"), nil, &output); err != nil || json.Unmarshal(output.Bytes(), &catalog) != nil || catalog.Version != gopay.Version {
		t.Fatalf("catalog: %v", err)
	}
	return catalog.Commands
}

func TestCatalogListsEveryOperation(t *testing.T) {
	t.Setenv("GOPAY_YEEPAY_APP_KEY", "fixture-secret")
	all := loadUsage(t)
	if len(all) != len(commands()) {
		t.Fatal("missing or extra commands")
	}
	var sum int
	seen := map[string]bool{}
	for _, provider := range []string{"yeepay", "huiju", "huifu", "shouxinyi"} {
		sub := loadUsage(t, provider)
		if len(sub) == 0 {
			t.Error("empty provider")
		}
		for _, h := range sub {
			if !strings.HasPrefix(h.Command, provider+" ") || seen[h.Command] {
				t.Error("unexpected catalog entry")
			}
			seen[h.Command] = true
			enc, _ := json.Marshal(h)
			if strings.Contains(string(enc), "fixture-secret") || len(h.Required) == 0 || len(h.ExampleArgs) < 2 {
				t.Error("unusable catalog entry")
			}
			if h.Action == verify && h.DefaultMode != "verify" || h.Action != verify && h.DefaultMode != "dry-run" {
				t.Error("unsafe default mode")
			}
			for _, key := range h.Required {
				if !slices.Contains(h.Options, key) || !slices.Contains(h.ExampleArgs, "--"+key) {
					t.Error("missing required argument", h.Command, key)
				}
			}
			for _, flag := range []string{"--live", "--issue", "--confirm"} {
				if slices.Contains(h.ExampleArgs, flag) {
					t.Error("example enabled execution")
				}
			}
		}
		sum += len(sub)
	}
	if sum != len(all) {
		t.Error("provider totals do not match")
	}
	invoke(t, runner{}, []string{"help", "unknown", "--all"}, "", 2)
}

// 响应回放另由各渠道签验测试负责。示例中的外部回执仅用于验证命令结构，不伪造成功。
func TestCatalogExamplesAndRequiredFlags(t *testing.T) {
	for _, h := range loadUsage(t) {
		t.Run(h.Command, func(t *testing.T) {
			for _, key := range h.CredentialEnv {
				t.Setenv(key, "")
			}
			args := slices.Clone(h.ExampleArgs)
			dir := privateDir(t)
			input := string(h.Stdin)
			for i := 2; i < len(args); i += 2 {
				if i+1 >= len(args) {
					t.Fatal("missing argument value")
				}
				key := args[i]
				v := args[i+1]
				if !strings.HasSuffix(key, "-file") {
					continue
				}
				if v == "-" {
					if !json.Valid(h.Stdin) {
						t.Fatal("no valid body for stdin example")
					}
					continue
				}
				path := filepath.Join(dir, filepath.Base(v))
				args[i+1] = path
				switch key {
				case "--launch-file", "--receipt-file":
					continue
				case "--sms-file":
					if strings.HasPrefix(h.Command, "huifu ") {
						if err := os.WriteFile(path, []byte(demoHuifuReceipt(t)), 0600); err != nil {
							t.Fatal(err)
						}
						continue
					}
					data := map[string]string{"method": huiju.MethodAgreementPaySms, "mch_no": "DEMO", "mch_order_no": "ORDER01", "jp_order_no": "PLATFORM01", "mch_req_time": "2026-12-01 10:11:12", "order_amount": "0.01", "response_base64": "e30="}
					if h.Command == "huiju agreement-sms-sign" {
						data["method"] = huiju.MethodAgreementSignSms
						delete(data, "order_amount")
					}
					if h.Command == "huiju direct-sms-pay" {
						data["method"] = huiju.MethodDirectPaySms
					}
					if err := os.WriteFile(path, []byte(asJSON(t, data)), 0600); err != nil {
						t.Fatal(err)
					}
				default:
					if err := os.WriteFile(path, []byte("{}"), 0600); err != nil {
						t.Fatal(err)
					}
				}
			}
			r := runner{stateDir: privateDir(t), transport: roundTrip(func(*http.Request) (*http.Response, error) { t.Fatal("help example dispatched"); return nil, nil })}
			expected := 0
			if h.Action == verify {
				expected = 4
			}
			res := invoke(t, r, args, input, expected)
			if !res.Valid || res.Sent || res.Accepted || res.Live || res.Mode != h.DefaultMode || res.Unit != h.Unit {
				t.Errorf("wrong example result: %s %s %s / %s", res.Command, res.Mode, res.Unit, h.Unit)
			}
			if (h.Action == submit || h.Action == issue) != (res.Confirmation != "") {
				t.Error("wrong approval mode")
			}
			for _, k := range h.Required {
				idx := slices.Index(args, "--"+k)
				if idx < 2 {
					t.Fatalf("missing %s", k)
				}
				reduced := slices.Delete(slices.Clone(args), idx, idx+2)
				var buf bytes.Buffer
				r.out = &buf
				r.in = strings.NewReader(input)
				if err := r.run(t.Context(), reduced); ExitCode(err) != 2 {
					t.Errorf("documented required flag --%s was not enforced (%v)", k, err)
				}
			}
			files, err := os.ReadDir(r.stateDir)
			if err != nil || len(files) != 0 {
				t.Error("help example wrote state")
			}
		})
	}
}
