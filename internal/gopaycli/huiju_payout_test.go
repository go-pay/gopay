package gopaycli

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLegacyPayoutCommands(t *testing.T) {
	t.Setenv("GOPAY_HUIJU_API_KEY", "fixture-secret")
	const q = "huiju legacy-payout-query --merchant-no M --order-no DEMOORDER001 --amount 1.20 --request-file -"
	const payload = `{"tradeMerchantNo":"T","receiverAccountNoEnc":"private-account","receiverNameEnc":"private-name"}`
	const row = `{"userNo":"M","tradeMerchantNo":"T","merchantOrderNo":"DEMOORDER001","status":205,"platformSerialNo":"PAY","receiverAccountNoEnc":"private-account","receiverNameEnc":"private-name","paidAmount":1.20,"fee":0.00}`
	const src = "205MTDEMOORDER001PAYprivate-accountprivate-name1.200.00"
	for _, tc := range []struct {
		wire, source, want string
		exit               int
	}{
		{row, src, "succeeded", 0},
		{strings.Replace(row, "205", "203", 1), strings.Replace(src, "205", "203", 1), "pending", 0},
		{strings.Replace(row, "205", "208", 1), strings.Replace(src, "205", "208", 1), "cancelled", 3},
		{strings.Replace(row, "205", "204", 1), strings.Replace(src, "205", "204", 1), "failed", 3},
		{strings.Replace(row, "1.20", "1.21", 1), strings.Replace(src, "1.20", "1.21", 1), "unknown", 4},
		{strings.Replace(row, "private-account", "OTHER", 1), strings.Replace(src, "private-account", "OTHER", 1), "unknown", 4},
		{`{"userNo":"M","merchantOrderNo":"DEMOORDER001","status":"214","errorCode":"300002014"}`, "214300002014MDEMOORDER001", "unknown", 4},
	} {
		res := online(t, strings.Fields(q), payload, func(r *http.Request) *http.Response {
			var bm map[string]string
			sum := md5.Sum([]byte("MDEMOORDER001fixture-secret"))
			if r.URL.String() != "https://www.joinpay.com/payment/pay/singlePayQuery" || json.NewDecoder(r.Body).Decode(&bm) != nil ||
				len(bm) != 3 || bm["merchantOrderNo"] != "DEMOORDER001" || !strings.EqualFold(bm["hmac"], hex.EncodeToString(sum[:])) {
				t.Fatal("wrong query or leaked receipt details")
			}
			return reply(r, `{"statusCode":2001,"message":"ok","data":`+joinReply(t, tc.wire, "2001ok"+tc.source)+"}")
		}, tc.exit)
		if res.Outcome != tc.want || res.Accepted || (res.Outcome == "succeeded" && res.Fee != "0.00") {
			t.Error("wrong legacy outcome", res.Outcome)
		}
	}
	file := filepath.Join(privateDir(t), "notice.json")
	if err := os.WriteFile(file, []byte(joinReply(t, row, src)), 0600); err != nil {
		t.Fatal(err)
	}
	args := append(strings.Fields(strings.Replace(q, "payout-query", "payout-notify", 1)), "--notify-file", file, "--transaction", "PAY")
	n := invoke(t, runner{}, args, payload, 0)
	if n.Outcome != "succeeded" || n.Sent || n.Mode != "verify" {
		t.Error("bad notification")
	}
	invoke(t, runner{}, args, strings.Replace(payload, "private-name", "OTHER", 1), 4)
	invoke(t, runner{}, strings.Fields(q+" --sign-type RSA"), payload, 2)
	invoke(t, runner{}, strings.Fields(strings.Replace(q, "DEMOORDER001", "SHORT", 1)), payload, 2)
}
