package huifu

import (
	"encoding/json"
	"maps"
	"net/http"
	"strings"
	"testing"

	"github.com/go-pay/gopay"
)

func TestPaymentMethodFields(t *testing.T) {
	for _, tc := range []struct {
		method string
		data   any
		valid  bool
	}{
		{"T_JSAPI", gopay.BodyMap{"sub_openid": "USER"}, true},
		{"T_MINIAPP", `{"sub_openid":"USER"}`, true},
		{"T_APP", nil, true},
		{"T_MICROPAY", gopay.BodyMap{"auth_code": strings.Repeat("1", 18)}, true},
		{"A_JSAPI", gopay.BodyMap{"buyer_id": "USER"}, true},
		{"A_JSAPI", gopay.BodyMap{"buyer_logon_id": "USER"}, true},
		{"A_NATIVE", nil, true},
		{"A_MICROPAY", gopay.BodyMap{"auth_code": "CODE"}, true},
		{"U_JSAPI", gopay.BodyMap{"user_id": "USER", "customer_ip": "192.0.2.1", "qr_code": "https://example.invalid"}, true},
		{"U_NATIVE", nil, true},
		{"U_MICROPAY", gopay.BodyMap{"auth_code": "CODE"}, true},
		{"T_MINIAPP", nil, false},
		{"T_MINIAPP", `{"T_MINIAPP":{"sub_openid":"USER"}}`, false},
		{"T_MINIAPP", `{"sub_openid":"USER","SUB_OPENID":"OTHER"}`, false},
		{"T_JSAPI", gopay.BodyMap{"sub_openid": 123}, false},
		{"T_MICROPAY", gopay.BodyMap{"auth_code": "DEMO"}, false},
		{"A_JSAPI", gopay.BodyMap{"buyer_id": "USER", "buyer_logon_id": "USER"}, false},
		{"A_JSAPI", gopay.BodyMap{"openid": "USER"}, false},
		{"U_JSAPI", gopay.BodyMap{"qr_code": "q", "user_id": "u", "customer_ip": "bad"}, false},
		{"A_MICROPAY", nil, false},
		{"U_MICROPAY", gopay.BodyMap{}, false},
		{"NOT_PUBLIC", nil, false},
		{"A_NATIVE", "[]", false},
		{"A_NATIVE", `"{}"`, false},
	} {
		bm := gopay.BodyMap{"huifu_id": "M", "req_seq_id": "R", "trade_type": tc.method, "trans_amt": "1.00", "goods_desc": "商品"}
		if tc.data != nil {
			bm.Set("method_expand", tc.data)
		}
		if err := ValidateTradeRequest(V4TradePaymentCreatePath, bm); (err == nil) != tc.valid {
			t.Errorf("method %s invalid result: %v", tc.method, err)
		}
	}
}

func TestTradeFieldsAndAmounts(t *testing.T) {
	bm := gopay.BodyMap{"huifu_id": "M", "req_seq_id": "R", "trade_type": "A_NATIVE", "trans_amt": "0.01", "goods_desc": "商品"}
	for _, k := range []string{"huifu_id", "req_seq_id", "trade_type", "trans_amt", "goods_desc"} {
		missing := maps.Clone(bm)
		delete(missing, k)
		if ValidateTradeRequest(V4TradePaymentCreatePath, missing) == nil {
			t.Error("missing", k)
		}
	}
	for _, v := range []any{0, 0.01, json.Number("0.01"), "0", "00.01", "0.00", "0.1", "1.000", "-0.01", "+0.01", "1.0e2", strings.Repeat("1", 12) + ".00"} {
		if ValidateTradeRequest(V4TradePaymentCreatePath, maps.Clone(bm).Set("trans_amt", v)) == nil {
			t.Error("invalid amount")
		}
	}
	for _, pair := range []struct {
		key   string
		value any
	}{
		{"huifu_id", strings.Repeat("1", 33)}, {"req_seq_id", "x y"}, {"req_date", "20260229"}, {"req_date", "00000101"}, {"time_expire", "20261201256002"}, {"notify_url", "file:///bad"},
		{"goods_desc", strings.Repeat("字", 129)}, {"goods_desc", "\n"}, {"goods_desc", nil}, {"tx_metadata", "{}"}, {"org_req_seq_id", "OLD"}, {"extend_infos", map[string]any{}},
		{"combinedpay_data", "[]"}, {"combinedpay_data", `[{}]`}, {"combinedpay_data", `[{"a":1,"a":2}]`}, {"combinedpay_data", "{}"}, {"terminal_device_data", "[]"},
	} {
		if ValidateTradeRequest(V4TradePaymentCreatePath, maps.Clone(bm).Set(pair.key, pair.value)) == nil {
			t.Error("invalid field", pair.key)
		}
	}
	bm.Set("time_expire", "20261201235959").Set("notify_url", "https://merchant.invalid/pay").Set("combinedpay_data", []gopay.BodyMap{{"huifu_id": "P"}})
	trade, err := tradeRequest(V4TradePaymentCreatePath, bm)
	if err != nil || trade["combinedpay_data"] != `[{"huifu_id":"P"}]` {
		t.Fatal("array must be encoded once", err)
	}
}

