package gopaycli

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/go-pay/gopay/shouxinyi"
	"github.com/go-pay/gopay/shouxinyi/utils"
)

func TestShouxinyiBalances(t *testing.T) {
	m, p := gatewayKeys(t, "SHOUXINYI")
	const when = "2026-11-05 16:02:03"
	for _, tc := range []struct {
		cmd, endpoint string
		data          map[string]any
		src           string
		want          balanceEvidence
		exit          int
	}{
		{"balance-query --account-type fundAccount --request-id R", shouxinyi.BalanceQuery,
			map[string]any{"merchantId": "M", "dateTime": when, "accountList": []map[string]any{{"balance": 150, "currency": "CNY", "transitFund": 2, "availableBalance": 148}}, "status": "SUCCESS"},
			"148#150#CNY#2#" + when + "#M#SUCCESS#", balanceEvidence{Currency: "CNY", Time: when, Unit: "fen", Amount: "150", Available: "148", Frozen: "2"}, 0},
		{"balance-snapshot --snapshot-date 2020-01-02 --currency JPY", shouxinyi.AccountSnapshotQuery,
			map[string]any{"merchantId": "M", "responseTime": when, "snapshotDate": "2020-01-02", "queryAccountType": "allAccount", "currency": "JPY", "snapshotBalance": 9, "queryStatus": "SUCCESS"},
			"JPY#M#allAccount#SUCCESS#" + when + "#9#2020-01-02#", balanceEvidence{Type: "allAccount", Currency: "JPY", Time: when, Unit: "yen", Amount: "9"}, 0},
		{"transfer-balance-query --request-id R", shouxinyi.TransferBalanceQuery,
			map[string]any{"merchantId": "M", "requestId": "R", "dateTime": when, "availableTransferBalance": "0", "status": "SUCCESS"},
			"0#" + when + "#M#R#SUCCESS#", balanceEvidence{Currency: "CNY", Time: when, Unit: "fen", Available: "0"}, 0},
		{"transfer-balance-query --request-id R", shouxinyi.TransferBalanceQuery,
			map[string]any{"merchantId": "M", "requestId": "R", "dateTime": when, "accountList": "100", "status": "SUCCESS"},
			"100#" + when + "#M#R#SUCCESS#", balanceEvidence{}, 4},
	} {
		t.Run(tc.cmd, func(t *testing.T) {
			data, key := payEaseEnvelope(t, m, p, tc.data, tc.src)
			args := strings.Fields("shouxinyi " + tc.cmd + " --merchant-id M")
			v := online(t, args, "", func(r *http.Request) *http.Response {
				if r.URL.String() != shouxinyi.BaseUrl+tc.endpoint || r.Method != "POST" {
					t.Fatal("wrong balance path")
				}
				payload, e1 := io.ReadAll(r.Body)
				session, e2 := utils.PrivateDecrypt(r.Header.Get("encryptKey"), p)
				plain, e3 := utils.AesECBDecrypt(string(payload), session)
				var values map[string]string
				if e1 != nil || e2 != nil || e3 != nil || json.Unmarshal([]byte(plain), &values) != nil || values["merchantId"] != "M" || values["hmac"] == "" {
					t.Fatal("invalid balance envelope")
				}
				switch tc.endpoint {
				case shouxinyi.BalanceQuery:
					if _, err := time.Parse(time.DateTime, values["dateTime"]); err != nil || values["accountType"] != "fundAccount" || values["currency"] != "CNY" || values["requestId"] != "R" {
						t.Error("wrong balance fields")
					}
				case shouxinyi.AccountSnapshotQuery:
					if _, err := time.Parse(time.DateTime, values["requestTime"]); err != nil || values["snapshotDate"] != "2020-01-02" || values["currency"] != "JPY" || values["queryAccountType"] != "allAccount" || r.Header.Get("requestId") != "" || strings.Contains(plain, "requestId") {
						t.Error("unexpected snapshot fields")
					}
				case shouxinyi.TransferBalanceQuery:
					if values["requestId"] != "R" || len(values) != 4 {
						t.Error("unexpected payout fields")
					}
				}
				res := reply(r, data)
				res.Header.Set("encryptKey", key)
				return res
			}, tc.exit)
			if v.Accepted || v.Action != query || v.Unknown != (tc.exit != 0) {
				t.Error("unexpected transaction result")
			}
			if tc.exit == 0 {
				if v.Outcome != "observed" || v.Balance == nil || *v.Balance != tc.want {
					t.Error("balance or fields changed")
				}
			} else if v.Balance != nil {
				t.Error("untrusted amount shown")
			}
		})
	}
	for _, cmd := range []string{"balance-query --account-type other", "balance-query --currency ABC", "balance-query --amount-fen 1", "balance-snapshot --snapshot-date 9999-01-01", "balance-snapshot --snapshot-date 2026-02-30", "transfer-balance-query --currency CNY", "transfer-balance-query --request-id R --confirm LIVE"} {
		invoke(t, runner{}, strings.Fields("shouxinyi "+cmd+" --merchant-id M"), "", 2)
	}
}
