package gopaycli

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/go-pay/gopay/shouxinyi"
	"github.com/go-pay/gopay/shouxinyi/utils"
)

const withdrawArgs = "shouxinyi withdraw-submit --merchant-id M --request-id R --amount-fen 100 --notify-url https://shop.invalid/withdraw"
const withdrawDepute = " --depute-mark DO_DEPUTE --received-fen 98 --fee-fen 2"

func TestWithdrawCommands(t *testing.T) {
	m, p := gatewayKeys(t, "SHOUXINYI")
	account := filepath.Join(privateDir(t), "account.json")
	if err := os.WriteFile(account, []byte(`{"accountType":"PRIVATE","accountName":"private-name","bankCardNumberDec":"private-account"}`), 0600); err != nil {
		t.Fatal(err)
	}
	const request = `{"location":{"lat":"30","lng":"120"},"remark":"demo"}`
	for _, tc := range []struct {
		cmd, status, outcome string
		exit                 int
	}{
		{"submit", "SUCCESS", "accepted", 0},
		{"query", "SUCCESS", "succeeded", 0}, {"query", "FAIL", "failed", 3}, {"query", "REMITING", "pending", 0}, {"query", "INIT", "pending", 0}, {"query", "UNKNOWN", "unknown", 4},
		{"notify", "SUCCESS", "succeeded", 0}, {"notify", "FAIL", "failed", 3}, {"notify", "INIT", "unverified", 4},
	} {
		t.Run(tc.cmd+"/"+tc.status, func(t *testing.T) {
			fields := map[string]string{"merchantId": "M", "requestId": "R", "orderId": "T"}
			var args []string
			var input, source string
			if tc.cmd == "submit" {
				args = strings.Fields(withdrawArgs + withdrawDepute + " --request-file -")
				input = request
				fields["status"] = "SUCCESS"
				source = "M#T#R#SUCCESS#"
			} else {
				args = strings.Fields("shouxinyi withdraw-" + tc.cmd + " --merchant-id M --request-id R --amount-fen 100 --received-fen 98 --transaction T")
				args = append(args, "--account-file", account)
				fields["accountName"], fields["bankCardNumberDec"], fields["accountType"] = "private-name", "private-account", "PRIVATE"
				fields["withdrawStatus"], fields["withdrawAmount"], fields["receivedAmount"] = tc.status, "100", "98"
				source = "private-name#PRIVATE#private-account#M#T#98#R#"
				if tc.cmd == "query" {
					fields["status"] = "SUCCESS"
					source += "SUCCESS#"
				}
				source += "100#" + tc.status + "#"
			}
			body, key := payEaseEnvelope(t, m, p, fields, source)
			var ev result
			if tc.cmd == "notify" {
				t.Setenv("GOPAY_SHOUXINYI_ENCRYPT_KEY", key)
				args = append(args, "--request-file", "-")
				ev = invoke(t, runner{}, args, body, tc.exit)
				if ev.Sent || ev.Live {
					t.Error("notification attempted transport")
				}
				wrong := slices.Clone(args)
				wrong[slices.Index(wrong, "--transaction")+1] = "OTHER"
				invoke(t, runner{}, wrong, body, 4)
			} else {
				ev = online(t, args, input, func(r *http.Request) *http.Response {
					data, e1 := io.ReadAll(r.Body)
					session, e2 := utils.PrivateDecrypt(r.Header.Get("encryptKey"), p)
					plain, e3 := utils.AesECBDecrypt(string(data), session)
					var req map[string]any
					if e1 != nil || e2 != nil || e3 != nil || json.Unmarshal([]byte(plain), &req) != nil || req["requestId"] != "R" || req["merchantId"] != "M" || req["hmac"] == nil || strings.Contains(plain, "private-") {
						t.Fatal("bad request or leaked recipient")
					}
					if tc.cmd == "submit" {
						if r.URL.String() != shouxinyi.BaseUrl+shouxinyi.Withdraw || req["receivedAmount"] != "98" || req["withdrawAmount"] != "100" || req["location"] == nil || req["fee"] != nil || req["deputeMark"] != "DO_DEPUTE" {
							t.Error("wrong withdrawal request")
						}
					} else if r.URL.String() != shouxinyi.BaseUrl+shouxinyi.WithdrawQuery || len(req) != 4 {
						t.Error("query leaked original details")
					}
					v := reply(r, body)
					v.Header.Set("encryptKey", key)
					return v
				}, tc.exit)
			}
			if ev.Outcome != tc.outcome || ev.Accepted != (tc.cmd == "submit") || ev.Amount != "100" || ev.ExpectedReceivedFen != "98" {
				t.Error("unknown or misclassified withdrawal", ev.Outcome)
			}
			if tc.exit != 4 && tc.cmd != "submit" && (ev.ReceivedFen != "98" || ev.Status != tc.status || ev.Transaction != "T") {
				t.Error("wrong receipt fields")
			}
		})
	}
}

func TestWithdrawOfflineGuards(t *testing.T) {
	r := runner{stateDir: privateDir(t)}
	args := strings.Fields(withdrawArgs + withdrawDepute)
	plan := invoke(t, r, args, "", 0)
	if plan.FeeFen != "2" || plan.ExpectedReceivedFen != "98" || plan.Confirmation == "" || plan.Sent {
		t.Fatal("unreviewable instruction")
	}
	for _, tail := range []string{" --received-fen 98", " --fee-fen 2", " --depute-mark NOT_DO_DEPUTE --received-fen 98 --fee-fen 2",
		" --depute-mark DO_DEPUTE --received-fen 98", " --depute-mark DO_DEPUTE --received-fen 98 --fee-fen 1", " --depute-mark DO_DEPUTE --received-fen 101 --fee-fen 2", " --account-file -"} {
		invoke(t, r, strings.Fields(withdrawArgs+tail), "", 2)
	}
	changed := slices.Clone(args)
	changed[slices.Index(changed, "--received-fen")+1] = "99"
	invoke(t, r, append(changed, "--live", "--confirm", plan.Confirmation), "", 2)
	for _, body := range []string{`{"bankCardNumberDec":"private-account"}`, `{"withdrawAmount":"1"}`, `{"receivedAmount":"1"}`, `{"notifyUrl":"https://wrong.invalid"}`, `{"location":{"lat":"0","lng":"181"}}`, `{"location":{"lat":"30","lng":"110","card":"private-account"}}`, `{"merchantId":"OTHER"}`} {
		invoke(t, r, append(slices.Clone(args), "--request-file", "-"), body, 2)
	}
}
