package gopaycli

import (
	"encoding/json"
	"maps"
	"testing"

	"github.com/go-pay/gopay/huifu"
)

func TestHuifuRequestRoutesAndIdentities(t *testing.T) {
	original := map[string]string{"huifu_id": "M", "req_date": "20261201", "req_seq_id": "REQ"}
	for _, tc := range []struct {
		path, operation string
		fields          map[string]string
		amount          string
	}{
		{huifu.ScanpayRefundPath, "refund", map[string]string{"org_req_date": "20261130", "org_req_seq_id": "ORDER", "ord_amt": "1.00"}, "1.00"},
		{huifu.ScanpayClosePath, "close", map[string]string{"org_req_date": "20261130", "org_hf_seq_id": "ORDER"}, ""},
		{huifu.QuickpayFrontpayPath, "submit", map[string]string{"trans_amt": "1.00", "notify_url": "https://shop.invalid/callback", "extend_pay_data": "{}", "terminal_device_data": "{}", "risk_check_data": "{}"}, "1.00"},
		{huifu.QuickbuckleQueryPath, "query", map[string]string{"out_cust_id": "C"}, ""},
	} {
		args := []string{"huifu", "request", "--sys-id", "M", "--product-id", "P", "--operation", tc.operation, "--path", tc.path, "--request-file", "-"}
		fields := maps.Clone(original)
		maps.Copy(fields, tc.fields)
		r := invoke(t, runner{}, args, asJSON(t, fields), 0)
		if r.Sent || r.Reference != "REQ" || r.Amount != tc.amount || (r.Confirmation == "") != (tc.operation == "query") {
			t.Error("invalid plan", tc.path)
		}
	}
	for _, tc := range []struct {
		path   string
		fields map[string]string
		amount string
	}{
		{huifu.JSPayPath, map[string]string{"huifu_id": "other"}, ""},
		{huifu.JSPayPath, map[string]string{"notify_url": "http://insecure.invalid/"}, ""},
		{huifu.JSPayPath, map[string]string{"req_date": "20260230"}, ""},
		{huifu.JSPayPath, map[string]string{"trade_type": "ALIPAY"}, ""},
		{huifu.JSPayPath, map[string]string{"goods_desc": "demo", "trade_type": "ALIPAY", "trans_amt": "1.00"}, "2.00"},
		{huifu.ScanpayRefundPath, nil, ""},
		{huifu.ScanpayClosePath, map[string]string{"org_req_date": "20261130", "org_req_seq_id": "ORDER", "org_hf_seq_id": "wrong id"}, ""},
		{huifu.ScanpayClosePath, map[string]string{"org_req_date": "20261130", "org_hf_seq_id": "ORDER"}, "1.00"},
		{huifu.QuickpayFrontpayPath, nil, ""},
		{huifu.QuickbuckleQueryPath, nil, ""},
		{huifu.QuickbuckleQueryPath, map[string]string{"out_cust_id": "C"}, "1.00"},
		{huifu.QuickpayPayPath, nil, ""},
		{huifu.OnlinePaymentQueryPath, map[string]string{"org_req_date": "20261130", "org_req_seq_id": "ORDER"}, "1.00"},
	} {
		c := call{command: command{kind: submit}, plan: plan{merchant: "M"}, args: map[string]string{"amount": tc.amount}}
		if huifuOperation(tc.path) == "query" {
			c.kind = query
		}
		fields := maps.Clone(original)
		maps.Copy(fields, tc.fields)
		if err := c.prepareHuifuFields(tc.path, fields); err == nil {
			t.Error("bad route accepted", tc.path)
		}
	}
	if huifuRequestFields("unsupported") != "" {
		t.Fatal("unknown route permitted")
	}
}

func TestHuifuCLIRejectsUntrustedConfiguration(t *testing.T) {
	for _, url := range []string{"http://host.invalid", "https://user@host.invalid", "https://host.invalid/x", "://", "https://host.invalid?x=1"} {
		var c call
		if err := c.setGatewayOrigin(url); err == nil || c.host != "" {
			t.Fatal("unexpected gateway allowed")
		}
	}
	args := []string{"huifu", "request", "--sys-id", "M", "--product-id", "P", "--path", huifu.ScanpayQueryPath, "--request-file", "-", "--amount", "1.00"}
	for _, extra := range [][]string{{"--environment", "unknown"}, {"--launch-file", "file"}, {"--order-type", "P"}} {
		invoke(t, runner{}, append(args, extra...), hfQueryBody, 2)
	}
	args[7] = huifu.OnlinePaymentQueryPath
	invoke(t, runner{}, append(args, "--order-type", "P"), hfQueryBody, 2)
	queryArgs := []string{"huifu", "scanpay-query", "--sys-id", "M", "--product-id", "P", "--request-date", "20261201", "--request-no", "REQ", "--amount", "1.00"}
	invoke(t, runner{}, append(queryArgs, "--transaction", "bad id"), "", 2)
	notify := []string{"huifu", "payment-notify", "--sys-id", "M", "--product-id", "P", "--request-date", "20261201", "--request-no", "REQ", "--amount", "1.00", "--request-file", "-"}
	t.Setenv("GOPAY_HUIFU_PLATFORM_PUBLIC_KEY", "invalid")
	t.Setenv("GOPAY_HUIFU_MERCHANT_PRIVATE_KEY", "")
	invoke(t, runner{}, notify, "{}", 4)
	invoke(t, runner{}, append(queryArgs, "--live"), "", 2)
	t.Setenv("GOPAY_HUIFU_MERCHANT_PRIVATE_KEY", "bad")
	invoke(t, runner{}, append(queryArgs, "--live"), "", 2)
}

func TestHuifuEvidenceOriginalIdentity(t *testing.T) {
	c := call{command: command{kind: verify}, plan: plan{merchant: "M", Reference: "REQ"}, args: map[string]string{"request-date": "20261201"}}
	fields := map[string]any{"huifu_id": "M", "req_date": "20261201", "req_seq_id": "REQ", "resp_code": "00000000"}
	for k, v := range map[string]any{"hf_seq_id": json.Number("7"), "req_date": "20261202", "huifu_id": "OTHER", "resp_code": "UNKNOWN"} {
		changed := maps.Clone(fields)
		changed[k] = v
		if _, err := c.huifuEvidence(huifu.JSPayPath, changed); err == nil {
			t.Error("wrong evidence", k)
		}
	}
	c.kind = query
	if ev, err := c.huifuEvidence(huifu.QuickbuckleQueryPath, fields); err != nil || ev.Outcome != "observed" {
		t.Fatal("card query status", err)
	}
	fields["trans_stat"] = "F"
	c.kind = submit
	if ev, err := c.huifuEvidence(huifu.JSPayPath, fields); err != nil || ev.Outcome != "failed" {
		t.Fatal("rejected order", err)
	}
}
