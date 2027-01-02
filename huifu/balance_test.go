package huifu

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

const currentBalance = `{"huifu_id":"SHOP","acct_id":"FUND","acct_type":"01","acct_stat":"N","balance_amt":"1.20","avl_bal":"1.10","frz_bal":"0.10","control_bal":"0.08"}`
const lastBalance = `{"huifu_id":"SHOP","acct_id":"CASH","acct_type":"02","acct_stat":"F","last_balance_amt":"0.09","last_avl_bal":"0.01","last_frz_bal":"0.08"}`

func signedBalanceData(t *testing.T, rows string) string {
	t.Helper()
	arr, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	return `{"resp_code":"00000000","req_date":"20261201","req_seq_id":"REQ","acctInfo_list":` + string(arr) + "}"
}

func TestV2AccountBalanceQuery(t *testing.T) {
	f := newResponseFixture(t)
	req := BalanceRequest{HuifuID: "SHOP", ReqDate: "20261201", ReqSeqID: "REQ", AcctDate: "20261130"}
	c := f.withGateway(t, "/v2/trade/acctpayment/balance/query", signedBalanceData(t, "["+currentBalance+","+lastBalance+"]"), func(m map[string]any) {
		if len(m) != 4 || m["req_date"] != "20261201" || m["req_seq_id"] != "REQ" || m["huifu_id"] != "SHOP" || m["acct_date"] != "20261130" {
			t.Fatal("bad balance request")
		}
	})
	r, err := c.V2AccountBalanceQuery(t.Context(), req)
	if err != nil || len(r.Accounts) != 2 || r.AcctDate != "" {
		t.Fatal("wrong account list", err)
	}
	a, b := r.Accounts[0], r.Accounts[1]
	if a.Last != nil || a.Current.Balance != "1.20" || a.Current.Available != "1.10" || a.Current.Frozen != "0.10" || a.ControlBalance != "0.08" ||
		b.Current != nil || b.Last.Available != "0.01" || b.AcctStat != "F" {
		t.Fatal("balance precision or time mixed")
	}
	base := signedBalanceData(t, "["+currentBalance+"]")
	for _, bad := range [][2]string{{"REQ", "OTHER"}, {"20261201", "20261202"}, {"00000000", "00000100"}, {"acctInfo_list", "acctinfo_list"}, {"{", `{"huifu_id":"OTHER",`}, {"{", `{"acct_date":"20261201",`}} {
		c = f.withGateway(t, V2AccountBalanceQueryPath, strings.Replace(base, bad[0], bad[1], 1), nil)
		if v, err := c.V2AccountBalanceQuery(t.Context(), req); v != nil || err == nil {
			t.Error("invalid balance evidence", bad[0])
		}
	}
	for _, edit := range []func(*BalanceRequest){
		func(r *BalanceRequest) { r.ReqDate = "20260229" }, func(r *BalanceRequest) { r.ReqSeqID = "R X" }, func(r *BalanceRequest) { r.AcctDate = "20261202" }, func(r *BalanceRequest) { r.HuifuID = "" },
	} {
		x := req
		edit(&x)
		if v, err := f.V2AccountBalanceQuery(t.Context(), x); v != nil || !errors.Is(err, errBalance) {
			t.Error("invalid query")
		}
	}
	c = f.withGateway(t, V2AccountBalanceQueryPath, strings.Replace(base, `"req_seq_id":"REQ",`, "", 1), func(m map[string]any) {
		if len(m) != 2 || m["req_seq_id"] != nil || m["acct_date"] != nil {
			t.Error("optional fields")
		}
	})
	if v, err := c.V2AccountBalanceQuery(t.Context(), BalanceRequest{HuifuID: "SHOP", ReqDate: "20261201"}); err != nil || v.ReqSeqID != "" {
		t.Error("optional number", err)
	}
}

