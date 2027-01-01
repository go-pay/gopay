package yeepay

import (
	"errors"
	"maps"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func aggregateFixture() Order {
	return Order{OrderID: "ORDER", Amount: "1.20", GoodsName: "图书", NotifyURL: "https://shop.invalid/pay",
		Extra: map[string]string{"channel": "WECHAT", "payWay": "USER_SCAN", "scene": "OFFLINE", "userIp": "192.0.2.1"}}
}

func TestAggregateChannelRequirements(t *testing.T) {
	for i, tc := range []struct {
		channel, way, scene string
		fields              map[string]string
		valid               bool
	}{
		{"WECHAT", "USER_SCAN", "ONLINE", nil, true},
		{"WECHAT", "USER_SCAN", "BAD", nil, false},
		{"WECHAT", "WECHAT_OFFIACCOUNT", "DIRECT", map[string]string{"userId": "USER"}, true},
		{"WECHAT", "WECHAT_OFFIACCOUNT", "DIRECT", nil, false},
		{"WECHAT", "MINI_PROGRAM", "OFFLINE", map[string]string{"openId": "USER", "appId": "APP"}, true},
		{"WECHAT", "MINI_PROGRAM", "OFFLINE", map[string]string{"userId": "USER", "appId": "APP"}, true},
		{"WECHAT", "MINI_PROGRAM", "OFFLINE", map[string]string{"userId": "USER", "openId": "OTHER", "appId": "APP"}, false},
		{"WECHAT", "MINI_PROGRAM", "OFFLINE", map[string]string{"appId": "APP"}, false},
		{"WECHAT", "MINI_PROGRAM", "OFFLINE", map[string]string{"userId": "USER"}, false},
		{"WECHAT", "SDK_PAY", "REGISTRATION", map[string]string{"appId": "APP", "promotionType": "WECHAT_B2B", "channelSpecifiedInfo": `{"id":"X"}`}, true},
		{"WECHAT", "SDK_PAY", "REGISTRATION", map[string]string{"appId": "APP", "promotionType": "WECHAT_B2B"}, false},
		{"WECHAT", "MERCHANT_SCAN", "ONLINE", nil, false},
		{"ALIPAY", "USER_SCAN", "LARGE", nil, true},
		{"ALIPAY", "USER_SCAN", "ONLINE", nil, false},
		{"ALIPAY", "ALIPAY_LIFE", "OFFLINE", map[string]string{"openId": "A"}, false},
		{"ALIPAY", "MINI_PROGRAM", "OFFLINE", map[string]string{"userId": "A"}, true},
		{"ALIPAY", "H5_PAY", "OFFLINE", nil, true},
		{"ALIPAY", "MINI_PROGRAM", "OFFLINE", nil, false},
		{"UNIONPAY", "USER_SCAN", "", nil, true},
		{"UNIONPAY", "JS_PAY", "", map[string]string{"userId": "A"}, true},
		{"UNIONPAY", "JS_PAY", "", map[string]string{"userAuthCode": "B"}, true},
		{"UNIONPAY", "JS_PAY", "", map[string]string{"appUpIdentifier": "MicroMessenger"}, true},
		{"UNIONPAY", "JS_PAY", "", map[string]string{"userId": "A", "userAuthCode": "B"}, false},
		{"UNIONPAY", "JS_PAY", "", nil, false},
		{"UNIONPAY", "UNCONSCIOUS_PAY", "", nil, false},
		{"UNIONPAY", "UNCONSCIOUS_PAY", "", map[string]string{"agreementId": "A"}, true},
		{"DCEP", "USER_SCAN", "OFFLINE", map[string]string{"bankCode": "BOC"}, true},
		{"DCEP", "USER_SCAN", "OFFLINE", nil, false},
		{"HUAWEI", "SDK_PAY", "DIRECT", map[string]string{"appId": "APP"}, true},
		{"HUAWEI", "H5_PAY", "DIRECT", nil, false},
		{"TIKTOK_DIRECT", "H5_PAY", "VIRTUAL", nil, true},
		{"TIKTOK_DIRECT", "SDK_PAY", "ENTITY", nil, true},
		{"TIKTOK_DIRECT", "MINI_PROGRAM", "ENTITY", nil, false},
		{"TIKTOK", "JSAPI", "OFFLINE", map[string]string{"appId": "APP", "userId": "U", "channelSpecifiedInfo": `{"id":"X"}`}, true},
		{"TIKTOK", "JSAPI", "OFFLINE", map[string]string{"appId": "APP", "userId": "U"}, false},
		{"OTHER", "USER_SCAN", "OFFLINE", nil, false},
	} {
		o := aggregateFixture()
		o.Extra["channel"], o.Extra["payWay"], o.Extra["scene"] = tc.channel, tc.way, tc.scene
		maps.Copy(o.Extra, tc.fields)
		if err := ValidateAggregatePrepay(o); (err == nil) != tc.valid {
			t.Error("channel", i, tc.channel, tc.way, err)
		}
	}
	o := aggregateFixture()
	o.Extra["channel"], o.Extra["scene"] = "JD_BT", ""
	o.Amount = "9.99"
	if ValidateAggregatePrepay(o) == nil {
		t.Error("JD_BT below 10 yuan")
	}
	o.Amount = "10.00"
	if ValidateAggregatePrepay(o) != nil {
		t.Error("JD_BT threshold")
	}
}

func TestAggregateMerchantUserWire(t *testing.T) {
	m, p := testKeys(t)
	for _, key := range []string{"openId", "userId"} {
		o := aggregateFixture()
		o.Extra["payWay"], o.Extra[key], o.Extra["appId"] = "MINI_PROGRAM", "U+&=%", "APP"
		before := maps.Clone(o.Extra)
		c := signedYOPFixture(t, m, p, `{"result":{"code":"00000","orderId":"ORDER","uniqueOrderNo":"TX","prePayTn":"START"}}`)
		tx := c.httpClient.Transport
		c.SetHttpClient(&http.Client{Transport: yeepayRoundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.ParseForm() != nil || r.PostForm.Has("openId") || r.PostForm.Get("userId") != url.QueryEscape("U+&=%") {
				t.Error("wrong user field or YOP encoding")
			}
			return tx.RoundTrip(r)
		})})
		if _, err := c.AggregatePrepay(t.Context(), o); err != nil || !maps.Equal(before, o.Extra) {
			t.Error("mutated user input", err)
		}
	}
}

