package gopaycli

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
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

const hfSettlementAck = `{"resp_code":"00000000","req_date":"20261201","req_seq_id":"REQ","hf_seq_id":"OUT","trans_stat":"S"}`
const hfSettlementQuery = `{"resp_code":"00000000","org_req_date":"20261201","org_req_seq_id":"REQ","org_hf_seq_id":"OUT","cash_amt":"1.00","trans_status":"S","fee_amt":"0.10"}`
const hfSettlementNotice = `{"sub_resp_code":"00000000","req_date":"20261201","req_seq_id":"REQ","hf_seq_id":"OUT","cash_amt":"1.00","trans_status":"S","fee_amt":"0.10","acct_status":"S","channel_status":"S","msg_type":"01"}`
const hfEncash = `{"token_no":"private-token","acct_id":"private-account"}`
const hfSurrogate = `{"bank_account_name":"private-name","purpose_desc":"demo","bank_card_no":"private-account","certificate_no":"private-id","card_acct_type":"P","certificate_type":"01"}`

func hfSettlementArgs(cmd string) []string {
	return hfTradeArgs(cmd + " --request-date 20261201 --request-no REQ --amount 1.00")
}

func TestSettlementSubmitAndRepeatGuard(t *testing.T) {
	for _, encashFirst := range []bool{true, false} {
		_, p := gatewayKeys(t, "HUIFU")
		der, err := x509.MarshalPKIXPublicKey(&p.PublicKey)
		if err != nil {
			t.Fatal(err)
		}
		key := base64.StdEncoding.EncodeToString(der)
		t.Setenv("GOPAY_HUIFU_RSA_ENCRYPT_PUBLIC_KEY", key)
		calls := 0
		r := runner{stateDir: privateDir(t), transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			calls++
			var body struct{ Data map[string]string }
			if json.NewDecoder(r.Body).Decode(&body) != nil || body.Data["huifu_id"] != "STORE" || body.Data["cash_amt"] != "1.00" || body.Data["req_date"] != "20261201" || body.Data["req_seq_id"] != "REQ" {
				t.Fatal("wrong submission")
			}
			if encashFirst {
				if r.URL.Path != huifu.V2SettlementEncashmentPath || body.Data["token_no"] != "private-token" || body.Data["into_acct_date_type"] != "D0" {
					t.Fatal("wrong token")
				}
			} else {
				if r.URL.Path != huifu.V2SettlementSurrogatePath || body.Data["into_acct_date_type"] != "T0" || body.Data["bank_card_no"] != "" || body.Data["certificate_no"] != "" {
					t.Fatal("exposed unencrypted account")
				}
				for k, want := range map[string]string{"bank_card_no_crypt": "private-account", "certificate_no_crypt": "private-id"} {
					b, e := base64.StdEncoding.DecodeString(body.Data[k])
					raw, err := rsa.DecryptPKCS1v15(rand.Reader, p, b)
					if e != nil || err != nil || string(raw) != want {
						t.Fatal("wrong encryption key or recipient")
					}
				}
			}
			return reply(r, `{"sign":"`+sign256(t, p, hfSettlementAck, base64.StdEncoding)+`","data":`+hfSettlementAck+"}"), nil
		})}
		send := func(cmd, input string, want int) result {
			a := hfSettlementArgs(cmd + " --request-file -")
			plan := invoke(t, r, a, input, 0)
			if plan.Sent || plan.SettlementKind == "" || plan.Arrival == "" || plan.Confirmation == "" || strings.Contains(asJSON(t, plan), "private-") {
				t.Error("unreviewable submission")
			}
			return invoke(t, r, append(slices.Clone(a), "--live", "--confirm", plan.Confirmation), input, want)
		}
		first, last := "encashment-submit --into-acct-date-type D0", "surrogate-submit --into-acct-date-type T0"
		input, other := hfEncash, hfSurrogate
		if !encashFirst {
			first, last = last, first
			input, other = other, input
		}
		ack := send(first, input, 0)
		if ack.Outcome != "accepted" || !ack.Accepted || !ack.Sent || ack.Transaction != "OUT" || ack.Status != "S" {
			t.Error("receipt not distinguished from paid")
		}
		if duplicate := send(last, other, 5); duplicate.Sent || calls != 1 || duplicate.Outcome != "blocked" {
			t.Error("duplicate cross-product payment")
		}
	}
}