func TestTradeSelectors(t *testing.T) {
	q, rf, rq, closeOrder := V4ScanpayQueryPath, V4ScanpayRefundPath, V4ScanpayRefundQueryPath, V2ScanpayCloseQueryPath
	for _, tc := range []struct {
		route  string
		params gopay.BodyMap
		ok     bool
	}{
		{q, gopay.BodyMap{"out_ord_id": "P"}, true},
		{q, gopay.BodyMap{"hf_seq_id": "HF"}, true},
		{q, gopay.BodyMap{"req_date": "20240229", "req_seq_id": "P"}, true},
		{q, gopay.BodyMap{"req_seq_id": "P"}, false},
		{q, gopay.BodyMap{"org_req_date": "20261201", "org_req_seq_id": "P"}, false},
		{q, gopay.BodyMap{"hf_seq_id": "HF", "req_seq_id": "P", "req_date": "20261201"}, false},
		{q, gopay.BodyMap{"out_ord_id": strings.Repeat("a", 33)}, false},
		{rq, gopay.BodyMap{"org_hf_seq_id": "HF"}, true},
		{rq, gopay.BodyMap{"mer_ord_id": "MER", "org_req_date": "20261201"}, true},
		{rq, gopay.BodyMap{"mer_ord_id": "MER"}, false},
		{rq, gopay.BodyMap{"org_hf_seq_id": "HF", "org_req_seq_id": "RF"}, false},
		{rq, gopay.BodyMap{"org_req_seq_id": "RF"}, false},
		{rq, gopay.BodyMap{"req_date": "20261201", "req_seq_id": "PAY"}, false},
		{rf, gopay.BodyMap{"req_date": "20261201", "req_seq_id": "R", "org_party_order_id": "P", "org_req_date": "20261130", "ord_amt": "1.00"}, true},
		{rf, gopay.BodyMap{"req_date": "20261201", "req_seq_id": "R", "org_hf_seq_id": "HF", "org_req_date": "20261130", "trans_amt": "1.00"}, false},
		{rf, gopay.BodyMap{"req_date": "20261201", "req_seq_id": "R", "org_hf_seq_id": "HF", "org_req_date": "20261130", "ord_amt": "0.00"}, false},
		{closeOrder, gopay.BodyMap{"req_date": "20261201", "req_seq_id": "C", "org_hf_seq_id": "H", "org_req_seq_id": "P", "org_req_date": "20261130"}, false},
		{closeOrder, gopay.BodyMap{"req_date": "20261201", "req_seq_id": "C", "org_req_seq_id": "P"}, false},
		{ScanpayQueryPath, gopay.BodyMap{"req_seq_id": "P"}, false},
	} {
		if err := ValidateTradeRequest(tc.route, tc.params.Set("huifu_id", "M")); (err == nil) != tc.ok {
			t.Errorf("selector %s: %v", tc.route, err)
		}
	}
}

func TestInvalidTradeStaysOffline(t *testing.T) {
	f := newResponseFixture(t)
	f.SetHttpClient(&http.Client{Transport: huifuRoundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("attempted network before validation")
		return nil, nil
	})})
	for _, path := range []string{V4TradePaymentCreatePath, V4ScanpayQueryPath, V4ScanpayRefundPath, V4ScanpayRefundQueryPath, ScanpayClosePath, V2ScanpayCloseQueryPath} {
		if r, err := f.trade(t.Context(), path, gopay.BodyMap{"huifu_id": "M"}); r != nil || err == nil {
			t.Error("empty trade accepted")
		}
	}
}
