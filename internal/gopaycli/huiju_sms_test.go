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

	"github.com/go-pay/gopay/huiju"
)

const cardInput = `{"payer_name":"private-name","id_type":"1","id_no":"private-account","bank_card_no":"private-account","mobile_no":"private-account"}`
const boundInput = `{"sign_no":"private-token"}`
const confirmInput = `{"sms_code":"fixture-secret"}`

func fastpaySMSArgs(command, receiptPath string) []string {
	a := strings.Fields("huiju " + command + " --merchant-no M --order-no O --request-file -")
	if command != "agreement-sms-sign" {
		a = append(a, "--request-time", joinWhen)
	}
	if command != "agreement-sign-sms" && command != "agreement-sms-sign" {
		a = append(a, "--amount", "1.20")
	}
	switch command {
	case "agreement-sign-sms":
		a = append(a, "--receipt-file", receiptPath)
	case "agreement-pay-sms", "agreement-pay", "direct-pay-sms":
		a = append(a, "--product-name", "book", "--notify-url", "https://shop.invalid/notify")
		if command != "agreement-pay" {
			a = append(a, "--receipt-file", receiptPath)
		}
	default:
		a = append(a, "--sms-file", receiptPath)
	}
	return a
}

func TestSMSApplicationAndConfirmation(t *testing.T) {
	_, p := gatewayKeys(t, "HUIJU")
	for _, tc := range []struct {
		start, confirm, body, method, methodConfirm string
		sign                                        bool
	}{
		{"agreement-sign-sms", "agreement-sms-sign", cardInput, "fastPay.agreement.signSms", "fastPay.agreement.smsSign", true},
		{"agreement-pay-sms", "agreement-sms-pay", boundInput, "fastPay.agreement.paySms", "fastPay.agreement.smsPay", false},
		{"direct-pay-sms", "direct-sms-pay", cardInput, "fastPay.direct.paySms", "fastPay.direct.smsPay", false},
	} {
		t.Run(tc.start, func(t *testing.T) {
			dir := privateDir(t)
			receipt := filepath.Join(dir, "sms.json")
			args := fastpaySMSArgs(tc.start, receipt)
			res := online(t, args, tc.body, func(req *http.Request) *http.Response {
				var env map[string]string
				if json.NewDecoder(req.Body).Decode(&env) != nil || env["method"] != tc.method || env["sec_key"] == "" || strings.Contains(env["data"], "private-") || req.URL.Path != "/fastpay" {
					t.Fatal("unexpected SMS request")
				}
				fields := map[string]string{"mch_order_no": "O", "jp_order_no": "JP", "order_status": "P1000"}
				if !tc.sign {
					fields["order_amount"] = "1.20"
					fields["order_desc"] = "book"
				}
				return reply(req, joinEnvelope(t, p, asJSON(t, fields), true, ""))
			}, 0)
			if !res.Accepted || !res.ReceiptSaved || res.Outcome != "accepted" || res.Transaction != "JP" {
				t.Fatal("SMS step treated as payment")
			}
			b, err := os.ReadFile(receipt)
			var proof map[string]string
			if err != nil || json.Unmarshal(b, &proof) != nil || proof["mch_req_time"] != joinWhen || proof["method"] != tc.method || strings.Contains(string(b), "private-") {
				t.Fatal("missing or sensitive SMS proof")
			}
			raw, err := base64.StdEncoding.DecodeString(proof["response_base64"])
			if err != nil || strings.Contains(string(raw), "private-") || strings.Contains(string(raw), "fixture-secret") {
				t.Fatal("secret in stored response")
			}
			confirm := fastpaySMSArgs(tc.confirm, receipt)
			signFile := filepath.Join(dir, "sign.json")
			if tc.sign {
				confirm = append(confirm, "--receipt-file", signFile)
			}
			res = online(t, confirm, confirmInput, func(req *http.Request) *http.Response {
				var env, data map[string]string
				if json.NewDecoder(req.Body).Decode(&env) != nil || json.Unmarshal([]byte(env["data"]), &data) != nil || env["method"] != tc.methodConfirm || env["sec_key"] != "" || data["mch_order_no"] != "O" || data["sms_code"] != "fixture-secret" {
					t.Fatal("wrong SMS confirmation request")
				}
				fields := map[string]string{"mch_order_no": "O", "jp_order_no": "JP", "order_status": "P1000"}
				if tc.sign {
					if len(data) != 2 {
						t.Fatal("extra confirmation data")
					}
					fields["sign_no"] = "private-token"
				} else if len(data) != 3 || data["mch_req_time"] != joinWhen {
					t.Fatal("wrong original request time")
				}
				return reply(req, joinEnvelope(t, p, asJSON(t, fields), true, ""))
			}, 0)
			if !res.Accepted || res.Outcome != "accepted" || res.ReceiptSaved != tc.sign {
				t.Fatal("wrong confirmation outcome")
			}
			if tc.sign {
				data, err := os.ReadFile(signFile)
				if err != nil || !strings.Contains(string(data), "private-token") || strings.Contains(string(data), "fixture-secret") {
					t.Fatal("credential not isolated")
				}
			}
		})
	}
}

