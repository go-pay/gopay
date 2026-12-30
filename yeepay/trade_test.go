package yeepay

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"strings"
	"testing"
)

func TestTradeRoutesWithIndependentSignedResponses(t *testing.T) {
	m, p := testKeys(t)
	ctx := t.Context()
	order := Order{OrderID: "O", Amount: "1.00", GoodsName: "测试", NotifyURL: "https://callback.invalid/notify", Extra: map[string]string{"payWay": "USER_SCAN", "scene": "OFFLINE", "channel": "ALIPAY", "userIp": "192.0.2.1"}}
	const cash = `{"code":"00000","orderId":"O","orderAmount":"1.00","uniqueOrderNo":"Y","cashierUrl":"https://cash.yeepay.com/fixture"}`
	const ack = `{"code":"OPR00000","merchantNo":"M","orderId":"O"}`
	const refund = `{"code":"OPR00000","merchantNo":"M","orderId":"O","refundRequestId":"R","status":"PROCESSING"}`
	const payout = `{"returnCode":"UA00000","merchantNo":"M","requestNo":"A","status":"REQUEST_ACCEPT"}`
	const df = `{"errorCode":"BAC001","batchNo":"B","orderId":"O"}`
	const direct = `{"code":"CAS00000","recordId":"rec"}`
	params := map[string]string{"requestNo": "A", "orderAmount": "1.00", "receiveType": "REAL_TIME", "receiverAccountNo": "TEST_CARD", "receiverAccountName": "TEST_NAME", "bankAccountType": "DEBIT_CARD", "receiverBankCode": "BANK"}
	original := maps.Clone(params)
	supplier := maps.Clone(params)
	delete(supplier, "receiverAccountName")
	supplier["supplierId"] = "S"
	card := map[string]string{"token": "test-token", "version": "1.0", "recordId": "rec", "userIp": "192.0.2.1", "userNo": "fixture", "userType": "test", "cardNo": "test", "owner": "test", "phoneNo": "test", "idNo": "test"}
	bind := map[string]string{"token": "test-token", "version": "1.0", "userIp": "192.0.2.1", "userNo": "fixture", "userType": "test", "bindId": "test"}
	for _, tc := range []struct {
		method, path, raw, key, value string
		call                          func(*Client) (json.RawMessage, error)
	}{
		{"POST", "cashier/unified/order", cash, "parentMerchantNo", "P", func(c *Client) (json.RawMessage, error) { return c.CashierOrder(ctx, order) }},
		{"POST", "aggpay/pre-pay", `{"code":"00000","orderId":"O","orderAmount":"1.00","prePayTn":"ticket","uniqueOrderNo":"Y"}`, "payWay", "USER_SCAN", func(c *Client) (json.RawMessage, error) { return c.AggregatePrepay(ctx, order) }},
		{"POST", "trade/order", `{"code":"OPR00000","merchantNo":"M","orderId":"O","uniqueOrderNo":"Y","token":"token","orderAmount":1.00}`, "orderId", "O", func(c *Client) (json.RawMessage, error) { return c.TradeOrder(ctx, order) }},
		{"POST", "aggpay/close-order", `{"code":"00000","message":"ok","merchantNo":"M","orderId":"O"}`, "merchantNo", "M", func(c *Client) (json.RawMessage, error) { return c.CloseAggregate(ctx, "O") }},
		{"POST", "trade/order/close", ack, "uniqueOrderNo", "Y", func(c *Client) (json.RawMessage, error) { return c.CloseTrade(ctx, "", "Y") }},
		{"POST", "trade/refund", refund, "refundAmount", "1.00", func(c *Client) (json.RawMessage, error) {
			return c.Refund(ctx, RefundRequest{OrderID: "O", RefundRequestID: "R", Amount: "1.00"})
		}},
		{"GET", "trade/refund/query", refund, "refundRequestId", "R", func(c *Client) (json.RawMessage, error) { return c.QueryRefund(ctx, "O", "R") }},
		{"POST", "account/pay/order", payout, "parentMerchantNo", "P", func(c *Client) (json.RawMessage, error) { return c.CreatePayout(params) }},
		{"GET", "account/pay/system/query", payout, "requestNo", "A", func(c *Client) (json.RawMessage, error) { return c.QueryPayout("A") }},
		{"POST", "account/supplier/pay/order", payout, "supplierId", "S", func(c *Client) (json.RawMessage, error) { return c.CreateIndividualPayout(supplier) }},
		{"POST", "balance/transfer_send", df, "batchNo", "B", func(c *Client) (json.RawMessage, error) {
			return c.CreateDFDFPayout(map[string]string{"batchNo": "B", "orderId": "O", "amount": "1.00", "accountName": "test", "accountNumber": "test", "product": "WTJS"})
		}},
		{"POST", "balance/transfer_query", df, "product", "WTJS", func(c *Client) (json.RawMessage, error) { return c.QueryDFDFPayout("B", "O", "WTJS") }},
		{"POST", "frontcashier/yjzf/firstpayrequest", direct, "owner", "test", func(c *Client) (json.RawMessage, error) { return c.FirstPay(ctx, card) }},
		{"POST", "frontcashier/yjzf/bindpayrequest", direct, "bindId", "test", func(c *Client) (json.RawMessage, error) { return c.BindPay(ctx, bind) }},
		{"POST", "frontcashier/yjzf/sendsms", direct, "recordId", "rec", func(c *Client) (json.RawMessage, error) {
			return c.SendSMS(ctx, map[string]string{"recordId": "rec", "token": "tok", "version": "1.0"})
		}},
		{"POST", "frontcashier/yjzf/paymentconfirm", direct, "verifyCode", "test", func(c *Client) (json.RawMessage, error) {
			return c.ConfirmPayment(ctx, map[string]string{"recordId": "rec", "token": "tok", "version": "1.0", "verifyCode": "test"})
		}},
	} {
		t.Run(tc.path, func(t *testing.T) {
			c := signedYOPFixture(t, m, p, `{"result":`+tc.raw+`}`)
			base := c.httpClient.Transport
			calls := 0
			c.SetHttpClient(&http.Client{Transport: yeepayRoundTripFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.Method != tc.method || r.URL.Path != "/yop-center/rest/v1.0/"+tc.path || r.ParseForm() != nil || r.Form.Get(tc.key) != tc.value || r.Header.Get("Authorization") == "" {
					t.Fatal("wrong operation or arguments")
				}
				return base.RoundTrip(r)
			})})
			got, err := tc.call(c)
			if err != nil || string(got) != tc.raw || calls != 1 {
				t.Fatalf("wrong response or retries, err=%v count=%d", err, calls)
			}
		})
	}
	if !maps.Equal(params, original) || len(order.Extra) != 4 {
		t.Fatal("caller map mutated")
	}
}

