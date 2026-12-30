package gopaycli

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
)

func TestHuijuBalanceQueries(t *testing.T) {
	t.Setenv("GOPAY_HUIJU_API_KEY", "fixture-secret")
	for _, tc := range []struct {
		command, product, route, body, source string
		want                                  balanceEvidence
	}{
		{"account-balance-query", "settlement", "accountBalanceQuery",
			`{"userNo":"M","userName":"private-name","currency":201,"useAbleSettAmount":10.00,"availableSettAmountFrozen":"0.10"}`,
			"10.000.10", balanceEvidence{Currency: "CNY", Available: "10.00", Frozen: "0.10"}},
		{"advance-balance-query", "advance", "advanceAccountBalanceResultQuery",
			`{"userNo":"M","userName":"private-name","currency":"201","useAbleAdvanceAmount":9.50,"currentAdvanceAmount":0,"usedAdvanceAmount":"0.00","advanceFrozenAmount":2.0}`,
			"9.5000.002.0", balanceEvidence{Currency: "CNY", Available: "9.50", Frozen: "2.0", Current: "0", Used: "0.00"}},
	} {
		args := strings.Fields("huiju " + tc.command + " --merchant-no M")
		data := joinReply(t, tc.body, "2001okMprivate-name201"+tc.source)
		if tc.product == "advance" {
			data = asJSON(t, data)
		}
		for _, bad := range []bool{false, true} {
			wire := `{"statusCode":2001,"message":"ok","data":` + data + "}"
			exit := 0
			if bad {
				wire = strings.Replace(wire, "2001", "2002", 1)
				exit = 4
			}
			res := online(t, args, "", func(r *http.Request) *http.Response {
				var body map[string]string
				sum := md5.Sum([]byte("Mfixture-secret"))
				if r.URL.String() != "https://www.joinpay.com/payment/pay/"+tc.route || r.Method != "POST" ||
					json.NewDecoder(r.Body).Decode(&body) != nil || len(body) != 2 || body["userNo"] != "M" || body["hmac"] != strings.ToUpper(hex.EncodeToString(sum[:])) {
					t.Fatal("wrong balance request")
				}
				return reply(r, wire)
			}, exit)
			if res.Accepted || res.Product != tc.product || res.Reference != "" || res.Action != query || res.Unknown != bad {
				t.Fatal("wrong balance classification")
			}
			if bad {
				if res.Balance != nil {
					t.Fatal("unverified balance exposed")
				}
			} else if res.Outcome != "observed" || res.ReturnCode != "2001" || res.Balance == nil || *res.Balance != tc.want {
				t.Fatal("balance fields differ")
			}
		}
		for _, flags := range []string{"--sign-type RSA", "--merchant-private-key-file key", "--amount 1.00", "--confirm LIVE", "--issue"} {
			invoke(t, runner{}, append(slices.Clone(args), strings.Fields(flags)...), "", 2)
		}
	}
	for _, h := range loadUsage(t, "huiju") {
		if strings.HasSuffix(h.Command, "-balance-query") && !slices.Equal(h.CredentialEnv, []string{"GOPAY_HUIJU_API_KEY"}) {
			t.Fatal("incorrect balance credentials")
		}
	}
}
