package huiju

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestAggregatePrepayAndQueryUseCurrentTradeRTContract(t *testing.T) {
	client := New("merchant", "fixture-secret", true)
	client.SetHTTPClient(&http.Client{Transport: queryFixtureTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host != "trade.joinpay.com" || req.Method != http.MethodPost {
			t.Fatalf("unexpected aggregate request: %s %s", req.Method, req.URL)
		}
		if err := req.ParseForm(); err != nil {
			t.Fatal(err)
		}
		var payload map[string]any
		var signed string
		switch req.URL.Path {
		case "/tradeRt/uniPay":
			if req.PostForm.Get("p0_Version") != "2.6" || req.PostForm.Get("p1_MerchantNo") != "merchant" {
				t.Fatal("aggregate prepay did not inject current version and merchant")
			}
			if req.PostForm.Get("q1_FrpCode") != TradeType_Unionpay_Cashier {
				t.Fatal("aggregate prepay lost product")
			}
			if !strings.EqualFold(req.PostForm.Get("hmac"), unionFixtureSign("2.6merchantORDER0.501商品描述https://callback.invalid/payUNIONPAY_SYTregistered")) {
				t.Fatalf("aggregate prepay signature mismatch: got=%s", req.PostForm.Get("hmac"))
			}
			signed = "2.6merchantORDER0.501" + TradeType_Unionpay_Cashier + "JP123100000123456789"
			payload = map[string]any{
				"r0_Version": "2.6", "r1_MerchantNo": "merchant", "r2_OrderNo": "ORDER",
				"r3_Amount": "0.50", "r4_Cur": "1", "r5_Mp": "", "r6_FrpCode": TradeType_Unionpay_Cashier,
				"r7_TrxNo": "JP123", "r8_MerchantBankCode": "", "r9_SubMerchantNo": "", "ra_Code": 100,
				"rb_CodeMsg": "", "rc_Result": "000123456789", "rd_Pic": "",
			}
		case "/tradeRt/queryOrder":
			if !strings.EqualFold(req.PostForm.Get("hmac"), unionFixtureSign("2.6merchantORDER")) {
				t.Fatal("aggregate query signature mismatch")
			}
			signed = "2.6merchantORDER0.50JP123100100"
			payload = map[string]any{
				"r0_Version": "2.6", "r1_MerchantNo": "merchant", "r2_OrderNo": "ORDER",
				"r3_Amount": "0.50", "r5_TrxNo": "JP123", "ra_Status": "100", "rb_Code": "100",
			}
		default:
			t.Fatalf("unexpected tradeRt path %s", req.URL.Path)
		}
		payload["hmac"] = unionFixtureSign(signed)
		body, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(string(body)))}, nil
	})})

	prepay, err := client.AggregatePrepay(context.Background(), BodyMap{
		"p2_OrderNo": "ORDER", "p3_Amount": "0.50", "p4_Cur": "1", "p5_ProductName": "商品",
		"p6_ProductDesc": "描述", "p9_NotifyUrl": "https://callback.invalid/pay", "q1_FrpCode": TradeType_Unionpay_Cashier, "qa_TradeMerchantNo": "registered",
	})
	if err != nil || prepay["r2_OrderNo"] != "ORDER" {
		t.Fatalf("aggregate prepay failed: %v", err)
	}
	query, err := client.AggregateQuery(context.Background(), "ORDER")
	if err != nil || query["r2_OrderNo"] != "ORDER" {
		t.Fatalf("aggregate query failed: %v", err)
	}
}
