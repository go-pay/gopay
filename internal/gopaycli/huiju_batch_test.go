package gopaycli

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-pay/gopay/huiju"
)

const batchInput = `[
{"merchant_order_no":"O","receiver_account_no":"private-account","receiver_name":"private-name","receiver_account_type":"201","paid_amount":"1.00","paid_desc":"货款","paid_use":"204"},
{"merchant_order_no":"SECOND","receiver_account_no":"private-account-2","receiver_name":"private-name-2","receiver_account_type":"204","receiver_bank_channel_no":"BRANCH","paid_amount":"2.05","paid_desc":"说明","paid_use":"201"}
]`

func batchArgs(cmd string) []string {
	return strings.Fields("huiju batch-remit-" + cmd + " --merchant-no M --batch-no BATCH_1 --request-file - --amount 3.05")
}

func batchEnvelope(t *testing.T, merchant, platform *rsa.PrivateKey, sync bool, second string) string {
	t.Helper()
	key := rand.Text()[:16]
	sealed, err := huiju.RsaEncryptPKCS1(key, &merchant.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	encrypt := func(text string) string {
		cipher, err := huiju.AesECBEncrypt(text, key)
		if err != nil {
			t.Fatal(err)
		}
		return cipher
	}
	first := map[string]string{"status": "205", "merchant_order_no": "O", "platform_serial_no": "PO", "paid_amount": "1.00", "fee": "0.01", "receiver_account_no": encrypt("private-account"), "receiver_name": encrypt("private-name"), "complete_time": "2026-12-02 03:04:05"}
	other := map[string]string{"status": second, "merchant_order_no": "SECOND", "platform_serial_no": "PS", "paid_amount": "2.05", "fee": "0.02", "receiver_account_no": encrypt("private-account-2"), "receiver_name": encrypt("private-name-2"), "complete_time": "2026-12-02 03:04:05"}
	data := map[string]any{"batch_status": "203", "platform_batch_no": "PB", "merchant_batch_no": "BATCH_1", "request_count": 2, "request_amount": "3.05", "accept_count": 2, "accept_amount": "3.05", "success_count": 2, "success_amount": "3.05", "fail_count": 0, "fail_amount": "0.00", "fee_sum": "0.03", "details": []map[string]string{other, first}}
	if sync {
		data["process_count"], data["process_amount"] = 0, "0.00"
	}
	if second != "205" {
		data["success_count"], data["success_amount"] = 1, "1.00"
		if second == "202" {
			data["process_count"], data["process_amount"] = 1, "2.05"
			data["batch_status"] = "202"
			delete(other, "complete_time")
		} else {
			data["fail_count"], data["fail_amount"] = 1, "2.05"
			other["err_msg"] = "private-name"
		}
	}
	return joinEnvelope(t, platform, asJSON(t, data), sync, sealed)
}

func TestBatchRemitCLI(t *testing.T) {
	merchant, platform := gatewayKeys(t, "HUIJU")
	const ack = `{"merchant_batch_no":"BATCH_1","status":"201","request_count":2,"request_amount":"3.05","accept_count":2,"accept_amount":"3.05"}`
	res := online(t, batchArgs("submit"), batchInput, func(r *http.Request) *http.Response {
		var env map[string]string
		if r.URL.String() != "https://api.joinpay.com/remit" || json.NewDecoder(r.Body).Decode(&env) != nil || env["method"] != huiju.MethodBatchRemit || strings.Contains(env["data"], "private-") || strings.Count(env["data"], `"is_checked":"201"`) != 2 {
			t.Fatal("unexpected batch dispatch")
		}
		if !huiju.RsaVerifyMD5(huiju.FastpaySignString(env), env["sign"], &merchant.PublicKey) {
			t.Fatal("missing signature")
		}
		return reply(r, joinEnvelope(t, platform, ack, true, ""))
	}, 0)
	if !res.Accepted || res.Outcome != "accepted" || res.BatchSize != 2 || res.Batch == nil || res.Batch.Accepted != 2 || res.Batch.BatchOutcomes != nil || res.Amount != "3.05" {
		t.Fatal("wrong batch acceptance")
	}
	for _, tc := range []struct {
		second, outcome string
		exit            int
	}{{"205", "succeeded", 0}, {"204", "partial", 3}, {"202", "pending", 0}} {
		wire := batchEnvelope(t, merchant, platform, true, tc.second)
		res = online(t, append(batchArgs("query"), "--transaction", "PB"), batchInput, func(r *http.Request) *http.Response {
			var env map[string]string
			if json.NewDecoder(r.Body).Decode(&env) != nil || env["method"] != huiju.MethodBatchRemitQuery || env["data"] != `{"merchant_batch_no":"BATCH_1"}` || env["sec_key"] != "" {
				t.Fatal("query sent recipient details")
			}
			return reply(r, wire)
		}, tc.exit)
		if res.Outcome != tc.outcome || res.Batch == nil || res.Batch.BatchOutcomes == nil || res.Batch.Fee != "0.03" || res.Batch.Success+res.Batch.Pending+res.Batch.Failed != 2 || res.Accepted {
			t.Fatal("wrong batch summary", res.Outcome)
		}
	}
	file := filepath.Join(privateDir(t), "notification")
	if err := os.WriteFile(file, []byte(batchEnvelope(t, merchant, platform, false, "204")), 0600); err != nil {
		t.Fatal(err)
	}
	args := append(batchArgs("notify"), "--notify-file", file)
	res = invoke(t, runner{}, args, batchInput, 3)
	if res.Sent || res.Outcome != "partial" || res.Batch.Success != 1 || res.Batch.Failed != 1 || res.Batch.FailedAmount != "2.05" {
		t.Fatal("wrong mixed outcome")
	}
	invoke(t, runner{}, args, strings.Replace(batchInput, "private-account", "other-account", 1), 4)
	invoke(t, runner{}, append(args, "--transaction", "OTHER"), batchInput, 4)
}

func TestBatchRemitCLIConflictWithSingle(t *testing.T) {
	gatewayKeys(t, "HUIJU")
	for _, batchFirst := range []bool{true, false} {
		calls := 0
		r := runner{stateDir: privateDir(t), transport: roundTrip(func(*http.Request) (*http.Response, error) {
			calls++
			return nil, errors.New("simulated timeout")
		})}
		send := func(args []string, body string, exit int) {
			t.Helper()
			dry := invoke(t, r, args, body, 0)
			res := invoke(t, r, append(args, "--live", "--confirm", dry.Confirmation), body, exit)
			if res.Sent != (exit == 4) || res.Unknown != (exit == 4) {
				t.Fatal("unsafe outcome", res.Outcome)
			}
		}
		if batchFirst {
			send(batchArgs("submit"), batchInput, 4)
			send(remitArgs(), remitBody, 5)
			changed := strings.Fields("huiju batch-remit-submit --merchant-no M --batch-no OTHER --request-file - --amount 3.05")
			send(changed, batchInput, 5)
		} else {
			send(remitArgs(), remitBody, 4)
			send(batchArgs("submit"), batchInput, 5)
		}
		if calls != 1 {
			t.Fatal("same order dispatched more than once")
		}
	}
}

func TestBatchRemitCLIValidation(t *testing.T) {
	args := batchArgs("submit")
	for _, body := range []string{"[]", "{}", strings.Replace(batchInput, `"SECOND"`, `"O"`, 1), strings.Replace(batchInput, "2.05", "2.04", 1), strings.Replace(batchInput, "2.05", "2.050", 1), strings.Replace(batchInput, "{", `{"is_checked":"202",`, 1), strings.Replace(batchInput, "{", `{"merchant_batch_no":"X",`, 1), strings.Replace(batchInput, `"receiver_name"`, `"Receiver_name"`, 1)} {
		invoke(t, runner{}, args, body, 2)
	}
	invoke(t, runner{}, append(args, "--product", huiju.ProductCodeComposeOrder), batchInput, 2)
	invoke(t, runner{}, append(args, "--product", huiju.ProductCodeComposeOrder, "--first-product", huiju.ProductCodeDailyOrder), batchInput, 0)
	invoke(t, runner{}, append(batchArgs("notify"), "--notify-file", "-"), batchInput, 2)
	invoke(t, runner{}, append(batchArgs("query"), "--transaction", "bad space"), batchInput, 2)
}
