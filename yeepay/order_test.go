package yeepay

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestOrderInputsBeforeSigning(t *testing.T) {
	var svc offlineService
	c, err := NewClientWithSecurity(Config{AppKey: "a", MerchantNo: "m"}, &svc)
	if err != nil {
		t.Fatal(err)
	}
	var o = Order{OrderID: "O", Amount: "1.00", GoodsName: "demo", NotifyURL: "https://notify.invalid"}
	for _, extra := range []map[string]string{
		{"Memo": "x", "memo": "other"}, {"ORDERID": "bad"}, {"memo": strings.Repeat("测", 86)},
		{"expiredTime": "2026-02-30 13:10:00"}, {"expiredTime": "2026-05-01 00:01:02.12"},
		{"limitPayType": strings.Repeat("X", 257)}, {"payerInfo": `{"userID":"test","USERID":"other"}`},
		{"payerInfo": "[]"}, {"csNotifyUrl": "http://example.invalid"},
	} {
		o.Extra = extra
		if v, err := c.CashierOrder(t.Context(), o); err == nil || v != nil {
			t.Fatal("invalid input accepted")
		}
	}
	if svc.called != 0 {
		t.Fatal("invalid order reached key service")
	}
}

func TestOrderValidationWithoutCredentials(t *testing.T) {
	var order = Order{OrderID: "O", Amount: "0.01", GoodsName: "demo", NotifyURL: "https://merchant.invalid/notify"}
	if ValidateCashierOrder(order) != nil || ValidateAggregatePrepay(order) == nil {
		t.Fatal("order product requirements")
	}
	order.Extra = map[string]string{"channel": "ALIPAY", "payWay": "USER_SCAN", "scene": "OFFLINE", "userIp": "192.0.2.1"}
	if err := ValidateAggregatePrepay(order); err != nil {
		t.Fatal(err)
	}
	order.Extra["OrderID"] = "other"
	if err := ValidateAggregatePrepay(order); err == nil {
		t.Error("protected field overwritten")
	}
	var r = RefundRequest{OrderID: "O", RefundRequestID: "R", Amount: "0.01"}
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	r.Amount = "0"
	if r.Validate() == nil {
		t.Fatal("zero refund")
	}
}

func TestOrderResponseBoundaries(t *testing.T) {
	m, p := testKeys(t)
	var o = Order{OrderID: "O", Amount: "1.00", GoodsName: "demo", NotifyURL: "https://notify.invalid", Extra: map[string]string{"channel": "ALIPAY", "payWay": "USER_SCAN", "scene": "OFFLINE", "userIp": "192.0.2.1"}}
	for _, tc := range []struct {
		route, reply string
		ok           bool
	}{
		{cashierPath, `{"code":"00000","orderId":"O","orderAmount":"1.00","uniqueOrderNo":"Y","cashierUrl":"https://cash.yeepay.com/cashier/uc?token=fake"}`, true},
		{cashierPath, `{"code":"00000","uniqueOrderNo":"Y","cashierUrl":"javascript:alert(0)"}`, false},
		{cashierPath, `{"code":"00000","orderId":"O","orderAmount":"1.00","cashierUrl":"https://cash.yeepay.com/"}`, false},
		{aggregatePath, `{"code":"00000","orderId":"O","orderAmount":"1.00","uniqueOrderNo":"Y","prePayTn":""}`, false},
		{aggregatePath, `{"code":"00000","orderId":"O","uniqueOrderNo":"Y","prePayTn":"qr","orderAmount":"10.00"}`, false},
		{orderPath, `{"code":"OPR00000","orderId":"O","uniqueOrderNo":"Y","token":"T","orderAmount":1.0}`, true},
		{orderPath, `{"code":"OPR00000","orderId":"O","uniqueOrderNo":"Y","token":"T","orderAmount":0.01}`, false},
		{orderPath, `{"code":"OPR00000","orderId":"O","uniqueOrderNo":"Y","orderAmount":"1.00"}`, false},
		{orderPath, `{"orderId":"O","uniqueOrderNo":"Y","token":"T","orderAmount":"1.00"}`, false},
		{yjzfRoot + "firstpayrequest", `{"code":"CAS00000"}`, false},
		{yjzfRoot + "bindpayrequest", `{"code":"CAS00000","recordId":"R"}`, true},
		{yjzfRoot + "paymentconfirm", `{"code":"CAS00000","recordId":"other"}`, false},
		{yjzfRoot + "sendsms", `{"code":"CAS00000","recordId":"R"}`, true},
		{yjzfRoot + "sendsms", `{}`, false},
	} {
		t.Run(tc.route, func(t *testing.T) {
			c := signedYOPFixture(t, m, p, `{"result":`+tc.reply+`}`)
			var err error
			switch tc.route {
			case cashierPath:
				_, err = c.CashierOrder(t.Context(), o)
			case aggregatePath:
				_, err = c.AggregatePrepay(t.Context(), o)
			case orderPath:
				_, err = c.TradeOrder(t.Context(), o)
			default:
				_, err = c.PostFormContext(t.Context(), tc.route, map[string]string{"recordId": "R"})
			}
			if (err == nil) != tc.ok {
				t.Fatal("unexpected trade result", err)
			}
		})
	}
}

func TestCashierFrozenOptionalFields(t *testing.T) {
	m, p := testKeys(t)
	c := signedYOPFixture(t, m, p, `{"result":{"code":"00000","orderId":"O","orderAmount":"1.00","uniqueOrderNo":"Y","cashierUrl":"https://cash.yeepay.com/test"}}`)
	var data = map[string]string{"memo": "order_1", "limitPayType": "YJZF", "payerInfo": `{"userID":"fixture"}`, "fundProcessType": "REAL_TIME", "returnUrl": "https://notify.invalid/return", "expiredTime": "2030-02-01 12:00:00"}
	rt := c.httpClient.Transport
	c.SetHttpClient(&http.Client{Transport: yeepayRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		if err := r.ParseForm(); err != nil {
			return nil, err
		}
		for k, v := range data {
			if r.PostForm.Get(k) != url.QueryEscape(v) {
				return nil, errors.New("modified optional field")
			}
		}
		return rt.RoundTrip(r)
	})})
	if _, err := c.CashierOrder(t.Context(), Order{OrderID: "O", Amount: "1.00", GoodsName: "Test", NotifyURL: "https://notify.invalid", Extra: data}); err != nil {
		t.Fatal(err)
	}
}
