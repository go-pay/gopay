package gopaycli

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-pay/gopay/huifu"
)

func TestHuifuBalances(t *testing.T) {
	_, p := gatewayKeys(t, "HUIFU")
	file := filepath.Join(privateDir(t), "account.json")
	if err := os.WriteFile(file, []byte(`{"acct_id":"private-account"}`), 0600); err != nil {
		t.Fatal(err)
	}
	const batch = `[{"huifu_id":"STORE","acct_id":"MASKED","acct_type":"01","acct_stat":"F","balance_amt":"1.00","frz_bal":"0.90","avl_bal":"0.10","control_bal":"0.10"},{"huifu_id":"STORE","acct_id":"OTHER","acct_type":"02","last_balance_amt":"2.00","last_avl_bal":"2.00","last_frz_bal":"0.00"}]`
	signed := `{"req_date":"20261201","req_seq_id":"REQ","resp_code":"00000000","acctInfo_list":` + asJSON(t, batch) + "}"
	const dm = `{"huifu_id":"STORE","acct_id":"private-account","resp_code":"00000000","dm_amt":"1.20"}`
	const args = "balance-query --request-date 20261201 --request-no REQ --account-date 20261130"
	for _, tc := range []struct {
		cmd, payload string
		exit         int
	}{
		{args, signed, 0}, {args, strings.Replace(signed, "STORE", "OTHER", 1), 4},
		{"dm-amount-query", dm, 0}, {"dm-amount-query", strings.Replace(dm, "private-account", "OTHER", 1), 4},
	} {
		argv := hfTradeArgs(tc.cmd)
		isDM := tc.cmd == "dm-amount-query"
		if isDM {
			argv = append(argv, "--account-file", file)
		}
		v := online(t, argv, "", func(r *http.Request) *http.Response {
			var body struct{ Data map[string]string }
			if json.NewDecoder(r.Body).Decode(&body) != nil || body.Data["huifu_id"] != "STORE" {
				t.Fatal("wrong merchant")
			}
			if isDM {
				if r.URL.Path != huifu.V2DMAmountQueryPath || body.Data["acct_id"] != "private-account" || len(body.Data) != 2 {
					t.Error("bad DM request")
				}
			} else if r.URL.Path != huifu.V2AccountBalanceQueryPath || body.Data["acct_date"] != "20261130" || len(body.Data) != 4 {
				t.Error("bad balance request")
			}
			return reply(r, `{"sign":"`+sign256(t, p, tc.payload, base64.StdEncoding)+`","data":`+tc.payload+"}")
		}, tc.exit)
		if tc.exit != 0 {
			if v.Balance != nil || v.Accounts != nil || !v.Unknown {
				t.Error("wrong merchant or account admitted")
			}
			continue
		}
		if v.Outcome != "observed" || v.Accepted || strings.Contains(asJSON(t, v), "MASKED") {
			t.Error("unnecessary account data exposed")
		}
		if isDM {
			if v.Balance == nil || v.Balance.Type != "DM" || v.Balance.Amount != "1.20" || len(v.Balance.AccountFingerprint) != 12 {
				t.Error("wrong DM amount")
			}
		} else if len(v.Accounts) != 2 || v.Accounts[0].Available != "0.10" || v.Accounts[0].Status != "F" || v.Accounts[0].Controlled != "0.10" ||
			v.Accounts[1].PreviousAmount != "2.00" || v.Accounts[1].Amount != "" || v.Accounts[0].AccountFingerprint == v.Accounts[1].AccountFingerprint {
			t.Error("account values mixed")
		}
	}
	invoke(t, runner{}, hfTradeArgs("dm-amount-query --account-file -"), "", 2)
	invoke(t, runner{}, hfTradeArgs(strings.Replace(args, "20261130", "20261202", 1)), "", 2)
}