func TestSMSReceiptBindingAndReverification(t *testing.T) {
	_, platform := gatewayKeys(t, "HUIJU")
	const data = `{"mch_order_no":"O","jp_order_no":"JP","order_amount":"1.20","order_status":"P1000","order_desc":"book"}`
	raw := joinEnvelope(t, platform, data, true, "")
	info := map[string]string{"method": "fastPay.agreement.paySms", "mch_no": "M", "mch_order_no": "O", "order_amount": "1.20", "mch_req_time": joinWhen, "jp_order_no": "JP", "response_base64": base64.StdEncoding.EncodeToString([]byte(raw))}
	file := filepath.Join(privateDir(t), "sms.json")
	write := func() {
		t.Helper()
		if err := os.WriteFile(file, []byte(asJSON(t, info)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write()
	args := fastpaySMSArgs("agreement-sms-pay", file)
	r := runner{stateDir: privateDir(t)}
	plan := invoke(t, r, args, confirmInput, 0)
	for k, bad := range map[string]string{"method": "fastPay.direct.paySms", "mch_no": "OTHER", "mch_order_no": "OTHER", "order_amount": "1.00", "mch_req_time": "2026-12-01 11:22:33", "response_base64": "bad:::"} {
		saved := info[k]
		info[k] = bad
		write()
		invoke(t, r, args, confirmInput, 2)
		info[k] = saved
	}
	write()
	invoke(t, r, append(slices.Clone(args), "--live", "--confirm", plan.Confirmation), `{"sms_code":"other"}`, 2)
	info["response_base64"] = base64.StdEncoding.EncodeToString([]byte(strings.Replace(raw, "1.20", "1.21", 1)))
	write()
	invoke(t, r, append(slices.Clone(args), "--live", "--confirm", plan.Confirmation), confirmInput, 2)
	forged := invoke(t, r, args, confirmInput, 0)
	invoke(t, r, append(slices.Clone(args), "--live", "--confirm", forged.Confirmation), confirmInput, 2)
	if files, err := os.ReadDir(r.stateDir); err != nil || len(files) != 0 {
		t.Fatal("unverified prior receipt reached HTTP boundary")
	}
	invoke(t, r, fastpaySMSArgs("direct-sms-pay", file), confirmInput, 2)
}
func TestAgreementChargeAndFaceRequired(t *testing.T) {
	_, p := gatewayKeys(t, "HUIJU")
	face := filepath.Join(privateDir(t), "input.json")
	if err := os.WriteFile(face, []byte(`{"mch_no":"M","mch_order_no":"FACE","face_trx_no":"TX"}`), 0600); err != nil {
		t.Fatal(err)
	}
	args := append(fastpaySMSArgs("agreement-pay", ""), "--face-file", face)
	res := online(t, args, boundInput, func(req *http.Request) *http.Response {
		var env, data map[string]string
		if json.NewDecoder(req.Body).Decode(&env) != nil || env["method"] != huiju.MethodAgreementPay || json.Unmarshal([]byte(env["data"]), &data) != nil || data["face_trx_no"] != "TX" || strings.Contains(env["data"], "private-") {
			t.Fatal("wrong charge instruction")
		}
		return reply(req, joinEnvelope(t, p, `{"mch_order_no":"O","jp_order_no":"J","order_amount":"1.20","order_desc":"book","order_status":"P1000"}`, true, ""))
	}, 0)
	if res.Outcome != "accepted" || !res.Sent {
		t.Fatal("submission represented as final payment")
	}
	if err := os.WriteFile(face, []byte(`{"mch_no":"OTHER","mch_order_no":"FACE","face_trx_no":"TX"}`), 0600); err != nil {
		t.Fatal(err)
	}
	invoke(t, runner{}, args, boundInput, 2)
	receipt := filepath.Join(privateDir(t), "receipt")
	args = fastpaySMSArgs("agreement-pay-sms", receipt)
	res = online(t, args, boundInput, func(req *http.Request) *http.Response {
		var env map[string]string
		if err := json.Unmarshal([]byte(joinEnvelope(t, p, "{}", true, "")), &env); err != nil {
			t.Fatal(err)
		}
		env["biz_code"] = huiju.FaceRequiredCode
		var err error
		env["sign"], err = huiju.RsaSignMD5(huiju.FastpaySignString(env), p)
		if err != nil {
			t.Fatal(err)
		}
		return reply(req, asJSON(t, env))
	}, 3)
	if res.Outcome != "verification_required" || res.Accepted || res.ReceiptSaved {
		t.Fatal("challenge treated as confirmed")
	}
	if _, err := os.Stat(receipt); !os.IsNotExist(err) {
		t.Error("invalid SMS proof written")
	}
	invoke(t, runner{}, append(fastpaySMSArgs("direct-pay-sms", receipt), "--sign-type", "3"), cardInput, 2)
}
