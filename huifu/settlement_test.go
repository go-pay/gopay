package huifu

import (
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"testing"
)

const settlementData = `{"resp_code":"00000000","org_req_date":"20261201","org_req_seq_id":"REQ","org_hf_seq_id":"HF","cash_amt":"1.20","fee_amt":"0.01","trans_status":"S"}`
const settlementNotice = `{"sub_resp_code":"00000000","req_date":"20261201","req_seq_id":"REQ","hf_seq_id":"HF","cash_amt":"1.20","fee_amt":"0.01","msg_type":"01","acct_status":"S","channel_status":"S","trans_status":"S"}`

func sampleSettlement() SettlementOrder {
	return SettlementOrder{Kind: SettlementSurrogate, HuifuID: "SYSTEM", ReqDate: "20261201", ReqSeqID: "REQ", HFSeqID: "HF", CashAmount: "1.20"}
}

func TestV2SettlementOrder(t *testing.T) {
	f := newResponseFixture(t)
	for i, tc := range []struct {
		replace, with                string
		known, ok, success, returned bool
	}{
		{"", "", true, true, true, false},
		{"", "", false, false, false, false},
		{"{", `{"huifu_id":"SYSTEM",`, false, true, true, false},
		{"{", `{"huifu_id":"OTHER",`, true, false, false, false},
		{"REQ", "OTHER", true, false, false, false},
		{"20261201", "20261202", true, false, false, false},
		{"HF", "OTHER", true, false, false, false},
		{"1.20", "1.19", true, false, false, false},
		{"1.20", "1.200", true, false, false, false},
		{"0.01", "-1.00", true, false, false, false},
		{"00000000", "00000100", true, false, false, false},
		{"org_req_seq_id", "req_seq_id", true, false, false, false},
		{"trans_status", "trans_stat", true, false, false, false},
		{`"S"`, `"P"`, true, true, false, false},
		{`"S"`, `"F"`, true, true, false, false},
		{`"S"`, `"B"`, true, false, false, false},
		{"{", `{"re_exchange":"Y",`, true, true, false, true},
		{"{", `{"re_exchange":"N",`, true, false, false, false},
		{"{", `{"re_exchange":null,`, true, false, false, false},
		{"{", `{"sub_resp_code":"00000000",`, true, false, false, false},
		{"{", `{"trans_type":"ENCHASHMENT",`, true, false, false, false},
		{"{", `{"trans_amt":"1.20",`, true, false, false, false},
		{"{", `{"cash_amt":"1.20",`, true, false, false, false},
		{`"org_hf_seq_id":"HF",`, `"huifu_id":"SYSTEM",`, false, false, false, false},
	} {
		data := strings.Replace(settlementData, tc.replace, tc.with, 1)
		c := f.withGateway(t, "/v2/trade/settlement/query", data, func(d map[string]any) {
			if len(d) != 3 || d["org_req_seq_id"] != "REQ" || d["org_req_date"] != "20261201" || d["huifu_id"] != "SYSTEM" {
				t.Error("incorrect original request")
			}
		})
		orig := sampleSettlement()
		if !tc.known {
			orig.HFSeqID = ""
		}
		res, err := c.V2SettlementQuery(t.Context(), orig)
		if (res != nil) != tc.ok || (err == nil) != tc.ok || res.IsReversed() != tc.returned || res.IsSuccess() != tc.success {
			t.Errorf("wrong result %d: %v", i, err)
		}
		if i == 0 && res != nil && (res.HuifuID != "" || res.FeeAmount != "0.01" || res.CashAmount != "1.20") {
			t.Error("missing field substituted")
		}
	}
	for _, change := range []func(*SettlementOrder){
		func(v *SettlementOrder) { v.ReqDate = "bad" }, func(v *SettlementOrder) { v.ReqSeqID = "X Y" }, func(v *SettlementOrder) { v.AcctID = "ACCT" },
		func(v *SettlementOrder) { v.Kind = "UNKNOWN" }, func(v *SettlementOrder) { v.HFSeqID = " " }, func(v *SettlementOrder) { v.CashAmount = "0.00" },
	} {
		v := sampleSettlement()
		change(&v)
		if _, err := f.V2SettlementQuery(t.Context(), v); !errors.Is(err, errSettlement) {
			t.Error("invalid original accepted")
		}
	}
	orig := sampleSettlement()
	orig.HuifuID = "OTHER"
	if _, err := f.V2SettlementQuery(t.Context(), orig); !errors.Is(err, ErrIdentity) {
		t.Error("different merchant reached query")
	}
}

