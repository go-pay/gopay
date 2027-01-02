package huifu

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/go-pay/gopay"
	"github.com/huifurepo/bspay-go-sdk/BsPaySdk"
)

func TestVersionedTradeRoutes(t *testing.T) {
	f := newResponseFixture(t)
	type execute func(context.Context, gopay.BodyMap) (*Response, error)
	for _, tc := range []struct {
		name, path string
		run        execute
		input      gopay.BodyMap
		expected   string
		data       string
	}{
		{"create", "/v4/trade/payment/create", f.V4TradePaymentCreate,
			gopay.BodyMap{"req_date": "20261201", "req_seq_id": "PAY", "huifu_id": "STORE", "goods_desc": "商品", "trans_amt": "1.23", "trade_type": "T_MINIAPP", "method_expand": gopay.BodyMap{"sub_openid": "TEST", "sub_appid": "APP"}},
			`{"goods_desc":"商品","huifu_id":"STORE","method_expand":"{\"sub_appid\":\"APP\",\"sub_openid\":\"TEST\"}","req_date":"20261201","req_seq_id":"PAY","trade_type":"T_MINIAPP","trans_amt":"1.23"}`,
			`{"huifu_id":"STORE","req_date":"20261201","req_seq_id":"PAY","trans_stat":"P","resp_code":"00000100","pay_info":"demo"}`},
		{"query", "/v4/trade/payment/scanpay/query", f.V4ScanpayQuery,
			gopay.BodyMap{"huifu_id": "STORE", "req_date": "20261201", "req_seq_id": "PAY"},
			`{"huifu_id":"STORE","req_date":"20261201","req_seq_id":"PAY"}`,
			`{"huifu_id":"STORE","req_date":"20261201","req_seq_id":"PAY","hf_seq_id":"HP","trans_amt":"1.23","trans_stat":"S","resp_code":"00000000"}`},
		{"refund", "/v4/trade/payment/scanpay/refund", f.V4ScanpayRefund,
			gopay.BodyMap{"huifu_id": "STORE", "req_date": "20261202", "req_seq_id": "REF", "org_req_date": "20261201", "org_req_seq_id": "PAY", "ord_amt": "0.11"},
			`{"huifu_id":"STORE","ord_amt":"0.11","org_req_date":"20261201","org_req_seq_id":"PAY","req_date":"20261202","req_seq_id":"REF"}`,
			`{"huifu_id":"STORE","req_date":"20261202","req_seq_id":"REF","org_req_date":"20261201","org_req_seq_id":"PAY","ord_amt":"0.11","trans_stat":"P","resp_code":"00000100"}`},
		{"refund-query", "/v4/trade/payment/scanpay/refundquery", f.V4ScanpayRefundQuery,
			gopay.BodyMap{"huifu_id": "STORE", "org_req_date": "20261202", "org_req_seq_id": "REF"},
			`{"huifu_id":"STORE","org_req_date":"20261202","org_req_seq_id":"REF"}`,
			`{"huifu_id":"STORE","org_req_date":"20261202","org_req_seq_id":"REF","org_hf_seq_id":"HR","ord_amt":"0.11","actual_ref_amt":"0.10","trans_stat":"I","resp_code":"00000000"}`},
		{"close", "/v2/trade/payment/scanpay/close", f.V2ScanpayClose,
			gopay.BodyMap{"huifu_id": "STORE", "req_date": "20261202", "req_seq_id": "CLOSE", "org_req_date": "20261201", "org_hf_seq_id": "HP"},
			`{"huifu_id":"STORE","org_hf_seq_id":"HP","org_req_date":"20261201","req_date":"20261202","req_seq_id":"CLOSE"}`,
			`{"huifu_id":"STORE","req_date":"20261202","req_seq_id":"CLOSE","org_req_date":"20261201","org_hf_seq_id":"HP","trans_stat":"P","org_trans_stat":"P","resp_code":"00000000"}`},
		{"close-query", "/v2/trade/payment/scanpay/closequery", f.V2ScanpayCloseQuery,
			gopay.BodyMap{"huifu_id": "STORE", "req_date": "20261202", "req_seq_id": "CQ", "org_req_date": "20261201", "org_req_seq_id": "PAY"},
			`{"huifu_id":"STORE","org_req_date":"20261201","org_req_seq_id":"PAY","req_date":"20261202","req_seq_id":"CQ"}`,
			`{"huifu_id":"STORE","req_date":"20261202","req_seq_id":"CQ","org_req_date":"20261201","org_req_seq_id":"PAY","trans_stat":"S","org_trans_stat":"F","resp_code":"00000000"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before, _ := json.Marshal(tc.input)
			calls := 0
			f.SetHttpClient(&http.Client{Transport: huifuRoundTripFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.Method != "POST" || r.URL.String() != TestBaseURL+tc.path {
					t.Fatal("wrong trade route")
				}
				var req struct {
					Data json.RawMessage
					Sign string
				}
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Fatal(err)
				}
				if string(req.Data) != tc.expected {
					t.Error("unexpected trade parameters", string(req.Data))
				}
				if ok, err := BsPaySdk.SignVerify(req.Sign, string(req.Data), f.signer); !ok || err != nil {
					t.Error("trade signature rejected")
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(f.reply(t, tc.data)))), Request: r}, nil
			})})
			if err := ValidateTradeRequest(tc.path, tc.input); err != nil || calls != 0 {
				t.Fatal("validation should stay offline", err)
			}
			r, err := tc.run(t.Context(), tc.input)
			if err != nil || calls != 1 || string(r.DataRaw) != tc.data {
				t.Fatal("wrong response or retry", err)
			}
			after, _ := json.Marshal(tc.input)
			if string(before) != string(after) {
				t.Error("caller payload changed")
			}
		})
	}
}

func TestTradeResponseEvidence(t *testing.T) {
	for _, tc := range []struct {
		route      string
		want, data map[string]any
		valid      bool
	}{
		{V4ScanpayQueryPath, map[string]any{"huifu_id": "M", "req_seq_id": "R"}, map[string]any{"huifu_id": "M", "req_date": "20261201", "org_req_seq_id": "R", "trans_amt": "1.00"}, false},
		{V4ScanpayQueryPath, map[string]any{"huifu_id": "M"}, map[string]any{"huifu_id": "M", "req_date": "20261131", "trans_amt": "1.00"}, false},
		{V4ScanpayQueryPath, map[string]any{"huifu_id": "M", "out_ord_id": "CORRECT"}, map[string]any{"huifu_id": "M", "out_ord_id": "OTHER", "req_date": "20261130", "trans_amt": "1.00"}, false},
		{V4ScanpayQueryPath, map[string]any{"huifu_id": "M"}, map[string]any{"huifu_id": "M", "req_date": "20261130", "trans_amt": "-1.00"}, false},
		{V4ScanpayQueryPath, map[string]any{"huifu_id": "M"}, map[string]any{"huifu_id": "M", "req_date": "20261130", "trans_amt": "1.00", "trans_stat": "X"}, false},
		{V4TradePaymentCreatePath, map[string]any{"huifu_id": "M"}, map[string]any{"huifu_id": "M", "req_date": "20261130"}, false},
		{V4ScanpayRefundPath, map[string]any{"huifu_id": "M"}, map[string]any{"huifu_id": "X"}, false},
		{V4ScanpayRefundQueryPath, map[string]any{"huifu_id": "M", "org_hf_seq_id": "H"}, map[string]any{"huifu_id": "M", "org_hf_seq_id": "H", "trans_amt": "0.11"}, false},
		{V4ScanpayRefundQueryPath, map[string]any{"huifu_id": "M", "org_hf_seq_id": "H"}, map[string]any{"huifu_id": "M", "org_hf_seq_id": "H", "ord_amt": "0.11", "trans_stat": "I"}, true},
		{V2ScanpayCloseQueryPath, map[string]any{"huifu_id": "M"}, map[string]any{"huifu_id": "M", "req_date": "20261202", "req_seq_id": "C", "org_req_date": "20261201", "org_trans_stat": "S"}, false},
	} {
		tc.data["resp_code"] = "00000000"
		err := checkTradeResponse(tc.route, tc.want, &Response{Data: tc.data})
		if (err == nil) != tc.valid {
			t.Error("wrong evidence result", tc.route, err)
		}
	}
	if checkTradeResponse(V4ScanpayQueryPath, nil, &Response{Data: map[string]any{"resp_code": "23000000"}}) != nil {
		t.Error("signed rejection discarded")
	}
}