func TestBalanceArrayBoundaries(t *testing.T) {
	for _, bad := range []string{"", "[]", "null", "[null]", "[1]", "[[]]", "[" + currentBalance + "," + currentBalance + "]", "[" + currentBalance + "," + strings.Replace(lastBalance, "SHOP", "OTHER", 1) + "]"} {
		if got, err := balanceRows(bad, "SHOP"); got != nil || err == nil {
			t.Error("ambiguous rows")
		}
	}
	for i, pair := range [][2]string{
		{"SHOP", "OTHER"}, {"FUND", ""}, {`"N"`, `"X"`}, {`"01"`, `"XX"`}, {"1.20", "1.21"}, {"1.10", "1.09"}, {"0.08", "0.11"},
		{`"1.10"`, "1.10"}, {`"0.10"`, "null"}, {"1.20", "1.2e0"}, {"1.20", "01.20"}, {"1.20", "1.200"},
		{"balance_amt", "Balance_Amt"}, {"{", `{"avl_bal":"1.10",`}, {"{", `{"last_avl_bal":"1.20",`},
	} {
		bad := strings.Replace(currentBalance, pair[0], pair[1], 1)
		if got, err := balanceRows("["+bad+"]", "SHOP"); got != nil || err == nil {
			t.Error("bad balance row", i)
		}
	}
	full := strings.Replace(currentBalance, "{", `{"last_avl_bal":"0.10","last_frz_bal":"0.20","last_balance_amt":"0.30",`, 1)
	if rows, err := balanceRows("["+full+"]", "SHOP"); err != nil || rows[0].Last.Balance != "0.30" {
		t.Error("both time periods", err)
	}
	if _, err := balanceRows("["+strings.Replace(full, "0.30", "0.31", 1)+"]", "SHOP"); err == nil {
		t.Error("yesterday inconsistent")
	}
	for _, bad := range []string{"", "0", "-.00", "0.000", "1.", "0.1", "+0.10", strings.Repeat("9", 14) + ".00"} {
		if _, ok := balanceCents(bad); ok {
			t.Error("invalid decimal")
		}
	}
	if n, ok := balanceCents("9999999999999.99"); !ok || n != 999_999_999_999_999 {
		t.Error("largest amount")
	}
}

func TestV2DMAmountQuery(t *testing.T) {
	f := newResponseFixture(t)
	const data = `{"resp_code":"00000000","huifu_id":"SHOP","acct_id":"ACCOUNT","dm_amt":"3.00"}`
	for _, tc := range []struct {
		key, value, acct string
		ok               bool
	}{
		{"", "", "", true}, {"", "", "ACCOUNT", true}, {"3.00", "0.00", "ACCOUNT", true}, {"3.00", "-0.01", "ACCOUNT", false}, {"3.00", "0.001", "ACCOUNT", false},
		{"ACCOUNT", "OTHER", "ACCOUNT", false}, {"SHOP", "OTHER", "ACCOUNT", false}, {"dm_amt", "balance_amt", "", false}, {"00000000", "00000100", "", false},
		{`"acct_id":"ACCOUNT",`, "", "ACCOUNT", false}, {`"acct_id":"ACCOUNT",`, "", "", true},
	} {
		c := f.withGateway(t, "/v2/trade/settlement/enchashment/dmamt/query", strings.Replace(data, tc.key, tc.value, 1), func(d map[string]any) {
			if d["huifu_id"] != "SHOP" || tc.acct != "" && d["acct_id"] != tc.acct || tc.acct == "" && len(d) != 1 {
				t.Error("wrong DM request")
			}
		})
		v, err := c.V2DMAmountQuery(t.Context(), "SHOP", tc.acct)
		if (err == nil) != tc.ok || (v != nil) != tc.ok {
			t.Error("wrong DM response", tc.key, err)
		}
	}
	if v, err := f.V2DMAmountQuery(t.Context(), "", ""); v != nil || err == nil {
		t.Error("empty merchant")
	}
}