func TestSettlementNotifications(t *testing.T) {
	f := newResponseFixture(t)
	cfg := f.config
	cfg.RsaMerchantPrivateKey = ""
	v, err := NewVerifier(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for i, tc := range []struct {
		replace, with                        string
		encash, known, ok, success, returned bool
	}{
		{"", "", false, true, true, true, false},
		{"", "", false, false, false, false, false},
		{"{", `{"huifu_id":"SYSTEM","trans_type":"ENCHASHMENT","acct_id":"A",`, true, false, true, true, false},
		{"{", `{"huifu_id":"SYSTEM","trans_type":"TSENCHASHMENT",`, true, true, false, false, false},
		{"{", `{"huifu_id":"SYSTEM","trans_type":"ENCHASHMENT",`, false, true, false, false, false},
		{"{", `{"acct_id":"B",`, true, true, false, false, false},
		{"{", `{"huifu_id":"OTHER",`, false, true, false, false, false},
		{"{", `{"re_exchange":"Y",`, true, true, true, false, true},
		{"{", `{"Re_Exchange":"Y",`, true, true, false, false, false},
		{"{", `{"trans_stat":"S",`, false, true, false, false, false},
		{"{", `{"org_req_seq_id":"REQ",`, false, true, false, false, false},
		{`"acct_status":"S"`, `"acct_status":"B"`, false, true, true, false, false},
		{`"channel_status":"S"`, `"channel_status":"F"`, false, true, true, false, false},
		{`"channel_status":"S"`, `"channel_status":"X"`, false, true, false, false, false},
		{`"msg_type":"01"`, `"msg_type":"03"`, false, true, false, false, false},
		{"sub_resp_code", "resp_code", false, true, false, false, false},
		{"00000000", "99999999", false, true, false, false, false},
		{"1.20", "1.21", false, true, false, false, false},
		{"HF", "OTHER", false, true, false, false, false},
		{"REQ", "OTHER", false, true, false, false, false},
		{`"fee_amt":"0.01",`, "", false, true, false, false, false},
		{`"fee_amt":"0.01"`, `"fee_amt":null`, false, true, false, false, false},
	} {
		orig := sampleSettlement()
		if tc.encash {
			orig.Kind = SettlementEncashment
			orig.AcctID = "A"
		}
		if !tc.known {
			orig.HFSeqID = ""
		}
		raw := strings.Replace(settlementNotice, tc.replace, tc.with, 1)
		sign := f.sign(t, raw)
		body, _ := json.Marshal(map[string]string{"resp_data": raw, "resp_code": "external", "sign": sign})
		form := url.Values{"resp_data": {raw}, "sign": {sign}}.Encode()
		n, err := v.VerifySettlementNotify(body, orig)
		if (err == nil) != tc.ok || (n != nil) != tc.ok || n.IsSuccess() != tc.success || n.IsReversed() != tc.returned {
			t.Error("misclassified JSON", i, err)
		}
		n, err = v.VerifySettlementFormNotify([]byte(form), orig)
		if (err == nil) != tc.ok || (n != nil) != tc.ok || n.IsSuccess() != tc.success || n.IsReversed() != tc.returned {
			t.Error("misclassified form", i, err)
		}
		if i == 0 {
			if n, err := v.VerifyCallback(body); err == nil || n != nil {
				t.Error("generic callback relaxed merchant binding")
			}
			if n, err := v.VerifySettlementNotify([]byte(strings.Replace(string(body), "1.20", "1.21", 1)), orig); err == nil || n != nil {
				t.Error("tamper")
			}
			if n, err := v.VerifySettlementFormNotify([]byte(form+"&sign=x"), orig); err == nil || n != nil {
				t.Error("duplicate form")
			}
		}
	}
}
