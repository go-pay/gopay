package huifu

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func cashRequest() EncashmentRequest {
	return EncashmentRequest{HuifuID: "SYSTEM", ReqDate: "20261201", ReqSeqID: "REQ", CashAmount: "1.20", IntoAcctDateType: "D0", TokenNo: "private-card",
		AcctID: "ACCT", EnchashmentChannel: "10", FeeType: "2", Remark: "提现", NotifyURL: "https://shop.invalid/withdraw"}
}

const settlementAck = `{"req_date":"20261201","req_seq_id":"REQ","resp_code":"00000000","trans_stat":"P","hf_seq_id":"HF"}`

func TestEncashment(t *testing.T) {
	f := newResponseFixture(t)
	req := cashRequest()
	raw, err := json.Marshal(req)
	if err != nil || strings.Contains(string(raw), req.TokenNo) {
		t.Fatal("token exposed")
	}
	for _, timing := range []string{"D0", "T1", "D1", "DM"} {
		req.IntoAcctDateType = timing
		c := f.withGateway(t, "/v2/trade/settlement/encashment", settlementAck, func(d map[string]any) {
			if len(d) != 11 || d["into_acct_date_type"] != timing || d["cash_amt"] != "1.20" || d["token_no"] != "private-card" ||
				d["acct_id"] != "ACCT" || d["enchashment_channel"] != "10" || d["fee_type"] != "2" || d["huifu_id"] != "SYSTEM" {
				t.Fatal("wrong encashment request")
			}
		})
		v, err := c.V2SettlementEncashment(t.Context(), req)
		if err != nil || v.HFSeqID != "HF" || v.TransStat != "P" || v.HuifuID != "" || v.AcctID != "" {
			t.Fatal("missing acknowledgement", err)
		}
	}
	req.AcctID, req.EnchashmentChannel, req.FeeType, req.Remark, req.NotifyURL = "", "", "", "", ""
	r, err := f.BuildEncashmentRequest(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	var bm struct{ Data map[string]string }
	if json.NewDecoder(r.Body).Decode(&bm) != nil || len(bm.Data) != 6 || bm.Data["cash_amt"] != "1.20" {
		t.Error("optional fields were sent")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := f.V2SettlementEncashment(ctx, req); !errors.Is(err, context.Canceled) {
		t.Error("cancel not preserved")
	}
}

func TestSettlementAcknowledgements(t *testing.T) {
	f := newResponseFixture(t)
	cfg := f.config
	cfg.RsaMerchantPrivateKey = ""
	verify, err := NewVerifier(cfg)
	if err != nil {
		t.Fatal(err)
	}
	orig := cashRequest().Original()
	for _, tc := range []struct {
		old, value string
		ok         bool
	}{
		{"", "", true}, {`"P"`, `"S"`, true}, {`"P"`, `"F"`, true}, {`"P"`, `"Y"`, false},
		{"REQ", "OTHER", false}, {"20261201", "20261203", false}, {"00000000", "00000100", false},
		{`"hf_seq_id":"HF"`, `"huifu_id":"SYSTEM"`, true}, {`"hf_seq_id":"HF"`, `"unknown":"x"`, false},
		{"trans_stat", "trans_status", false}, {"{", `{"huifu_id":"OTHER",`, false}, {"{", `{"re_exchange":"Y",`, false},
		{"{", `{"cash_amt":"1.21",`, false}, {"{", `{"cash_amt":"1.20",`, true}, {"{", `{"acct_id":"OTHER",`, false},
		{"{", `{"trans_type":"TSENCHASHMENT",`, false}, {"{", `{"trans_amt":"1.20",`, false},
		{`"HF"`, "null", false}, {"{", `{"org_req_seq_id":"REQ",`, false},
	} {
		data := strings.Replace(settlementAck, tc.old, tc.value, 1)
		v, err := verify.VerifySettlementAcknowledgement(f.reply(t, data), orig)
		if (err == nil) != tc.ok || (v != nil) != tc.ok {
			t.Error("wrong receipt", tc.old, tc.value, err)
		}
	}
	orig.HFSeqID = "OTHER"
	if _, err := verify.VerifySettlementAcknowledgement(f.reply(t, settlementAck), orig); err == nil {
		t.Error("different platform number")
	}
	orig.HFSeqID = ""
	if _, err := verify.VerifySettlementAcknowledgement([]byte(`{"data":`+settlementAck+"}"), orig); err == nil {
		t.Error("unsigned receipt")
	}
}

func TestEncashmentPreflight(t *testing.T) {
	f := newResponseFixture(t)
	for i, edit := range []func(*EncashmentRequest){
		func(v *EncashmentRequest) { v.TokenNo = "" }, func(v *EncashmentRequest) { v.TokenNo = strings.Repeat("1", 21) },
		func(v *EncashmentRequest) { v.IntoAcctDateType = "T0" }, func(v *EncashmentRequest) { v.CashAmount = "0.00" },
		func(v *EncashmentRequest) { v.FeeType = "3" }, func(v *EncashmentRequest) { v.EnchashmentChannel = "00" },
		func(v *EncashmentRequest) { v.EnchashmentChannel = "99" }, func(v *EncashmentRequest) { v.NotifyURL = "http://notify.invalid" },
		func(v *EncashmentRequest) { v.Remark = strings.Repeat("字", 101) }, func(v *EncashmentRequest) { v.ReqDate = "20260229" },
	} {
		req := cashRequest()
		edit(&req)
		if req.Validate() == nil {
			t.Error("bad encashment", i)
		}
		if _, err := f.BuildEncashmentRequest(t.Context(), req); err == nil {
			t.Error("built invalid request", i)
		}
	}
	req := cashRequest()
	req.HuifuID = "OTHER"
	if _, err := f.BuildEncashmentRequest(t.Context(), req); !errors.Is(err, ErrIdentity) {
		t.Error("wrong merchant signed")
	}
	if _, err := f.V2SettlementEncashment(t.Context(), req); !errors.Is(err, ErrIdentity) {
		t.Error("wrong merchant sent")
	}
}
