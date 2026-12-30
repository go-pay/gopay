package gopaycli

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

const (
	joinWhen    = "2026-12-01 10:11:12"
	joinOrder   = `{"mch_order_no":"O","jp_order_no":"JP","order_desc":"book","bank_trx_no":"BANK","order_status":"P1000","org_mch_req_time":"2026-12-01 10:11:12","pay_success_time":"2026-12-01 11:12:13","order_amount":1.20}`
	joinCreated = `{"refund_order_no":"R","refund_amount":"0.10","refund_trx_no":"REF","refund_status":102,"funds_account":"SETTLED"}`
	joinRefund  = `{"refund_order_no":"R","refund_amount":"0.10","refund_trx_no":"REF","refund_status":100,"funds_account":"SETTLED","refund_complete_time":"2026-12-01 11:12:13"}`
)

func fastpayArgs(product, operation string) []string {
	a := []string{"huiju", product + "-" + operation, "--merchant-no", "M"}
	switch operation {
	case "query", "notify":
		a = append(a, "--order-no", "O", "--amount", "1.20", "--transaction", "JP")
		if product == "netbank" {
			a = append(a, "--product", "NET_B2C")
		}
		if operation == "query" {
			return append(a, "--request-time", joinWhen)
		}
	case "refund-submit":
		return append(a, "--refund-no", "R", "--order-no", "O", "--amount", "0.10", "--original-amount", "1.20", "--request-time", joinWhen, "--notify-url", "https://shop.invalid/refund", "--funds-account", "SETTLED")
	case "refund-notify", "refund-query":
		a = append(a, "--refund-no", "R", "--transaction", "REF", "--amount", "0.10", "--funds-account", "SETTLED")
		if operation == "refund-query" {
			return a
		}
	}
	return append(a, "--request-file", "-")
}

func TestFastpayAndNetbankCommands(t *testing.T) {
	_, platform := gatewayKeys(t, "HUIJU")
	const withMethod = `"refund_way":"原路退回",`
	refund := strings.Replace(joinRefund, "{", "{"+withMethod, 1)
	for _, product := range []string{"fastpay", "netbank"} {
		payment := joinOrder
		prefix := "fastPay"
		final := refund
		if product == "netbank" {
			prefix = "netPay"
			payment = strings.Replace(joinOrder, "{", `{"product_type":"NET_B2C","bank_code":"ICBC",`, 1)
			final = joinRefund
		}
		for _, tc := range []struct {
			action, method, body, path, version, state string
			exit                                       int
		}{
			{"query", prefix + ".query", payment, "/query", "1.1", "succeeded", 0},
			{"query", prefix + ".query", strings.Replace(payment, "1.20", "1.21", 1), "/query", "1.1", "unknown", 4},
			{"refund-submit", prefix + ".refund", joinCreated, "/refund", "1.0", "accepted", 0},
			{"refund-query", "refund.query", joinCreated, "/refund", "1.0", "pending", 0},
			{"refund-query", "refund.query", refund, "/refund", "1.0", "succeeded", 0},
			{"refund-query", "refund.query", strings.Replace(refund, "REF", "OTHER", 1), "/refund", "1.0", "unknown", 4},
			{"refund-query", "refund.query", strings.Replace(refund, "SETTLED", "ADVANCE", 1), "/refund", "1.0", "unknown", 4},
			{"refund-query", "refund.query", strings.Replace(refund, "100", "101", 1), "/refund", "1.0", "failed", 3},
		} {
			t.Run(product+"/"+tc.action+"/"+tc.state, func(t *testing.T) {
				args := fastpayArgs(product, tc.action)
				res := online(t, args, "", func(r *http.Request) *http.Response {
					var env, fields map[string]string
					if r.URL.String() != "https://api.joinpay.com"+tc.path || json.NewDecoder(r.Body).Decode(&env) != nil || env["method"] != tc.method || env["version"] != tc.version || json.Unmarshal([]byte(env["data"]), &fields) != nil {
						t.Fatal("wrong JoinPay request")
					}
					switch tc.action {
					case "query":
						if fields["mch_order_no"] != "O" || fields["jp_order_no"] != "JP" || fields["org_mch_req_time"] != joinWhen {
							t.Fatal("order keys missing")
						}
					case "refund-submit":
						if fields["refund_order_no"] != "R" || fields["org_mch_order_no"] != "O" || fields["refund_amount"] != "0.10" || fields["org_mch_req_time"] != joinWhen || fields["order_amount"] != "" {
							t.Fatal("wrong refund fields")
						}
					case "refund-query":
						if len(fields) != 1 || fields["refund_order_no"] != "R" {
							t.Fatal("refund query contained extra fields")
						}
					}
					return reply(r, joinEnvelope(t, platform, tc.body, true, ""))
				}, tc.exit)
				if res.Outcome != tc.state {
					t.Error("wrong result", res.Outcome)
				}
				if tc.action == "refund-submit" && (res.OriginalReference != "O" || res.OriginalAmount != "1.20" || res.Amount != "0.10" || !res.Accepted) {
					t.Error("lost original amount")
				}
			})
		}
		for _, tc := range []struct{ operation, body string }{{"notify", payment}, {"refund-notify", final}} {
			a := fastpayArgs(product, tc.operation)
			res := invoke(t, runner{}, a, joinEnvelope(t, platform, tc.body, false, ""), 0)
			if res.Sent || res.Outcome != "succeeded" || res.Transaction == "" {
				t.Fatal("invalid notice processing")
			}
			invoke(t, runner{}, a, joinEnvelope(t, platform, tc.body, true, ""), 4)
			other := "fastpay"
			if product == "fastpay" {
				other = "netbank"
			}
			invoke(t, runner{}, fastpayArgs(other, tc.operation), joinEnvelope(t, platform, tc.body, false, ""), 4)
		}
	}
}

func TestFastpayCLIPreflightAndStatus(t *testing.T) {
	for _, cmd := range []string{
		"fastpay-refund-submit --order-no O --refund-no R --amount 1.00 --original-amount 0.01 --notify-url https://shop.invalid",
		"fastpay-query --order-no O --amount 1.00 --request-time 20261201",
		"fastpay-refund-query --refund-no R --amount 1.00 --funds-account OTHER",
		"fastpay-refund-query --refund-no R --amount 10000000000.00",
		"fastpay-notify --order-no O --amount 1.00 --trade-merchant-no bad!",
		"netbank-refund-query --sign-type 3 --refund-no R --amount 1.00",
		"netbank-notify --product WECHAT --order-no O --amount 1.00 --request-file -",
	} {
		invoke(t, runner{}, strings.Fields("huiju "+cmd+" --merchant-no M"), "{}", 2)
	}
	a := fastpayArgs("netbank", "refund-submit")
	for i, v := range a {
		if v == "1.20" {
			a[i] = "0.01"
		}
	}
	invoke(t, runner{}, a, "", 2)
	for status, want := range map[string]string{"P1000": "succeeded", "P2000": "failed", "P3000": "pending", "P4000": "cancelled", "P5000": "rejected", "P6000": "closed", "NEW": ""} {
		if got := fastpayStatus(status, "T", ""); got.Outcome != want {
			t.Error(status, got.Outcome)
		}
	}
}
