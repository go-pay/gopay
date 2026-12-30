package gopaycli

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestRechargeCommands(t *testing.T) {
	_, p := gatewayKeys(t, "YEEPAY")
	t.Setenv("GOPAY_YEEPAY_APP_KEY", "app")
	for _, tc := range []struct {
		cmd, method, body, state, extra, outcome string
		exit                                     int
	}{
		{"submit", "BANK_TRANSFER", "", "INIT", `"remitComment":"private-token",`, "accepted", 0},
		{"submit", "B2C", `{"bankCode":"BOL","redirectUrl":"https://merchant.invalid/ok"}`, "INIT", `"payUrl":"https://private-url.invalid/launch",`, "accepted", 0},
		{"submit", "B2B", `{"bankCode":"BOL","redirectUrl":"https://merchant.invalid/ok","remark":"private-name"}`, "FAIL", "", "failed", 3},
		{"submit", "BANK_PAY", `{"bankCode":"XIB","bankAccountNo":"private-account"}`, "PAY_SUCCESS", "", "accepted", 0},
		{"submit", "QUICK_PUBLIC", `{"bankCode":"BOL","bankCardNo":"private-account"}`, "SUCCESS", "", "accepted", 0},
		{"query", "BANK_TRANSFER", "", "INIT", "", "pending", 0},
		{"query", "B2B", "", "ACCOUNTING", "", "pending", 0},
		{"query", "B2B", "", "ACCOUNTING_EXCEPTION", "", "accounting_exception", 3},
		{"query", "B2C", "", "SUCCESS", `"creditAmount":0.90,"fee":"0.10","payerAccountName":"private-name","payerAccountNo":"private-account",`, "succeeded", 0},
		{"query", "B2C", "", "CANCELED", "", "cancelled", 3},
		{"query", "B2C", "", "FAIL", "", "failed", 3},
		{"query", "B2C", "", "PAY_SUCCESS", "", "unknown", 4},
		{"query", "B2C", "", "SUCCESS", `"amount":"1.00",`, "unknown", 4},
	} {
		t.Run(tc.cmd+"/"+tc.method+"/"+tc.state, func(t *testing.T) {
			args := strings.Fields("yeepay recharge-" + tc.cmd + " --merchant-no M --request-no REQ --pay-type " + tc.method + " --amount 1.00")
			var file string
			if tc.cmd == "submit" {
				args = append(args, "--account-type", "FEE_ACCOUNT", "--fee-type", "INTER")
				if tc.body != "" {
					args = append(args, "--request-file", "-")
				}
				if tc.method == "BANK_TRANSFER" || tc.method == "B2C" || tc.method == "B2B" {
					file = filepath.Join(privateDir(t), "launch.json")
					args = append(args, "--launch-file", file)
				}
			} else {
				args = append(args, "--transaction", "YP")
			}
			res := online(t, args, tc.body, func(req *http.Request) *http.Response {
				const path = "/yop-center/rest/v1.0/account/recharge"
				if req.Header.Get("Authorization") == "" {
					t.Fatal("unsigned request")
				}
				if tc.cmd == "submit" {
					var data map[string]json.RawMessage
					if req.Method != "POST" || req.URL.Path != path || req.Header.Get("Content-Type") != "application/json" ||
						json.NewDecoder(req.Body).Decode(&data) != nil || string(data["amount"]) != "1.00" || string(data["accountType"]) != `"FEE_ACCOUNT"` || string(data["feeType"]) != `"INTER"` {
						t.Fatal("wrong recharge instruction")
					}
				} else if req.Method != "GET" || req.URL.Path != path+"/query" || req.URL.Query().Get("requestNo") != "REQ" || len(req.URL.Query()) != 3 {
					t.Fatal("unexpected query parameters")
				}
				body := `{"result":{` + tc.extra + `"status":"` + tc.state + `","payType":"` + tc.method + `","returnCode":"UA00000","merchantNo":"M","requestNo":"REQ","orderNo":"YP","orderAmount":1.00}}`
				r := reply(req, body)
				r.Header.Set("X-Yop-Sign", sign256(t, p, body, base64.RawURLEncoding))
				return r
			}, tc.exit)
			if res.Outcome != tc.outcome || res.Unknown != (tc.exit == 4) || res.Accepted != (tc.outcome == "accepted") || res.Product != tc.method || res.Amount != "1.00" {
				t.Fatal("misclassified recharge", res.Outcome)
			}
			if res.Outcome == "succeeded" && (res.CreditAmount != "0.90" || res.Fee != "0.10") {
				t.Error("missing separate fees")
			}
			if file != "" {
				raw, err := os.ReadFile(file)
				if res.Accepted {
					if err != nil || !res.LaunchSaved || !strings.Contains(string(raw), "private-") || strings.Contains(string(raw), "private-name") {
						t.Error("lost launch data or exposed unrelated fields")
					}
				} else if err == nil || res.LaunchSaved {
					t.Error("wrote launch data on refusal")
				}
			}
		})
	}
}

func TestRechargePreflightAndReservation(t *testing.T) {
	_, _ = gatewayKeys(t, "YEEPAY")
	t.Setenv("GOPAY_YEEPAY_APP_KEY", "app")
	args := strings.Fields("yeepay recharge-submit --merchant-no M --request-no R --amount 0.01 --pay-type BANK_PAY --request-file -")
	const body = `{"bankCode":"XIB","bankAccountNo":"private-account"}`
	var calls int
	r := runner{stateDir: privateDir(t), transport: roundTrip(func(req *http.Request) (*http.Response, error) { calls++; return reply(req, "{}"), nil })}
	plan := invoke(t, r, args, body, 0)
	if plan.Confirmation == "" || plan.AccountType != "FUND_ACCOUNT" || plan.FeeType != "OUTER" || plan.Accepted || plan.Sent {
		t.Fatal("unsafe offline plan")
	}
	live := append(slices.Clone(args), "--live", "--confirm", plan.Confirmation)
	changed := strings.Replace(body, "private-account", "OTHER", 1)
	invoke(t, r, live, changed, 2)
	invoke(t, r, append(slices.Clone(live), "--fee-type", "INTER"), body, 2)
	invoke(t, r, append(slices.Clone(live), "--account-type", "FEE_ACCOUNT"), body, 2)
	invoke(t, r, live, body, 4)
	next := invoke(t, r, args, changed, 0)
	invoke(t, r, append(slices.Clone(args), "--live", "--confirm", next.Confirmation), changed, 5)
	if calls != 1 {
		t.Error("duplicate recharge sent")
	}
	for _, bad := range []string{`{"bankCode":"OTHER"}`, `{"bankCode":"XIB","bankAccountNo":"private-account","amount":"9"}`, `{"bankCode":"XIB","bankAccountNo":"a","bankAccountNo":"b"}`, `{"bankCode":"XIB","bankAccountNo":"a","requestNo":"R"}`} {
		invoke(t, r, args, bad, 2)
	}
	for _, suffix := range []string{"BANK_TRANSFER", "UNKNOWN", "B2B", "B2C", "QUICK_PUBLIC"} {
		invoke(t, r, strings.Fields("yeepay recharge-submit --merchant-no M --request-no R --amount 1.00 --pay-type "+suffix), "", 2)
	}
}
