package huifu

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"testing"
)

func onlineRefundFixture() OnlinePaymentRefundRequest {
	return OnlinePaymentRefundRequest{
		ReqDate: "20261202", ReqSeqId: "REFUND", HuifuId: "SYSTEM", OrdAmt: "1.20",
		TerminalDeviceData: `{"device_type":"1","device_ip":"192.0.2.2"}`, RiskCheckData: `{"ip_addr":"192.0.2.2"}`,
		ExtendInfos: map[string]any{"org_req_date": "20261201", "org_req_seq_id": "PAY", "org_hf_seq_id": "TX",
			"notify_url": "https://merchant.invalid/refund", "remark": "test"},
	}
}

func TestOnlinePaymentRefund(t *testing.T) {
	f := newResponseFixture(t)
	q := onlineRefundFixture()
	const ack = `{"resp_code":"00000100","huifu_id":"SYSTEM","req_date":"20261202","req_seq_id":"REFUND","org_req_date":"20261201","org_req_seq_id":"PAY","org_hf_seq_id":"TX","ord_amt":"1.20","trans_stat":"P"}`
	for _, tc := range []struct {
		old, replacement string
		ok               bool
	}{
		{"", "", true},
		{"PAY", "OTHER", false}, {"1.20", "1.19", false}, {"TX", "OTHER", false}, {"20261202", "20261203", false},
		{`"req_seq_id":"REFUND",`, "", false}, {`"huifu_id":"SYSTEM",`, "", false},
	} {
		c := f.withGateway(t, "/v2/trade/onlinepayment/refund", strings.Replace(ack, tc.old, tc.replacement, 1), func(fields map[string]any) {
			if len(fields) != 11 || fields["req_date"] != q.ReqDate || fields["req_seq_id"] != q.ReqSeqId || fields["huifu_id"] != "SYSTEM" || fields["ord_amt"] != "1.20" ||
				fields["org_req_date"] != "20261201" || fields["org_req_seq_id"] != "PAY" || fields["org_hf_seq_id"] != "TX" ||
				fields["risk_check_data"] != q.RiskCheckData || fields["terminal_device_data"] != q.TerminalDeviceData || fields["extend_infos"] != nil {
				t.Fatal("wrong wire fields")
			}
		})
		r, err := c.OnlinePaymentRefund(t.Context(), q)
		if (err == nil) != tc.ok || (r != nil) != tc.ok {
			t.Fatalf("refund %q %v", tc.old, err)
		}
	}
	if len(q.ExtendInfos) != 5 || q.ExtendInfos["org_req_date"] != "20261201" {
		t.Fatal("input mutated")
	}
	for range 40 {
		if _, err := f.BuildRequest(t.Context(), OnlinePaymentRefundPath, &q); err != nil {
			t.Fatal(err)
		}
		if _, err := f.VerifyResponseFor(q, f.reply(t, ack)); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := f.OnlinePaymentRefund(ctx, q); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := f.V2OnlinePaymentRefundQueryDetail(ctx, OnlineOrder{HuifuID: "SYSTEM", ReqDate: q.ReqDate, ReqSeqID: q.ReqSeqId, Amount: q.OrdAmt}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestOnlineRefundPreflight(t *testing.T) {
	for _, tc := range []struct {
		key   string
		value any
		valid bool
	}{
		{"org_req_date", "20261203", false}, {"org_req_date", "20260230", false}, {"org_req_seq_id", "REFUND", false},
		{"org_hf_seq_id", "not a trade", false}, {"org_req_seq_id", "", false}, {"org_req_date", nil, false},
		{"org_party_order_id", "X", false}, {"notify_url", "http://test.invalid", false}, {"remark", strings.Repeat("a", 85), false},
		{"extra", "x", false}, {"remark", false, false}, {"huifu_id", "OTHER", false}, {"req_date", "20261201", false},
		{"loan_flag", "0", false}, {"loan_flag", "N", true}, {"loan_undertaker", "A", true}, {"loan_undertaker", "A A", false},
		{"loan_acct_type", "05", true}, {"loan_acct_type", "02", false},
		{"acct_split_bunch", "[]", false}, {"combinedpay_data", "[{}]", false}, {"acct_split_bunch", `{"acct_infos":[{"div_amt":"1.20"}]}`, true},
	} {
		q := onlineRefundFixture()
		q.ExtendInfos[tc.key] = tc.value
		if (ValidateOnlinePaymentRefund(q) == nil) != tc.valid {
			t.Error("wrong validation", tc.key)
		}
	}
	for _, mutate := range []func(*OnlinePaymentRefundRequest){
		func(q *OnlinePaymentRefundRequest) { q.OrdAmt = "0.00" }, func(q *OnlinePaymentRefundRequest) { q.OrdAmt = "1e4" },
		func(q *OnlinePaymentRefundRequest) { q.OrdAmt = "100000000000.00" }, func(q *OnlinePaymentRefundRequest) { q.ReqSeqId = "" },
		func(q *OnlinePaymentRefundRequest) { q.RiskCheckData = "{}" }, func(q *OnlinePaymentRefundRequest) { q.TerminalDeviceData = "" },
		func(q *OnlinePaymentRefundRequest) {
			delete(q.ExtendInfos, "org_req_seq_id")
			delete(q.ExtendInfos, "org_hf_seq_id")
		},
		func(q *OnlinePaymentRefundRequest) {
			delete(q.ExtendInfos, "org_req_date")
			delete(q.ExtendInfos, "org_hf_seq_id")
		},
	} {
		q := onlineRefundFixture()
		mutate(&q)
		if r, err := (*Client)(nil).OnlinePaymentRefund(t.Context(), q); r != nil || !errors.Is(err, errOnlineRefund) {
			t.Fatal("invalid instruction reached transport")
		}
	}
	// 线上退款的特殊定位字段权限不应影响任意 BodyMap 或其他 BSPay 结构。
	if _, err := requestMap(map[string]any{"huifu_id": "M", "extend_infos": map[string]any{"org_req_date": "20261201"}}); err == nil {
		t.Fatal("untyped override allowed")
	}
}

func TestV2OnlinePaymentRefundQueryDetail(t *testing.T) {
	f := newResponseFixture(t)
	const query = `{"resp_code":"00000000","huifu_id":"SYSTEM","org_req_date":"20261202","org_req_seq_id":"REFUND","org_hf_seq_id":"RF","ord_amt":"1.20","trans_stat":"S"}`
	for _, tc := range []struct {
		old, replacement, hf string
		ok                   bool
	}{
		{"S", "S", "RF", true}, {`"S"`, `"P"`, "", true}, {`"S"`, `"F"`, "", true},
		{`"S"`, `"I"`, "", false}, {"1.20", "1.21", "", false}, {"1.20", "1.201", "", false},
		{"00000000", "00000100", "", false}, {"SYSTEM", "OTHER", "", false}, {"20261202", "20261201", "", false},
		{"REFUND", "PAY", "", false}, {"org_hf_seq_id", "hf_seq_id", "", false}, {"org_req_date", "req_date", "", false},
		{"RF", "OTHER", "RF", false}, {"RF", "bad id", "", false}, {"{", `{"trans_type":"QUICK_PAY",`, "", false},
		{"{", `{"currency":"USD",`, "", false}, {"{", `{"actual_ref_amt":"0.01",`, "", false},
	} {
		c := f.withGateway(t, "/v2/trade/onlinepayment/refund/query", strings.Replace(query, tc.old, tc.replacement, 1), func(fields map[string]any) {
			if len(fields) != 3 || fields["huifu_id"] != "SYSTEM" || fields["org_req_date"] != "20261202" || fields["org_req_seq_id"] != "REFUND" {
				t.Fatal("refund query selectors mixed")
			}
		})
		r, err := c.V2OnlinePaymentRefundQueryDetail(t.Context(), OnlineOrder{HuifuID: "SYSTEM", ReqDate: "20261202", ReqSeqID: "REFUND", HFSeqID: tc.hf, Amount: "1.20"})
		if (err == nil) != tc.ok || (r != nil) != tc.ok {
			t.Error("wrong query result", tc.old, err)
		}
	}
	if _, err := f.V2OnlinePaymentRefundQueryDetail(t.Context(), OnlineOrder{}); err == nil {
		t.Fatal("missing original")
	}
	for _, ext := range []map[string]any{nil, {"org_req_seq_id": "PAY", "org_hf_seq_id": "RF"}, {"other": "RF"}} {
		if _, err := f.OnlinePaymentRefundQuery(t.Context(), OnlinePaymentRefundQueryRequest{HuifuId: "SYSTEM", OrgReqDate: "20261202", ExtendInfos: ext}); err == nil {
			t.Fatal("bad selector")
		}
	}
	c := f.withGateway(t, OnlinePaymentRefundQueryPath, query, func(m map[string]any) {
		if m["org_hf_seq_id"] != "RF" || m["org_req_seq_id"] != nil {
			t.Fatal("wrong selector")
		}
	})
	if _, err := c.OnlinePaymentRefundQuery(t.Context(), OnlinePaymentRefundQueryRequest{HuifuId: "SYSTEM", OrgReqDate: "20261202", ExtendInfos: map[string]any{"org_hf_seq_id": "RF"}}); err != nil {
		t.Fatal(err)
	}
}

func TestCheckOnlineRefund(t *testing.T) {
	f := newResponseFixture(t)
	payment := OnlineOrder{HuifuID: "SYSTEM", ReqDate: "20261201", ReqSeqID: "PAY", HFSeqID: "TX", Amount: "10.00"}
	refund := OnlineOrder{HuifuID: "SYSTEM", ReqDate: "20261202", ReqSeqID: "REFUND", HFSeqID: "RF", Amount: "1.20"}
	for _, tc := range []struct {
		key   string
		value any
		ok    bool
	}{
		{"total_ref_amt", "8.00", true}, {"trans_stat", "F", true}, {"trans_stat", "P", false}, {"org_hf_seq_id", "WRONG", false},
		{"org_req_seq_id", "OTHER", false}, {"org_req_date", "20261202", false}, {"org_ord_amt", "1.20", false}, {"trans_type", "QUICK_RECHARGE", false},
		{"ord_amt", "10.00", false}, {"trans_amt", "1.20", false}, {"hf_seq_id", "TX", false}, {"resp_code", "00000100", false},
	} {
		d := map[string]any{"huifu_id": "SYSTEM", "req_date": refund.ReqDate, "req_seq_id": "REFUND", "hf_seq_id": "RF", "ord_amt": "1.20", "org_req_date": payment.ReqDate, "org_req_seq_id": "PAY", "org_ord_amt": "10.00", "trans_type": "TRANS_REFUND", "trans_stat": "S", "resp_code": "00000000"}
		d[tc.key] = tc.value
		raw, err := json.Marshal(d)
		if err != nil {
			t.Fatal(err)
		}
		form := url.Values{"sign": {f.sign(t, string(raw))}, "resp_data": {string(raw)}}
		n, err := f.VerifyFormCallback([]byte(form.Encode()))
		if err != nil {
			t.Fatal(err)
		}
		if (n.CheckOnlineRefund(payment, refund) == nil) != tc.ok || n.IsPaySuccess() || n.CheckPayment(ScanpayOrder(refund)) == nil {
			t.Error("wrong product or original", tc.key)
		}
	}
	for _, amount := range []string{"1.21", "12.00", "18446744073709551615.01", "1e2"} {
		payment.Amount = "1.20"
		refund.Amount = amount
		if !errors.Is((*AsyncNotify)(nil).CheckOnlineRefund(payment, refund), errOnlineRefund) {
			t.Error("excess refund")
		}
	}
}
