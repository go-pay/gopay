package gopaycli

import (
	"encoding/base64"
	"net/http"
	"strings"
	"testing"
)

func TestYeeCloseOrders(t *testing.T) {
	_, platform := gatewayKeys(t, "YEEPAY")
	t.Setenv("GOPAY_YEEPAY_APP_KEY", "app")
	long := strings.Repeat("R", 64)
	for _, tc := range []struct {
		cmd, path, merchant, id, tx, raw, outcome string
		exit                                      int
	}{
		{"trade-close --merchant-no M --parent-merchant-no P --order-no O", "trade/order/close", "M", "O", "", `{"code":"OPR00000","orderId":"O","merchantNo":"M","parentMerchantNo":"P"}`, "accepted", 0},
		{"combined-close --parent-merchant-no P --order-no O", "trade/order/close", "", "O", "", `{"code":"OPR00000","orderId":"O","parentMerchantNo":"P"}`, "accepted", 0},
		{"trade-close --merchant-no M --parent-merchant-no P --order-no " + long + " --transaction Y", "trade/order/close", "M", "", "Y", `{"code":"OPR00000","orderId":"` + long + `","merchantNo":"M"}`, "accepted", 0},
		{"aggregate-close --channel WECHAT --merchant-no M --parent-merchant-no P --order-no O", "aggpay/close-order", "M", "O", "", `{"code":"00000","message":"ok","orderId":"O","merchantNo":"M"}`, "accepted", 0},
		{"aggregate-close --channel ALIPAY --merchant-no M --parent-merchant-no P --order-no O --transaction Y", "aggpay/close-order", "M", "", "Y", `{"code":"00000","message":"ok","orderId":"O","merchantNo":"M"}`, "accepted", 0},
		{"aggregate-close --channel WECHAT --merchant-no M --parent-merchant-no P --order-no O", "aggpay/close-order", "M", "O", "", `{"code":"00000","message":"ok"}`, "unknown", 4},
		{"trade-close --merchant-no M --parent-merchant-no P --order-no O --transaction Y", "trade/order/close", "M", "", "Y", `{"code":"OPR00000","orderId":"OTHER"}`, "unknown", 4},
		{"trade-close --merchant-no M --parent-merchant-no P --order-no O", "trade/order/close", "M", "O", "", `{"code":"00000","orderId":"O"}`, "unknown", 4},
	} {
		res := online(t, strings.Fields("yeepay "+tc.cmd), "", func(req *http.Request) *http.Response {
			if req.URL.Path != "/yop-center/rest/v1.0/"+tc.path || req.Method != "POST" || req.ParseForm() != nil || req.Form.Get("parentMerchantNo") != "P" ||
				req.Form.Has("merchantNo") != (tc.merchant != "") || req.Form.Get("merchantNo") != tc.merchant || req.Form.Get("orderId") != tc.id || req.Form.Get("uniqueOrderNo") != tc.tx ||
				req.Form.Has("channel") || req.Form.Has("orderAmount") {
				t.Fatal("close request route or identity")
			}
			body := `{"state":"SUCCESS","result":` + tc.raw + `}`
			resp := reply(req, body)
			resp.Header.Set("X-Yop-Sign", sign256(t, platform, body, base64.RawURLEncoding))
			return resp
		}, tc.exit)
		if res.Outcome != tc.outcome || res.Accepted != (tc.outcome == "accepted") || res.Unit != "" || res.Amount != "" {
			t.Error("incorrect close status", res.Outcome)
		}
	}
	res := online(t, strings.Fields("yeepay order-query --merchant-no M --order-no O --transaction Y --amount 0.01"), "", func(req *http.Request) *http.Response {
		const body = `{"state":"SUCCESS","result":{"code":"OPR00000","merchantNo":"M","uniqueOrderNo":"Y","orderId":"O","orderAmount":"0.01","status":"CLOSE"}}`
		resp := reply(req, body)
		resp.Header.Set("X-Yop-Sign", sign256(t, platform, body, base64.RawURLEncoding))
		return resp
	}, 0)
	if res.Outcome != "closed" || res.Accepted {
		t.Fatal("signed closure not confirmed")
	}
}

func TestYeeCloseOfflineValidation(t *testing.T) {
	for _, cmd := range []string{
		"combined-close --merchant-no M --order-no O",
		"trade-close --order-no O",
		"trade-close --merchant-no M --order-no " + strings.Repeat("X", 33),
		"trade-close --merchant-no M --order-no O --transaction " + strings.Repeat("X", 33),
		"aggregate-close --merchant-no M --order-no O",
		"aggregate-close --merchant-no M --order-no O --channel UNIONPAY",
		"aggregate-close --merchant-no M --order-no O --channel DCEP",
		"aggregate-close --merchant-no M --order-no O --channel WECHAT_B2B",
		"aggregate-close --merchant-no M --order-no O --channel ALIPAY --transaction " + strings.Repeat("Y", 65),
	} {
		invoke(t, runner{}, strings.Fields("yeepay "+cmd), "", 2)
	}
	args := strings.Fields("yeepay trade-close --merchant-no M --order-no O --transaction Y")
	plan := invoke(t, runner{}, args, "", 0)
	if plan.Confirmation == "" || plan.Sent {
		t.Fatal("missing close approval")
	}
	args[len(args)-1] = "Z"
	invoke(t, runner{}, append(args, "--live", "--confirm", plan.Confirmation), "", 2)
}
