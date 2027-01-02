package gopaycli

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/go-pay/gopay/huifu"
)

func demoHuifuReceipt(t *testing.T) string {
	t.Helper()
	return asJSON(t, map[string]string{"path": huifu.QuickpaySmsSendPath, "environment": "test", "sys_id": "DEMO", "product_id": "PRODUCT",
		"huifu_id": "DEMO", "req_date": "20261201", "req_seq_id": "REQ01", "trans_amt": "0.01", "order_type": "P",
		"user_huifu_id": "DEMO_USER", "card_bind_id": "DEMO_CARD", "response_base64": "e30=", "plan_digest": strings.Repeat("0", 64)})
}

const hfSMS = `{"req_seq_id":"REQ01","req_date":"20261201","huifu_id":"DEMO","trans_amt":"0.01","card_bind_id":"DEMO_CARD","user_huifu_id":"DEMO_USER","trans_type":"QUICK_PAY_APPLY","resp_code":"00000100","sms_send_stat":"P","hf_seq_id":"APPLY"}`
const hfConfirmation = `{"req_seq_id":"REQ01","req_date":"20261201","trans_amt":"0.01","user_huifu_id":"DEMO_USER","trans_type":"QUICK_PAY","resp_code":"00000100","trans_stat":"P","hf_seq_id":"PAY"}`
const hfOnline = `{"org_req_seq_id":"REQ01","org_req_date":"20261201","huifu_id":"DEMO","trans_amt":"0.01","pay_type":"QUICK_PAY","resp_code":"00000000","trans_stat":"S","org_hf_seq_id":"PAY"}`

func quickArgs(name string) []string {
	return strings.Fields("huifu quickpay-" + name + " --sys-id DEMO --product-id PRODUCT --request-date 20261201 --request-no REQ01 --amount 0.01")
}

func TestHuifuQuickpayRoundTrip(t *testing.T) {
	for _, generic := range []bool{true, false} {
		_, platform := gatewayKeys(t, "HUIFU")
		dir := privateDir(t)
		file := filepath.Join(dir, "proof.json")
		calls := 0
		run := runner{stateDir: dir, transport: roundTrip(func(req *http.Request) (*http.Response, error) {
			calls++
			var v struct{ Data map[string]any }
			if !strings.HasPrefix(req.URL.String(), huifu.TestBaseURL+"/") {
				t.Fatal("wrong environment")
			}
			if json.NewDecoder(req.Body).Decode(&v) != nil || req.Method != "POST" || v.Data["req_seq_id"] != "REQ01" || v.Data["req_date"] != "20261201" || v.Data["huifu_id"] != "DEMO" {
				t.Fatal("lost order identity")
			}
			var data string
			switch calls {
			case 1:
				if req.URL.Path != huifu.QuickpaySmsSendPath || v.Data["trans_amt"] != "0.01" || v.Data["sms_code"] != nil || v.Data["card_bind_id"] != "DEMO_CARD" || v.Data["order_type"] != "P" {
					t.Fatal("bad SMS")
				}
				data = hfSMS
			case 2:
				if req.URL.Path != huifu.QuickpayPayPath || len(v.Data) != 4 || v.Data["sms_code"] != "000000" {
					t.Fatal("bad confirmation")
				}
				data = hfConfirmation
			default:
				t.Fatal("duplicate payment")
			}
			return reply(req, `{"data":`+data+`,"sign":"`+sign256(t, platform, data, base64.StdEncoding)+`"}`), nil
		})}
		live := func(r runner, args []string, body string, exit int) result {
			t.Helper()
			plan := invoke(t, r, args, body, 0)
			if plan.Confirmation == "" || plan.Reference != "REQ01" || plan.Amount != "0.01" {
				t.Fatal("missing confirmation data")
			}
			return invoke(t, r, append(slices.Clone(args), "--live", "--confirm", plan.Confirmation), body, exit)
		}
		send := append(quickArgs("sms"), "--notify-url", "https://merchant.invalid/sms", "--request-file", "-", "--receipt-file", file)
		receipt := live(run, send, string(exampleBody("huifu quickpay-sms")), 0)
		if !receipt.ReceiptSaved || !receipt.Accepted || receipt.Transaction != "APPLY" || calls != 1 {
			t.Fatal("no SMS receipt")
		}
		raw, err := os.ReadFile(file)
		if err != nil || strings.Contains(string(raw), "sms_code") || !strings.Contains(string(raw), "plan_digest") {
			t.Fatal("unsafe receipt")
		}
		confirm := append(quickArgs("confirm"), "--request-file", "-", "--sms-file", file)
		input := string(exampleBody("huifu quickpay-confirm"))
		other := strings.Fields("huifu request --path " + huifu.QuickpayPayPath + " --operation submit --request-file - --sys-id DEMO --product-id PRODUCT --amount 0.01")
		otherInput := `{"huifu_id":"DEMO","req_date":"20261201","req_seq_id":"REQ01","sms_code":"000000"}`
		invoke(t, run, other, otherInput, 2)
		other = append(other, "--sms-file", file)
		invoke(t, run, append(slices.Clone(confirm), "--order-type", "R"), input, 2)
		invoke(t, run, append(slices.Clone(confirm), "--environment", "production"), input, 2)
		invoke(t, run, confirm, `{"sms_code":"123"}`, 2)
		invoke(t, run, other, strings.Replace(otherInput, "REQ01", "NEW", 1), 2)
		isolated := run
		isolated.stateDir = privateDir(t)
		live(isolated, confirm, input, 5)
		// 改写未在同步回执中回显的订单类型，不能绕过原申请登记。
		changed := strings.Replace(string(raw), `"order_type":"P"`, `"order_type":"R"`, 1)
		if changed == string(raw) || os.WriteFile(file, []byte(changed), 0600) != nil {
			t.Fatal("receipt fixture")
		}
		live(run, append(slices.Clone(confirm), "--order-type", "R"), input, 5)
		var fields map[string]string
		if json.Unmarshal(raw, &fields) != nil {
			t.Fatal("invalid receipt")
		}
		fields["card_bind_id"] = "OTHER"
		if os.WriteFile(file, []byte(asJSON(t, fields)), 0600) != nil {
			t.Fatal("fixture")
		}
		live(run, confirm, input, 2)
		if os.WriteFile(file, raw, 0600) != nil {
			t.Fatal("fixture")
		}
		if generic {
			confirm, other = other, confirm
			input, otherInput = otherInput, input
		}
		ack := live(run, confirm, input, 0)
		if !ack.Accepted || ack.Transaction != "PAY" || ack.Outcome != "accepted" {
			t.Error("confirmation classified as paid")
		}
		live(run, other, otherInput, 5)
		if calls != 2 {
			t.Fatal("expected one SMS and one confirmation")
		}

		t.Setenv("GOPAY_HUIFU_MERCHANT_PRIVATE_KEY", "")
		smsDone := strings.NewReplacer("00000100", "00000000", `"P"`, `"S"`, "{", `{"product_id":"PRODUCT","order_type":"P",`).Replace(hfSMS)
		paid := strings.NewReplacer("00000100", "00000000", `"P"`, `"S"`, "{", `{"huifu_id":"DEMO","order_type":"P",`).Replace(hfConfirmation)
		for _, x := range []struct{ cmd, body, tx, want string }{
			{"sms-notify", smsDone, "APPLY", "observed"}, {"notify", paid, "PAY", "succeeded"},
		} {
			form := url.Values{"resp_data": {x.body}, "sign": {sign256(t, platform, x.body, base64.StdEncoding)}}.Encode()
			args := append(quickArgs(x.cmd), "--sms-file", file, "--request-file", "-", "--transaction", x.tx, "--format", "form")
			n := invoke(t, run, args, form, 0)
			if n.Sent || n.Outcome != x.want || n.Transaction != x.tx {
				t.Error("wrong notification", x.cmd)
			}
			bad := slices.Clone(args)
			bad[slices.Index(bad, "--transaction")+1] = "WRONG"
			invoke(t, run, bad, form, 4)
			bad = slices.Clone(args)
			if x.cmd == "notify" {
				bad[1] = "quickpay-sms-notify"
			} else {
				bad[1] = "quickpay-notify"
			}
			invoke(t, run, bad, form, 4)
		}
	}
}

