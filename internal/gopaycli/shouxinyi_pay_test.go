package gopaycli

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-pay/gopay/shouxinyi"
	"github.com/go-pay/gopay/shouxinyi/utils"
)

const (
	payEaseOrderInput = `{"notifyUrl":"https://shop.invalid/pay","callbackUrl":"https://shop.invalid/return","clientIp":"192.0.2.1","productDetails":[{"name":"商品","quantity":2,"amount":"50"}],"payer":{}}`
	payEaseOrderArgs  = "payment-submit --amount-fen 100 --request-file -"
	payEaseRefundArgs = "refund-submit --amount-fen 10 --order-id PAYMENT_SERIAL --notify-url https://shop.invalid/refund"
)

func paymentArgs(cmd string) []string {
	return strings.Fields("shouxinyi " + cmd + " --merchant-id M --request-id R")
}

func TestPayEaseOrderCommands(t *testing.T) {
	merchant, platform := gatewayKeys(t, "SHOUXINYI")
	for _, tc := range []struct {
		cmd, body, path    string
		fields             map[string]string
		signature, outcome string
		exit               int
	}{
		{payEaseOrderArgs, payEaseOrderInput, shouxinyi.Pay, map[string]string{"status": "REDIRECT", "redirectUrl": "https://private-url.invalid", "token": "private-token"}, "M#https://private-url.invalid#R#REDIRECT#private-token#", "accepted", 0},
		{"payment-query --amount-fen 100 --transaction T", "", shouxinyi.Query, map[string]string{"status": "SUCCESS", "orderAmount": "100", "orderCurrency": "CNY", "serialNumber": "T"}, "M#100#CNY#R#T#SUCCESS#", "succeeded", 0},
		{"payment-query --amount-fen 100", "", shouxinyi.Query, map[string]string{"status": "INIT", "orderAmount": "100", "orderCurrency": "CNY"}, "M#100#CNY#R#INIT#", "pending", 0},
		{"payment-query --amount-fen 101", "", shouxinyi.Query, map[string]string{"status": "SUCCESS", "orderAmount": "100", "orderCurrency": "CNY", "serialNumber": "T"}, "M#100#CNY#R#T#SUCCESS#", "unknown", 4},
		{"payment-query --amount-fen 100", "", shouxinyi.Query, map[string]string{"status": "CANCEL", "orderAmount": "100", "orderCurrency": "CNY"}, "M#100#CNY#R#CANCEL#", "cancelled", 3},
		{"payment-cancel", "", shouxinyi.CancelOrder, map[string]string{"status": "SUCCESS"}, "M#R#SUCCESS#", "accepted", 0},
		{payEaseRefundArgs, "", shouxinyi.Refund, map[string]string{"status": "SUCCESS", "amount": "10", "currency": "CNY", "serialNumber": "REF"}, "10#CNY#M#R#REF#SUCCESS#", "accepted", 0},
		{"refund-query --amount-fen 10 --transaction REF", "", shouxinyi.RefundQuery, map[string]string{"status": "SUCCESS", "amount": "10", "currency": "CNY", "serialNumber": "REF"}, "10#CNY#M#R#REF#SUCCESS#", "succeeded", 0},
		{"refund-query --amount-fen 10 --transaction OTHER", "", shouxinyi.RefundQuery, map[string]string{"status": "SUCCESS", "amount": "10", "currency": "CNY", "serialNumber": "REF"}, "10#CNY#M#R#REF#SUCCESS#", "unknown", 4},
		{"refund-query --amount-fen 10", "", shouxinyi.RefundQuery, map[string]string{"status": "FAILED", "amount": "10", "currency": "CNY"}, "10#CNY#M#R#FAILED#", "failed", 3},
	} {
		t.Run(strings.Fields(tc.cmd)[0]+"/"+tc.outcome, func(t *testing.T) {
			args := paymentArgs(tc.cmd)
			path := filepath.Join(privateDir(t), "launch.json")
			if tc.path == shouxinyi.Pay {
				args = append(args, "--launch-file", path)
			}
			tc.fields["merchantId"], tc.fields["requestId"] = "M", "R"
			body, key := payEaseEnvelope(t, merchant, platform, tc.fields, tc.signature)
			res := online(t, args, tc.body, func(r *http.Request) *http.Response {
				if r.URL.String() != shouxinyi.BaseUrl+tc.path {
					t.Fatal("wrong action")
				}
				raw, e1 := io.ReadAll(r.Body)
				session, e2 := utils.PrivateDecrypt(r.Header.Get("encryptKey"), platform)
				plain, e3 := utils.AesECBDecrypt(string(raw), session)
				var req map[string]any
				if e1 != nil || e2 != nil || e3 != nil || json.Unmarshal([]byte(plain), &req) != nil || req["merchantId"] != "M" || req["requestId"] != "R" || req["hmac"] == nil {
					t.Fatal("wrong payment envelope")
				}
				switch tc.path {
				case shouxinyi.Pay:
					if req["orderAmount"] != "100" || req["payer"] == nil || req["productDetails"] == nil {
						t.Error("lost order fields")
					}
				case shouxinyi.Refund:
					if req["orderId"] != "PAYMENT_SERIAL" || req["amount"] != "10" {
						t.Error("refund number mixup")
					}
				default:
					if len(req) != 4 || req["amount"] != nil || req["orderId"] != nil || req["payer"] != nil {
						t.Error("unnecessary order information")
					}
				}
				v := reply(r, body)
				v.Header.Set("encryptKey", key)
				return v
			}, tc.exit)
			if res.Outcome != tc.outcome || res.Accepted != (tc.outcome == "accepted") {
				t.Error("incorrect payment result", res.Outcome)
			}
			if tc.path == shouxinyi.Pay {
				raw, err := os.ReadFile(path)
				var out map[string]string
				if err != nil || !res.LaunchSaved || json.Unmarshal(raw, &out) != nil || out["token"] != "private-token" || out["redirectUrl"] != "https://private-url.invalid" {
					t.Fatal("missing private launch parameters")
				}
			}
			if tc.path == shouxinyi.CancelOrder && (res.Amount != "" || res.Unit != "") {
				t.Fatal("cancel pretended to check amount")
			}
		})
	}
}

