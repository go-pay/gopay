package gopaycli

import (
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/go-pay/gopay/huifu"
	"github.com/huifurepo/bspay-go-sdk/BsPaySdk"
)

func TestHuifuSignedGateway(t *testing.T) {
	m, p := gatewayKeys(t, "HUIFU")
	for _, tc := range []struct {
		args                    []string
		input, path, raw, state string
		exit                    int
	}{
		{hfArgs(), hfPayBody, huifu.JSPayPath, `{"req_seq_id":"REQ","huifu_id":"M","trans_stat":"P","trans_amt":"1.00","pay_info":"private-token","hf_seq_id":"H","resp_code":"00000100"}`, "accepted", 0},
		{strings.Fields("huifu scanpay-query --sys-id M --product-id PROD --request-no REQ --request-date 20261011 --amount 1.00"), "", huifu.ScanpayQueryPath, `{"org_req_seq_id":"REQ","huifu_id":"M","trans_amt":1.00,"org_hf_seq_id":"H","trans_stat":"S","resp_code":"00000000"}`, "succeeded", 0},
		{strings.Fields("huifu scanpay-refund-query --sys-id M --product-id PROD --request-no REQ --request-date 20261011 --amount 1.00"), "", huifu.ScanpayRefundQueryPath, `{"org_req_seq_id":"REQ","huifu_id":"M","ord_amt":"1.00","org_hf_seq_id":"HF","trans_stat":"F","resp_code":"00000000"}`, "failed", 3},
		{strings.Fields("huifu scanpay-query --sys-id M --product-id PROD --request-no REQ --request-date 20261011 --amount 1.00"), "", huifu.ScanpayQueryPath, `{"org_req_seq_id":"WRONG","huifu_id":"M","trans_amt":1.00,"org_hf_seq_id":"H","trans_stat":"S","resp_code":"00000000"}`, "unknown", 4},
	} {
		t.Run(tc.state, func(t *testing.T) {
			res := online(t, tc.args, tc.input, func(r *http.Request) *http.Response {
				var sent struct {
					Sign  string
					Data  json.RawMessage
					SysID string `json:"sys_id"`
				}
				if r.URL.String() != huifu.TestBaseURL+tc.path || json.NewDecoder(r.Body).Decode(&sent) != nil || sent.SysID != "M" {
					t.Fatal("Huifu gateway HTTP mismatch")
				}
				digest := sha256.Sum256(sent.Data)
				sig, err := base64.StdEncoding.DecodeString(sent.Sign)
				if err != nil || rsa.VerifyPKCS1v15(&m.PublicKey, crypto.SHA256, digest[:], sig) != nil {
					t.Fatal("unsigned request")
				}
				if tc.path == huifu.ScanpayQueryPath && !strings.Contains(string(sent.Data), `"org_req_date":"20261011"`) {
					t.Fatal("original date missing")
				}
				return reply(r, `{"sys_id":"M","product_id":"PROD","sign":"`+sign256(t, p, tc.raw, base64.StdEncoding)+`","data":`+tc.raw+`}`)
			}, tc.exit)
			if res.Outcome != tc.state || res.Environment != "test" {
				t.Error("unexpected evidence", res.Outcome)
			}
		})
	}
}

func TestHuifuPaymentCallback(t *testing.T) {
	_, p := gatewayKeys(t, "HUIFU")
	t.Setenv("GOPAY_HUIFU_MERCHANT_PRIVATE_KEY", "")
	args := strings.Fields("huifu payment-notify --sys-id M --product-id PROD --request-date 20261011 --request-no R --amount 1.00 --request-file -")
	const data = `{"huifu_id":"M","req_date":"20261011","req_seq_id":"R","trans_amt":"1.00","trans_stat":"S","hf_seq_id":"H","resp_code":"00000000"}`
	wire := asJSON(t, map[string]string{"resp_code": "00000000", "resp_data": data, "sign": sign256(t, p, data, base64.StdEncoding)})
	if res := invoke(t, runner{}, args, wire, 0); res.Sent || res.Outcome != "succeeded" {
		t.Error("unverified callback")
	}
	invoke(t, runner{}, args, strings.Replace(wire, "1.00", "2.00", 1), 4)
}

