package yeepay

import (
	"encoding/json"
	"strings"
	"testing"
)

// 同步应答只用于启动支付或记录受理。独立按产品文档构造，不能把通知的必填字段补进应答。
func TestSignedProductAcknowledgements(t *testing.T) {
	merchant, platform := testKeys(t)
	var order = Order{OrderID: "O", Amount: "1.00", GoodsName: "test", NotifyURL: "https://notify.invalid/pay", Extra: map[string]string{
		"channel": "ALIPAY", "payWay": "USER_SCAN", "scene": "OFFLINE", "userIp": "192.0.2.1",
	}}
	var payout = map[string]string{"requestNo": "A", "orderAmount": "1.00", "receiveType": "REAL_TIME", "receiverAccountName": "holder", "receiverAccountNo": "account", "bankAccountType": "DEBIT_CARD", "receiverBankCode": "BANK"}
	for _, tc := range []struct {
		name, body string
		call       func(*Client) (json.RawMessage, error)
	}{
		{"cashier", `{"code":"00000","message":"ok","uniqueOrderNo":"Y","cashierUrl":"https://cash.yeepay.com/cashier/uc?token=demo"}`, func(c *Client) (json.RawMessage, error) { return c.CashierOrder(t.Context(), order) }},
		{"aggregate", `{"code":"00000","message":"ok","orderId":"O","uniqueOrderNo":"Y","prePayTn":"launch"}`, func(c *Client) (json.RawMessage, error) { return c.AggregatePrepay(t.Context(), order) }},
		{"payout", `{"returnCode":"UA00000","returnMsg":"ok","requestNo":"A","orderNo":"Y","status":"REQUEST_ACCEPT"}`, func(c *Client) (json.RawMessage, error) { return c.CreatePayoutContext(t.Context(), payout) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			send := func(body string) (json.RawMessage, error) {
				return tc.call(signedYOPFixture(t, merchant, platform, `{"state":"SUCCESS","result":`+body+`}`))
			}
			if data, err := send(tc.body); err != nil || string(data) != tc.body {
				t.Errorf("documented acknowledgement rejected or rewritten: %v", err)
			}
			for _, extra := range []string{`"orderAmount":2.00`, `"merchantNo":"other"`, `"parentMerchantNo":"other"`, `"orderAmount":null`, `"orderAmount":""`} {
				raw := strings.TrimSuffix(tc.body, "}") + "," + extra + "}"
				if data, err := send(raw); err == nil || data != nil {
					t.Errorf("invalid echo accepted: %s", extra)
				}
			}
			if tc.name == "payout" {
				for _, raw := range []string{strings.Replace(tc.body, `"A"`, `"other"`, 1), strings.Replace(tc.body, `"requestNo":"A",`, "", 1)} {
					if data, err := send(raw); err == nil || data != nil {
						t.Error("missing or foreign payout request number accepted")
					}
				}
			}
		})
	}
}