func TestSettlementQueryAndCallback(t *testing.T) {
	_, p := gatewayKeys(t, "HUIFU")
	args := hfSettlementArgs("settlement-query --product surrogate --transaction OUT")
	for _, tc := range []struct {
		old, value, want string
		exit             int
	}{
		{"", "", "succeeded", 0}, {`"S"`, `"P"`, "pending", 0}, {`"S"`, `"F"`, "failed", 3}, {"{", `{"re_exchange":"Y",`, "reversed", 3},
		{"1.00", "2.00", "unknown", 4}, {"OUT", "OTHER", "unknown", 4}, {"20261201", "20261202", "unknown", 4}, {"REQ", "OTHER", "unknown", 4},
	} {
		wire := strings.Replace(hfSettlementQuery, tc.old, tc.value, 1)
		res := online(t, args, "", func(r *http.Request) *http.Response {
			var b struct{ Data map[string]string }
			if json.NewDecoder(r.Body).Decode(&b) != nil || len(b.Data) != 3 || b.Data["org_req_seq_id"] != "REQ" || b.Data["org_req_date"] != "20261201" || r.URL.Path != huifu.V2SettlementQueryPath {
				t.Fatal("unexpected settlement query")
			}
			return reply(r, `{"sign":"`+sign256(t, p, wire, base64.StdEncoding)+`","data":`+wire+"}")
		}, tc.exit)
		if res.Outcome != tc.want || res.IsReversed != (tc.want == "reversed") || res.Accepted {
			t.Error("wrong settlement outcome", tc.want)
		}
	}
	t.Setenv("GOPAY_HUIFU_MERCHANT_PRIVATE_KEY", "")
	for _, tc := range []struct {
		format, body, want string
		exit               int
	}{
		{"json", hfSettlementNotice, "succeeded", 0},
		{"form", strings.Replace(hfSettlementNotice, "{", `{"re_exchange":"Y",`, 1), "reversed", 3},
		{"form", strings.Replace(hfSettlementNotice, "1.00", "1.01", 1), "unverified", 4},
		{"json", strings.Replace(hfSettlementNotice, `"acct_status":"S"`, `"acct_status":"B"`, 1), "unknown", 4},
	} {
		args := hfSettlementArgs("settlement-notify --product surrogate --request-file - --transaction OUT --format " + tc.format)
		signature := sign256(t, p, tc.body, base64.StdEncoding)
		raw := asJSON(t, map[string]string{"resp_data": tc.body, "sign": signature})
		if tc.format == "form" {
			raw = url.Values{"sign": {signature}, "resp_data": {tc.body}}.Encode()
		}
		got := invoke(t, runner{}, args, raw, tc.exit)
		if got.Outcome != tc.want || got.Sent || got.Accepted || got.Live {
			t.Error("bad settlement notification", got.Outcome)
		}
	}
}

func TestSettlementOffline(t *testing.T) {
	for _, tc := range []struct{ cmd, body string }{
		{"encashment-submit --into-acct-date-type T0 --request-file -", hfEncash},
		{"surrogate-submit --into-acct-date-type D0 --request-file -", hfSurrogate},
		{"surrogate-submit --into-acct-date-type T0 --request-file -", strings.Replace(hfSurrogate, "bank_card_no", "bank_card_no_crypt", 1)},
		{"encashment-submit --into-acct-date-type D0 --request-file -", strings.Replace(hfEncash, "{", `{"cash_amt":"0.01",`, 1)},
		{"settlement-query --product OTHER", ""},
		{"settlement-notify --product surrogate --request-file - --format other", "{}"},
	} {
		invoke(t, runner{}, hfSettlementArgs(tc.cmd), tc.body, 2)
	}
	gatewayKeys(t, "HUIFU")
	path := filepath.Join(privateDir(t), "bad.pub")
	if err := os.WriteFile(path, []byte("invalid-key"), 0600); err != nil {
		t.Fatal(err)
	}
	args := append(hfSettlementArgs("surrogate-submit --into-acct-date-type T1 --request-file -"), "--encryption-key-file", path)
	r := runner{stateDir: privateDir(t)}
	plan := invoke(t, r, args, hfSurrogate, 0)
	res := invoke(t, r, append(args, "--live", "--confirm", plan.Confirmation), hfSurrogate, 2)
	if res.Sent {
		t.Error("sent with unverified key")
	}
}
