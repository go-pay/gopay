package gopaycli

import (
	"bytes"
	"crypto/aes"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestYeePayGateway(t *testing.T) {
	_, platform := gatewayKeys(t, "YEEPAY")
	t.Setenv("GOPAY_YEEPAY_APP_KEY", "app")
	for _, tc := range []struct {
		cmd, path, data, outcome string
		exit                     int
	}{
		{"cashier-order --goods-name demo --notify-url https://notify.invalid", "cashier/unified/order", `{"code":"00000","cashierUrl":"https://cash.yeepay.com/cashier/uc?token=private-token","uniqueOrderNo":"Y"}`, "accepted", 0},
		{"aggregate-prepay --goods-name demo --notify-url https://notify.invalid --request-file -", "aggpay/pre-pay", `{"code":"00000","orderId":"O","uniqueOrderNo":"Y","prePayTn":"private-token"}`, "accepted", 0},
		{"payout-submit", "account/pay/order", `{"returnCode":"UA00000","requestNo":"R","orderNo":"Y","status":"REQUEST_ACCEPT"}`, "accepted", 0},
		{"payout-query --request-no R", "account/pay/system/query", `{"returnCode":"UA00000","requestNo":"R","orderNo":"Y","merchantNo":"M","status":"SUCCESS","isReversed":true,"orderAmount":"1.00"}`, "reversed", 3},
		{"order-query --transaction Y", "trade/order/query", `{"code":"OPR00000","status":"SUCCESS","merchantNo":"M","orderId":"O","orderAmount":1.00,"uniqueOrderNo":"Y"}`, "succeeded", 0},
		{"order-query", "trade/order/query", `{"code":"OPR00000","status":"SUCCESS","merchantNo":"M","orderId":"O","orderAmount":10.00,"uniqueOrderNo":"Y"}`, "unknown", 4},
		{"refund-submit --refund-no R", "trade/refund", `{"code":"OPR00000","status":"SUCCESS","merchantNo":"M","orderId":"O","refundRequestId":"R","refundAmount":1.00,"uniqueRefundNo":"Y"}`, "accepted", 0},
		{"refund-query --refund-no R --transaction Y --refund-transaction RF", "trade/refund/query", `{"code":"OPR00000","status":"SUSPEND","merchantNo":"M","orderId":"O","refundRequestId":"R","refundAmount":1.00,"uniqueOrderNo":"Y","uniqueRefundNo":"RF"}`, "suspended", 3},
		{"refund-query --refund-no R --transaction Y --refund-transaction OTHER", "trade/refund/query", `{"code":"OPR00000","status":"SUCCESS","merchantNo":"M","orderId":"O","refundRequestId":"R","refundAmount":1.00,"uniqueOrderNo":"Y","uniqueRefundNo":"RF"}`, "unknown", 4},
		{"refund-query --refund-no R", "trade/refund/query", `{"code":"OPR00000","status":"PROCESSING","merchantNo":"M","orderId":"O","refundRequestId":"R","refundAmount":1.00,"uniqueRefundNo":"Y"}`, "pending", 0},
	} {
		t.Run(tc.cmd, func(t *testing.T) {
			args := strings.Fields("yeepay " + tc.cmd + " --merchant-no M --amount 1.00")
			if !strings.HasPrefix(tc.cmd, "payout") {
				args = append(args, "--order-no", "O")
			}
			var input, launch string
			switch args[1] {
			case "payout-submit":
				args = payoutArgs()
				input = payoutBody
			case "aggregate-prepay":
				input = `{"userIp":"192.0.2.1","channel":"ALIPAY","payWay":"USER_SCAN","scene":"OFFLINE"}`
			case "cashier-order":
				launch = filepath.Join(privateDir(t), "launch.json")
				args = append(args, "--launch-file", launch)
			}
			res := online(t, args, input, func(req *http.Request) *http.Response {
				if req.URL.Host != "openapi.yeepay.com" || req.URL.Path != "/yop-center/rest/v1.0/"+tc.path || req.Header.Get("Authorization") == "" || req.ParseForm() != nil || req.Form.Get("merchantNo") != "M" {
					t.Fatal("YOP request mismatch")
				}
				if args[1] == "payout-submit" && req.Form.Get("receiverAccountNo") != "private-account" {
					t.Error("recipient lost")
				}
				body := `{"state":"SUCCESS","result":` + tc.data + `}`
				r := reply(req, body)
				r.Header.Set("X-Yop-Sign", sign256(t, platform, body, base64.RawURLEncoding))
				return r
			}, tc.exit)
			if res.Outcome != tc.outcome || res.IsReversed != (tc.outcome == "reversed") {
				t.Error("wrong outcome", res.Outcome)
			}
			if launch != "" {
				raw, err := os.ReadFile(launch)
				if err != nil || !res.LaunchSaved || !bytes.Contains(raw, []byte("private-token")) {
					t.Fatal("no launch material")
				}
				invoke(t, runner{}, args, input, 2)
			}
		})
	}
}

func TestYeePayNotificationCommands(t *testing.T) {
	merchant, platform := gatewayKeys(t, "YEEPAY")
	t.Setenv("GOPAY_YEEPAY_APP_KEY", "app")
	for _, tc := range []struct{ cmd, raw string }{
		{"recharge-notify --request-no R --pay-type B2C --account-type MARKET_ACCOUNT", `{"merchantNo":"M","requestNo":"R","orderNo":"Y","amount":"1.00","fee":"0.10","status":"SUCCESS","payType":"B2C","accountType":"MARKET_ACCOUNT","payerAccountNo":"private-account","payerAccountName":"private-name"}`},
		{"order-notify --order-no O", `{"merchantNo":"M","parentMerchantNo":"M","orderId":"O","uniqueOrderNo":"Y","orderAmount":"1.00","payAmount":"0.90","status":"SUCCESS"}`},
		{"refund-notify --order-no O --refund-no R", `{"merchantNo":"M","parentMerchantNo":"M","orderId":"O","uniqueOrderNo":"Y","refundRequestId":"R","uniqueRefundNo":"RF","refundAmount":"1.00","status":"SUCCESS"}`},
		{"payout-notify --request-no R", `{"merchantNo":"M","requestNo":"R","orderNo":"Y","orderAmount":"1.00","status":"SUCCESS","isReversed":false}`},
	} {
		enc := base64.RawURLEncoding
		key := make([]byte, 16)
		if _, err := rand.Read(key); err != nil {
			t.Fatal(err)
		}
		block, err := aes.NewCipher(key)
		if err != nil {
			t.Fatal(err)
		}
		msg := []byte(tc.raw + "$" + sign256(t, platform, tc.raw, enc))
		pad := 16 - len(msg)%16
		msg = append(msg, bytes.Repeat([]byte{byte(pad)}, pad)...)
		for i := 0; i < len(msg); i += 16 {
			block.Encrypt(msg[i:], msg[i:])
		}
		sec, err := rsa.EncryptPKCS1v15(rand.Reader, &merchant.PublicKey, key)
		if err != nil {
			t.Fatal(err)
		}
		wire := url.Values{"customerIdentification": {"app"}, "response": {enc.EncodeToString(sec) + "$" + enc.EncodeToString(msg) + "$AES$SHA256"}}.Encode()
		args := strings.Fields("yeepay " + tc.cmd + " --merchant-no M --request-file - --amount 1.00")
		if res := invoke(t, runner{}, args, wire, 0); res.Outcome != "succeeded" || res.Sent || res.Mode != "verify" {
			t.Error("invalid callback result")
		}
		if strings.HasPrefix(tc.cmd, "recharge-notify") {
			invoke(t, runner{}, append(args, "--transaction", "Y"), wire, 0)
			invoke(t, runner{}, append(args, "--transaction", "OTHER"), wire, 4)
			bad := strings.Replace(strings.Join(args, " "), "MARKET_ACCOUNT", "FUND_ACCOUNT", 1)
			invoke(t, runner{}, strings.Fields(bad), wire, 4)
		}
		if strings.HasPrefix(tc.cmd, "refund-notify") {
			invoke(t, runner{}, append(args, "--transaction", "Y", "--refund-transaction", "RF"), wire, 0)
			invoke(t, runner{}, append(args, "--transaction", "Y", "--refund-transaction", "OTHER"), wire, 4)
			invoke(t, runner{}, append(args, "--transaction", "OTHER", "--refund-transaction", "RF"), wire, 4)
		}
		args[len(args)-1] = "1.01"
		invoke(t, runner{}, args, wire, 4)
	}
}

func TestYeeRefundOriginalAmount(t *testing.T) {
	const cmd = "yeepay refund-submit --merchant-no M --order-no O --refund-no R --amount 0.01 "
	for _, tail := range []string{"--original-amount 1.00 --refunded-amount 1.00", "--refunded-amount 0.99", "--original-amount 0.001", "--original-amount 1.00 --refunded-amount -0.01"} {
		invoke(t, runner{}, strings.Fields(cmd+tail), "", 2)
	}
	r := invoke(t, runner{}, strings.Fields(cmd+"--original-amount 1.00 --refunded-amount 0.99"), "", 0)
	if r.OriginalAmount != "1.00" || r.OriginalReference != "O" || r.Reference != "R" || r.RefundedAmount != "0.99" || r.Amount != "0.01" {
		t.Error("missing original or refunded amount")
	}
	invoke(t, runner{}, strings.Fields("yeepay refund-query --merchant-no M --order-no O --refund-no R --amount 0.01 --refund-transaction "+strings.Repeat("X", 33)), "", 2)
}