func TestRejectInvalidProductInputsBeforeIO(t *testing.T) {
	ctx := t.Context()
	c := contextTestClient(t, "https://fixture.invalid")
	c.SetHttpClient(&http.Client{Transport: yeepayRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		t.Fatal("invalid input reached gateway")
		return nil, nil
	})})
	reject := func(_ json.RawMessage, err error) {
		t.Helper()
		if err == nil {
			t.Fatal("accepted invalid input")
		}
	}
	for _, amount := range []string{"0", "-1", "1.111", "1e2", "1.00 ", "0.00", "NaN"} {
		reject(c.CashierOrder(ctx, Order{OrderID: "O", Amount: amount, GoodsName: "demo", NotifyURL: "https://example.invalid"}))
		reject(c.Refund(ctx, RefundRequest{OrderID: "O", Amount: amount, RefundRequestID: "R"}))
	}
	reject(c.CashierOrder(ctx, Order{OrderID: "O", Amount: "1", GoodsName: "demo", NotifyURL: "https://example.invalid", Extra: map[string]string{"orderId": "other"}}))
	reject(c.CloseAggregate(ctx, ""))
	reject(c.CloseTrade(ctx, strings.Repeat("O", 33), ""))
	reject(c.QueryRefund(ctx, "", "R"))
	reject(c.QueryPayout(" A"))
	reject(c.CreatePayout(nil))
	reject(c.CreateIndividualPayout(nil))
	reject(c.QueryDFDFPayout("", "", ""))
	reject(c.CreateDFDFPayout(nil))
	reject(c.FirstPay(ctx, nil))
	reject(c.SendSMS(ctx, map[string]string{"token": "t", "version": "1"}))
	reject(c.AccountPreparation("unknown", nil))
	reject(c.AccountPreparation("individualProgress", nil))
	reject(c.AccountPreparation("accountBook", nil))
	cancelCtx, cancel := context.WithCancel(ctx)
	cancel()
	for _, op := range []string{"accountBalance", "allBalances", "accountBook", "individualList", "individualApply", "individualProgress", "dfdfBalance"} {
		if _, err := c.AccountPreparationContext(cancelCtx, op, map[string]string{"requestNo": "Q", "ypAccountBookNo": "book"}); !errors.Is(err, context.Canceled) {
			t.Fatalf("%s: %v", op, err)
		}
	}
}