func TestHuifuChannelFormAndSM2(t *testing.T) {
	keys, err := BsPaySdk.GenerateSm2KeyPair()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOPAY_HUIFU_MERCHANT_PRIVATE_KEY", "")
	t.Setenv("GOPAY_HUIFU_PLATFORM_PUBLIC_KEY", keys.PublicKey)
	args := "huifu payment-notify --merchant-no STORE --sys-id SYSTEM --product-id PROD --format form --sign-type SM2 --request-date 20261011 --request-no R --amount 1.00 --request-file -"
	const data = `{"huifu_id":"STORE","req_date":"20261011","req_seq_id":"R","trans_amt":"1.00","trans_stat":"S","hf_seq_id":"H","resp_code":"00000000","extra":"SECRET+%2B"}`
	form := func(body string) string {
		sig, err := BsPaySdk.Sign(body, &BsPaySdk.MerchSysConfig{SignType: huifu.SignTypeSM2, Sm2MerchPrivateKey: keys.PrivateKey})
		if err != nil {
			t.Fatal(err)
		}
		return url.Values{"resp_code": {"10000"}, "resp_data": {body}, "sign": {sig}}.Encode()
	}
	raw := form(data)
	if res := invoke(t, runner{}, strings.Fields(args), raw, 0); res.Sent || res.Outcome != "succeeded" || res.Transaction != "H" {
		t.Fatal("wrong notification state")
	}
	for _, change := range [][2]string{{"STORE", "SYSTEM"}, {"20261011", "20261012"}, {`"R"`, `"OTHER"`}, {`"1.00"`, `"1.01"`}, {`"H"`, `123`}, {"00000000", "00000100"}} {
		res := invoke(t, runner{}, strings.Fields(args), form(strings.Replace(data, change[0], change[1], 1)), 4)
		if res.Sent || res.Accepted || res.Outcome == "succeeded" {
			t.Fatal("mismatched payment accepted")
		}
	}
	invoke(t, runner{}, strings.Fields(args), raw+"&SIGN=wrong", 4)
	for _, change := range [][2]string{{"--request-date 20261011", ""}, {"--format form", "--format xml"}, {"--sign-type SM2", "--sign-type WRONG"}} {
		invoke(t, runner{}, strings.Fields(strings.Replace(args, change[0], change[1], 1)), raw, 2)
	}
}

func TestHuifuV3QueryDoesNotInferV4Fields(t *testing.T) {
	c := &call{command: command{kind: query}, plan: plan{merchant: "STORE", Reference: "REQ", Amount: "0.01"}}
	for _, path := range []string{huifu.ScanpayQueryPath, huifu.ScanpayRefundQueryPath} {
		for _, data := range []map[string]any{
			{"resp_code": "00000000", "req_seq_id": "REQ", "hf_seq_id": "H", "huifu_id": "STORE", "trans_amt": "0.01", "ord_amt": "0.01", "trans_stat": "S"},
			{"resp_code": "00000000", "org_req_seq_id": "REQ", "hf_seq_id": "H", "huifu_id": "STORE", "trans_amt": "0.01", "ord_amt": "0.01", "trans_stat": "S"},
		} {
			ev, _ := c.huifuEvidence(path, data)
			if ev.Outcome == "succeeded" {
				t.Fatal("wrong version reported success")
			}
		}
	}
}

func TestHuifuResponseMode(t *testing.T) {
	_, p := gatewayKeys(t, "HUIFU")
	const wire = `{ "trans_stat":"S","huifu_id":"STORE","req_date":"20261201","req_seq_id":"PAY","hf_seq_id":"HP","trans_amt":"1.23","resp_code":"00000000" }`
	const sorted = `{"hf_seq_id":"HP","huifu_id":"STORE","req_date":"20261201","req_seq_id":"PAY","resp_code":"00000000","trans_amt":"1.23","trans_stat":"S"}`
	for _, mode := range []string{"raw", "sorted"} {
		for _, source := range []string{wire, sorted} {
			exit := 0
			if (mode == "raw") != (source == wire) {
				exit = 4
			}
			v := online(t, hfTradeArgs(hfV4QueryArgs+" --response-sign-mode "+mode), "", func(req *http.Request) *http.Response {
				return reply(req, `{"data":`+wire+`,"sign":"`+sign256(t, p, source, base64.StdEncoding)+`"}`)
			}, exit)
			if v.Unknown != (exit != 0) {
				t.Error("wrong signature mode")
			}
		}
	}
	invoke(t, runner{}, hfTradeArgs(hfV4QueryArgs+" --response-sign-mode auto"), "", 2)
	args := hfTradeArgs("v4-create --request-file -")
	plan := invoke(t, runner{}, args, hfV4Create, 0)
	invoke(t, runner{}, append(args, "--response-sign-mode", "sorted", "--live", "--confirm", plan.Confirmation), hfV4Create, 2)
}
