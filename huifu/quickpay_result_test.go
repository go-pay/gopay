package huifu

import (
	"net/url"
	"strings"
	"testing"
)

func TestQuickpaySMSAndPaymentNotifications(t *testing.T) {
	f := newResponseFixture(t)
	f.config.HuifuID = "SHOP"
	f.config.RsaMerchantPrivateKey = ""
	verifier, err := NewVerifier(f.config)
	if err != nil {
		t.Fatal(err)
	}
	order, _ := ValidateQuickpaySmsSend(quickpayFixture())
	payment := ScanpayOrder{HuifuID: "SHOP", ReqDate: order.ReqDate, ReqSeqID: order.ReqSeqID, Amount: order.Amount}
	const sms = `{"product_id":"PRODUCT","resp_code":"00000000","req_date":"20261201","req_seq_id":"REQ","hf_seq_id":"APPLY","huifu_id":"SHOP","user_huifu_id":"USER","trans_amt":"1.20","trans_type":"QUICK_PAY_APPLY","sms_send_stat":"S","order_type":"P"}`
	const paid = `{"resp_code":"00000000","req_date":"20261201","req_seq_id":"REQ","hf_seq_id":"PAY","huifu_id":"SHOP","user_huifu_id":"USER","trans_amt":"1.20","trans_type":"QUICK_PAY","order_type":"P","trans_stat":"S","notify_type":"2","acct_stat":"S"}`
	for _, tc := range []struct {
		raw          string
		smsOK, payOK bool
	}{
		{sms, true, false},
		{strings.Replace(sms, `"S"`, `"F"`, 1), true, false},
		{strings.Replace(sms, `"S"`, `"P"`, 1), false, false},
		{strings.Replace(sms, `"product_id":"PRODUCT",`, "", 1), false, false},
		{strings.Replace(sms, "{", `{"trans_stat":"S",`, 1), false, false},
		{strings.Replace(sms, "USER", "OTHER", 1), false, false},
		{strings.Replace(sms, "20261201", "20261202", 1), false, false},
		{paid, false, true},
		{strings.Replace(paid, `"trans_stat":"S"`, `"trans_stat":"F"`, 1), false, true},
		{strings.Replace(paid, `"acct_stat":"S"`, `"acct_stat":"P"`, 1), false, false},
		{strings.Replace(paid, `"PAY"`, `"OTHER"`, 1), false, false},
		{strings.Replace(paid, "1.20", "1.21", 1), false, false},
		{strings.Replace(paid, `"P"`, `"R"`, 1), false, false},
		{strings.Replace(paid, `"notify_type":"2"`, `"notify_type":"3"`, 1), false, false},
		{strings.Replace(paid, "{", `{"sms_send_stat":"S",`, 1), false, false},
		{strings.Replace(paid, "{", `{"card_bind_id":"OTHER",`, 1), false, false},
	} {
		fields := url.Values{"sign": {f.sign(t, tc.raw)}, "resp_data": {tc.raw}}
		n, err := verifier.VerifyFormCallback([]byte(fields.Encode()))
		if err != nil {
			t.Fatal("fixture signature", err)
		}
		if (n.CheckQuickpaySMS(order) == nil) != tc.smsOK || (n.CheckQuickpay(order, "PAY") == nil) != tc.payOK {
			t.Error("wrong notification classification")
		}
		if n.CheckPayment(payment) == nil {
			t.Error("accepted quickpay as scanpay")
		}
		if strings.Contains(tc.raw, "sms_send_stat") && n.IsPaySuccess() {
			t.Error("SMS marked paid")
		}
	}
	if (*AsyncNotify)(nil).CheckQuickpay(order, "") == nil || (*AsyncNotify)(nil).CheckQuickpaySMS(order) == nil {
		t.Error("nil notice accepted")
	}
}

func TestV2QuickpayQueryDetail(t *testing.T) {
	f := newResponseFixture(t)
	q := QuickpayQuery{HuifuID: "SHOP", ReqDate: "20261201", ReqSeqID: "REQ", Amount: "1.20", OrderType: "P"}
	for _, tc := range []struct {
		field, value, kind, tx string
		ok                     bool
	}{
		{"S", "S", "P", "PAY", true}, {"QUICK_PAY", "QUICK_RECHARGE", "R", "", true},
		{"QUICK_PAY", "QUICK_RECHARGE", "P", "", false}, {"QUICK_PAY", "ONLINE_PAY_B2C", "P", "", false},
		{`"S"`, `"P"`, "P", "", true}, {`"S"`, `"F"`, "P", "", true}, {`"S"`, `"I"`, "P", "", false},
		{"1.20", "1.19", "P", "", false}, {"20261201", "20261202", "P", "", false},
		{"REQ", "WRONG", "P", "", false}, {"org_req_seq_id", "req_seq_id", "P", "", false},
		{"SHOP", "OTHER", "P", "", false}, {"00000000", "00000100", "P", "", false},
		{`"org_hf_seq_id":"PAY",`, "", "P", "", false}, {"PAY", "OTHER", "P", "PAY", false},
		{"{", `{"ord_amt":"1.20",`, "P", "", false},
	} {
		c := f.withGateway(t, "/v2/trade/onlinepayment/query", strings.Replace(quickQueryData, tc.field, tc.value, 1), func(b map[string]any) {
			if len(b) != 4 || b["org_req_seq_id"] != "REQ" || b["org_req_date"] != "20261201" || b["pay_type"] != "QUICK_PAY" || b["huifu_id"] != "SHOP" {
				t.Error("wrong query fields")
			}
		})
		q.OrderType, q.HFSeqID = tc.kind, tc.tx
		got, err := c.V2QuickpayQueryDetail(t.Context(), q)
		if (err == nil) != tc.ok || (got != nil) != tc.ok {
			t.Error("wrong result", tc.field, tc.kind, err)
		}
	}
	if v, err := f.V2QuickpayQueryDetail(t.Context(), QuickpayQuery{}); v != nil || err == nil {
		t.Error("blank query")
	}
}