func TestHuifuQuickpayLookup(t *testing.T) {
	_, p := gatewayKeys(t, "HUIFU")
	for _, kind := range []string{"P", "R"} {
		for _, generic := range []bool{false, true} {
			args := append(quickArgs("query"), "--transaction", "PAY", "--order-type", kind)
			var input string
			if generic {
				args = strings.Fields("huifu request --path " + huifu.OnlinePaymentQueryPath + " --operation query --sys-id DEMO --product-id PRODUCT --amount 0.01 --request-file - --order-type " + kind)
				input = `{"org_req_date":"20261201","huifu_id":"DEMO","org_req_seq_id":"REQ01","org_hf_seq_id":"PAY","pay_type":"QUICK_PAY"}`
			}
			exit := 0
			if kind == "R" {
				exit = 4
			}
			v := online(t, args, input, func(r *http.Request) *http.Response {
				if r.URL.Path != huifu.OnlinePaymentQueryPath {
					t.Fatal("wrong query product")
				}
				return reply(r, `{"data":`+hfOnline+`,"sign":"`+sign256(t, p, hfOnline, base64.StdEncoding)+`"}`)
			}, exit)
			if v.Unknown != (exit == 4) || exit == 0 && v.Outcome != "succeeded" {
				t.Error("payment and recharge mixed")
			}
		}
	}
}

func TestHuifuSMSStorageFailureAfterDispatch(t *testing.T) {
	_, p := gatewayKeys(t, "HUIFU")
	dir := privateDir(t)
	file := filepath.Join(dir, "receipt.json")
	calls := 0
	r := runner{stateDir: dir, transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		calls++
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) != 1 || !strings.HasSuffix(entries[0].Name(), ".intent") {
			t.Fatal("no local record before dispatch")
		}
		if err := os.WriteFile(filepath.Join(dir, entries[0].Name()+".receipt"), []byte("existing"), 0600); err != nil {
			t.Fatal(err)
		}
		return reply(req, `{"data":`+hfSMS+`,"sign":"`+sign256(t, p, hfSMS, base64.StdEncoding)+`"}`), nil
	})}
	args := append(quickArgs("sms"), "--notify-url", "https://merchant.invalid/sms", "--request-file", "-", "--receipt-file", file)
	body := string(exampleBody("huifu quickpay-sms"))
	plan := invoke(t, r, args, body, 0)
	live := append(args, "--live", "--confirm", plan.Confirmation)
	v := invoke(t, r, live, body, 5)
	if !v.Accepted || !v.Sent || v.ReceiptSaved || v.Outcome != "accepted" || calls != 1 {
		t.Fatal("lost upstream acceptance")
	}
	if again := invoke(t, r, live, body, 5); again.Sent || calls != 1 {
		t.Fatal("repeated sent operation")
	}
}