func TestAggregateInvalidExtrasAndOrderLimits(t *testing.T) {
	var svc offlineService
	c, err := NewClientWithSecurity(Config{AppKey: "a", MerchantNo: "m"}, &svc)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{"channelSpecifiedInfo": `{"a":1,"A":2}`, "signInfo": "[]", "ypPromotionInfo": "null", "channelActivityInfo": "{}", "userIp": "invalid", "userId": strings.Repeat("A", 129), "token": "TOKEN", "uniqueOrderNo": "U", "authCode": "AUTH", "limitCredit": "X", "redirectUrl": "http://bad.invalid", "terminalId": strings.Repeat("A", 33)} {
		o := aggregateFixture()
		o.Extra[k] = v
		if _, err := c.AggregatePrepay(t.Context(), o); !errors.Is(err, ErrInput) {
			t.Error("accepted invalid option", k)
		}
	}
	for _, tc := range []struct {
		mode, detail string
		ok           bool
	}{
		{"REAL_TIME_DIVIDE", `[{"ledgerNo":"SHOP","amount":"1.20"}]`, true},
		{"REAL_TIME_DIVIDE", `[{"ledgerNo":"SHOP","amount":"1.20"},{"ledgerNo":"SHOP2","amount":"0.01"}]`, false},
		{"REAL_TIME_DIVIDE", `[{"ledgerNo":"SHOP","amount":"0.10","amount":"1.10"}]`, false},
		{"REAL_TIME_DIVIDE", `[{"amount":"1.20"}]`, false}, {"REAL_TIME_DIVIDE", "[]", false}, {"REAL_TIME_DIVIDE", "", false},
		{"REAL_TIME", `[{"ledgerNo":"SHOP","amount":"1.20"}]`, false}, {"UNKNOWN", "", false}, {"REAL_TIME", "", true}, {"DELAY_SETTLE", "", true},
	} {
		o := aggregateFixture()
		o.Extra["fundProcessType"], o.Extra["divideDetail"] = tc.mode, tc.detail
		for _, validate := range []func(Order) error{ValidateTradeOrder, ValidateCashierOrder, ValidateAggregatePrepay} {
			if (validate(o) == nil) != tc.ok {
				t.Error("wrong split policy", tc.mode)
			}
		}
	}
	for _, amount := range []string{"1", "1.2", "1000000000.00"} {
		o := aggregateFixture()
		o.Amount = amount
		if _, err := c.TradeOrder(t.Context(), o); !errors.Is(err, ErrInput) {
			t.Error("invalid trade amount")
		}
	}
	if svc.called != 0 {
		t.Error("invalid order reached signer")
	}
}

func TestUnknownChannelHasNoSupportedScene(t *testing.T) {
	for _, barcode := range []bool{false, true} {
		if validScene("UNKNOWN", "OFFLINE", barcode) {
			t.Fatal("unexpected scene for unknown channel")
		}
	}
}
