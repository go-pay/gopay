package gopaycli

import (
	"encoding/base64"
	"net/http"
	"strings"
	"testing"
)

func TestYeePayBalanceCommands(t *testing.T) {
	_, platform := gatewayKeys(t, "YEEPAY")
	t.Setenv("GOPAY_YEEPAY_APP_KEY", "app")
	for _, tc := range []struct {
		cmd, route, data string
		exit             int
	}{
		{"account-balance-query", "balance/query", `{"returnCode":"UA00000","merchantNo":"M","accountNo":"private-account","balance":1.00,"accountStatus":"FROZEN_DEBIT"}`, 0},
		{"account-balance-query", "balance/query", `{"returnCode":"UA00000","merchantNo":"OTHER","balance":1.00,"accountStatus":"AVAILABLE"}`, 4},
		{"all-balances-query", "accountinfos/query", `{"returnCode":"UA00000","merchantNo":"M","initiateMerchantNo":"P","totalAccountBalance":"1.00","accountInfoList":[{"balance":1.00,"accountType":"FUND_ACCOUNT"},{"accountType":"FEE_ACCOUNT","accountStatus":"AVAILABLE","balance":0.00}]}`, 0},
		{"all-balances-query", "accountinfos/query", `{"returnCode":"UA00000","merchantNo":"M","accountInfoList":[{"accountType":"MARKET_ACCOUNT","balance":"0.01"}]}`, 0},
		{"all-balances-query", "accountinfos/query", `{"returnCode":"UA00000","merchantNo":"M","initiateMerchantNo":"OTHER","accountInfoList":[{"accountType":"FEE_ACCOUNT","balance":1.00}]}`, 4},
		{"account-book-query", "account-manage/account/query", `{"returnCode":"AM00000","merchantNo":"M","ypAccountBookNo":"private-account","accountBookType":"PERSON","merchantAccountBookName":"private-name","balance":"1.10","freezeBalance":0.10}`, 0},
		{"account-book-query", "account-manage/account/query", `{"returnCode":"AM00000","merchantNo":"M","ypAccountBookNo":"OTHER","accountBookType":"PERSON","balance":"1.10","freezeBalance":0.10}`, 4},
	} {
		t.Run(tc.cmd, func(t *testing.T) {
			args := strings.Fields("yeepay " + tc.cmd + " --merchant-no M --parent-merchant-no P")
			input := ""
			if tc.cmd == "account-book-query" {
				args = append(args, "--request-file", "-")
				input = `{"ypAccountBookNo":"private-account"}`
			}
			res := online(t, args, input, func(req *http.Request) *http.Response {
				if req.Method != "GET" || req.URL.Path != "/yop-center/rest/v1.0/account/"+tc.route || req.URL.Query().Get("merchantNo") != "M" {
					t.Fatal("wrong balance route")
				}
				if input != "" && (req.URL.Query().Get("parentMerchantNo") != "P" || req.URL.Query().Get("ypAccountBookNo") != "private-account") {
					t.Fatal("missing book merchant")
				}
				raw := `{"result":` + tc.data + "}"
				r := reply(req, raw)
				r.Header.Set("X-Yop-Sign", sign256(t, platform, raw, base64.RawURLEncoding))
				return r
			}, tc.exit)
			if res.Accepted || res.Action != query || res.Reference != "" || res.Unknown != (tc.exit != 0) {
				t.Fatal("unexpected balance classification")
			}
			if tc.exit != 0 {
				if res.Accounts != nil || res.Balance != nil {
					t.Fatal("exposed untrusted balance")
				}
				return
			}
			if res.Outcome != "observed" {
				t.Fatal("balance used as transaction status")
			}
			switch tc.cmd {
			case "account-balance-query":
				if res.Balance == nil || res.Balance.Amount != "1.00" || res.Balance.Status != "FROZEN_DEBIT" || res.Balance.Available != "" {
					t.Error("frozen account is not available funds")
				}
			case "account-book-query":
				if res.Balance == nil || res.Balance.Unit != "yuan" || res.Balance.Available != "1.10" || res.Balance.Frozen != "0.10" || res.ReturnCode != "AM00000" {
					t.Error("wrong book balance")
				}
			case "all-balances-query":
				if strings.Contains(tc.data, "totalAccountBalance") {
					if res.Balance == nil || res.Balance.Total != "1.00" || len(res.Accounts) != 2 || res.Accounts[0].Status != "" || res.Accounts[1].Amount != "0.00" {
						t.Error("wrong account summary")
					}
				} else if res.Balance != nil || len(res.Accounts) != 1 {
					t.Error("made up missing total")
				}
			}
		})
	}
	args := strings.Fields("yeepay account-book-query --merchant-no M --request-file -")
	for _, body := range []string{`{"ypAccountBookNo":"A B"}`, `{"bookNo":"A"}`, `{"ypAccountBookNo":"B","merchantNo":"M"}`} {
		invoke(t, runner{}, args, body, 2)
	}
}