func TestPayEaseRefundNotification(t *testing.T) {
	m, p := gatewayKeys(t, "SHOUXINYI")
	b, key := payEaseEnvelope(t, m, p, map[string]string{"merchantId": "M", "requestId": "R", "serialNumber": "TX", "amount": "10", "currency": "CNY", "status": "SUCCESS"}, "10#CNY#M#R#TX#SUCCESS#")
	t.Setenv("GOPAY_SHOUXINYI_ENCRYPT_KEY", key)
	const cmd = "refund-notify --request-file - --transaction TX --amount-fen 10"
	if res := invoke(t, runner{}, paymentArgs(cmd), b, 0); res.Outcome != "succeeded" || res.Sent || res.Transaction != "TX" {
		t.Error("unexpected refund notice")
	}
	for _, bad := range []string{strings.Replace(cmd, "TX", "OTHER", 1), strings.Replace(cmd, "10", "11", 1), strings.Replace(cmd, "refund-notify", "payment-notify", 1)} {
		invoke(t, runner{}, paymentArgs(bad), b, 4)
	}
}

func TestPayEaseOrderInput(t *testing.T) {
	for _, body := range []string{payEaseOrderInput, strings.Replace(payEaseOrderInput, `"quantity":2`, `"quantity":"2"`, 1)} {
		r := invoke(t, runner{}, paymentArgs(payEaseOrderArgs), body, 0)
		if r.Amount != "100" || r.Confirmation == "" || r.Unit != "fen" {
			t.Fatal("invalid preflight")
		}
	}
	discount := strings.Replace(payEaseOrderArgs, "100", "90", 1)
	invoke(t, runner{}, paymentArgs(discount), payEaseOrderInput, 2)
	if r := invoke(t, runner{}, paymentArgs(discount+" --product-total-fen 100"), payEaseOrderInput, 0); r.Amount != "90" || r.ProductTotalFen != "100" {
		t.Fatal("wrong original and discounted amounts")
	}
	for _, v := range [][2]string{
		{`"quantity":2`, `"quantity":"02"`}, {`"quantity":2`, `"quantity":2.1`},
		{`"name"`, `"Name"`}, {`"name"`, `"unknown":1,"name"`}, {`"amount":"50"`, `"amount":"60"`},
		{`"amount":"50"`, `"amount":50`}, {`"payer":{}`, `"payer":null`},
		{`"payer":{}`, `"payer":{"bankCardNum":"private-account","another":true}`},
		{`"payer":{}`, `"hmac":"forged"`}, {`"payer":{}`, `"requestId":"OTHER"`}, {`"payer":{}`, `"OrderAmount":"10"`},
		{`"payer":{}`, `"PAYER":{}`}, {`"payer":{}`, `"payer":{},"payer":{}`},
		{`"clientIp"`, `"ip"`}, {`"clientIp"`, `"orderCurrency":"USD","clientIp"`},
	} {
		invoke(t, runner{}, paymentArgs(payEaseOrderArgs), strings.Replace(payEaseOrderInput, v[0], v[1], 1), 2)
	}
	for _, input := range []string{`{"amount":"1"}`, `{"orderId":"WRONG"}`, `{"notifyUrl":"https://shop.invalid"}`, `{"unknown":1}`, `{"isCollect":"1"}`} {
		invoke(t, runner{}, paymentArgs(payEaseRefundArgs+" --request-file -"), input, 2)
	}
	invoke(t, runner{}, paymentArgs(payEaseRefundArgs+" --request-file -"), `{"remark":"退款","isCollect":"1","refundCollectDetail":[{"collectAccType":"PLAT_ACC","collectAmount":"10"}]}`, 0)
	invoke(t, runner{}, paymentArgs("payment-cancel --amount-fen 10"), "", 2)
}
