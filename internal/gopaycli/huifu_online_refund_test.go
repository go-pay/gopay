package gopaycli

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/go-pay/gopay/huifu"
)

const (
	hfRefundInput  = `{"terminal_device_data":{"device_type":"4","device_ip":"192.0.2.10"},"risk_check_data":{"ip_addr":"192.0.2.10"},"remark":"private detail"}`
	hfRefundArgs   = " --request-date 20261202 --request-no REF --amount 1.20"
	hfOriginalArgs = " --payment-date 20261201 --order-no PAY --payment-transaction HP --original-amount 10.00 --request-file -"
	hfRefundAck    = `{"huifu_id":"STORE","req_date":"20261202","req_seq_id":"REF","org_req_date":"20261201","org_req_seq_id":"PAY","org_hf_seq_id":"HP","ord_amt":"1.20","resp_code":"00000100","trans_stat":"P"}`
	hfRefundResult = `{"huifu_id":"STORE","org_req_date":"20261202","org_req_seq_id":"REF","org_hf_seq_id":"HR","ord_amt":"1.20","resp_code":"00000000","trans_stat":"S"}`
	hfRefundNotice = `{"huifu_id":"STORE","req_date":"20261202","req_seq_id":"REF","hf_seq_id":"HR","org_req_date":"20261201","org_req_seq_id":"PAY","org_ord_amt":"10.00","ord_amt":"1.20","trans_type":"TRANS_REFUND","resp_code":"00000000","trans_stat":"S"}`
)

func TestHuifuOnlineRefundGateway(t *testing.T) {
	_, platform := gatewayKeys(t, "HUIFU")
	for _, tc := range []struct {
		submit     bool
		data, want string
		exit       int
	}{
		{true, hfRefundAck, "accepted", 0},
		{true, strings.Replace(hfRefundAck, `"P"`, `"S"`, 1), "accepted", 0},
		{true, strings.Replace(hfRefundAck, `"P"`, `"F"`, 1), "unknown", 4},
		{true, strings.Replace(hfRefundAck, "HP", "OTHER", 1), "unknown", 4},
		{false, hfRefundResult, "succeeded", 0},
		{false, strings.Replace(hfRefundResult, `"S"`, `"F"`, 1), "failed", 3},
		{false, strings.Replace(hfRefundResult, `"S"`, `"P"`, 1), "pending", 0},
		{false, strings.Replace(hfRefundResult, "1.20", "1.21", 1), "unknown", 4},
	} {
		args := hfTradeArgs("online-refund-query" + hfRefundArgs + " --transaction HR")
		body := ""
		if tc.submit {
			args = hfTradeArgs("online-refund-submit" + hfRefundArgs + hfOriginalArgs + " --notify-url https://merchant.invalid/refund")
			body = hfRefundInput
		}
		r := online(t, args, body, func(req *http.Request) *http.Response {
			var envelope struct {
				Data map[string]string `json:"data"`
			}
			if json.NewDecoder(req.Body).Decode(&envelope) != nil {
				t.Fatal("expected JSON strings")
			}
			d := envelope.Data
			if tc.submit {
				if req.URL.Path != huifu.OnlinePaymentRefundPath || d["org_req_date"] != "20261201" || d["req_date"] != "20261202" ||
					d["req_seq_id"] != "REF" || d["org_req_seq_id"] != "PAY" || d["org_hf_seq_id"] != "HP" || d["ord_amt"] != "1.20" || d["notify_url"] == "" ||
					d["terminal_device_data"] == "" || d["risk_check_data"] == "" || d["remark"] != "private detail" || d["org_ord_amt"] != "" {
					t.Fatal("bad online refund request")
				}
			} else if req.URL.Path != huifu.OnlinePaymentRefundQueryPath || len(d) != 3 || d["org_req_date"] != "20261202" || d["org_req_seq_id"] != "REF" {
				t.Fatal("wrong refund query")
			}
			return reply(req, `{"sign":"`+sign256(t, platform, tc.data, base64.StdEncoding)+`","data":`+tc.data+`}`)
		}, tc.exit)
		if r.Outcome != tc.want || tc.submit && r.Transaction != "" || !tc.submit && tc.exit == 0 && r.Transaction != "HR" {
			t.Fatal("payment and refund confused", r.Outcome)
		}
	}
}

func TestHuifuOnlineRefundNotification(t *testing.T) {
	_, platform := gatewayKeys(t, "HUIFU")
	t.Setenv("GOPAY_HUIFU_MERCHANT_PRIVATE_KEY", "")
	args := hfTradeArgs("online-refund-notify" + hfRefundArgs + hfOriginalArgs + " --transaction HR")
	for _, format := range []string{"json", "form"} {
		for _, tc := range []struct {
			raw  string
			exit int
		}{
			{hfRefundNotice, 0},
			{strings.Replace(hfRefundNotice, "10.00", "9.99", 1), 4},
			{strings.Replace(hfRefundNotice, "TRANS_REFUND", "QUICK_PAY", 1), 4},
			{strings.Replace(hfRefundNotice, "HR", "OTHER", 1), 4},
		} {
			sign := sign256(t, platform, tc.raw, base64.StdEncoding)
			wire := `{"resp_data":` + tc.raw + `,"sign":"` + sign + `"}`
			if format == "form" {
				wire = url.Values{"resp_data": {tc.raw}, "sign": {sign}}.Encode()
			}
			r := invoke(t, runner{}, append(args, "--format", format), wire, tc.exit)
			if r.Sent || (r.Outcome == "succeeded") != (tc.exit == 0) {
				t.Fatal("invalid offline notification outcome")
			}
		}
	}
}

func TestHuifuOnlineRefundPreflight(t *testing.T) {
	for _, name := range []string{"online-refund-submit", "online-refund-query", "online-refund-notify"} {
		for _, key := range []string{"", "bad-key"} {
			t.Setenv("GOPAY_HUIFU_PLATFORM_PUBLIC_KEY", key)
			t.Setenv("GOPAY_HUIFU_MERCHANT_PRIVATE_KEY", key)
			expectNoEvidence(t, exampleCall(t, "huifu "+name))
		}
	}
	gatewayKeys(t, "HUIFU")
	expectNoEvidence(t, exampleCall(t, "huifu online-refund-notify"))
	for _, mutate := range []func(*call){
		func(c *call) { c.args["sys-id"] = "bad id" },
		func(c *call) { c.args["request-date"] = "20260229" },
		func(c *call) { c.args["amount"] = "1.01" },
		func(c *call) { c.args["payment-date"] = "20261202" },
		func(c *call) { c.args["order-no"] = c.args["request-no"] },
		func(c *call) { c.args["payment-transaction"] = "bad id" },
		func(c *call) { c.body = []byte(`{"org_req_date":"20261201"}`) },
		func(c *call) { c.body = []byte("{}") },
		func(c *call) { c.body = []byte(`{"risk_check_data":{"ip_addr":"192.0.2.10"}}`) },
		func(c *call) { c.body = []byte(strings.Replace(hfRefundInput, "192.0.2.10", "127.0.0.1", 1)) },
		func(c *call) { c.args["notify-url"] = "https://user@pay.invalid/notify" },
	} {
		c := exampleCall(t, "huifu online-refund-submit")
		mutate(c)
		if c.prepare(c) == nil {
			t.Fatal("invalid original or device accepted")
		}
	}
	c := exampleCall(t, "huifu online-refund-notify")
	c.args["format"] = "xml"
	if c.prepare(c) == nil {
		t.Fatal("invalid format")
	}
}
