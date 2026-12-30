package huiju

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func legacyResponseBody(fields []string, values map[string]string) string {
	var signed strings.Builder
	for _, field := range fields {
		signed.WriteString(values[field])
	}
	values["hmac"] = unionFixtureSign(signed.String())
	body, _ := json.Marshal(values)
	return string(body)
}

func TestLegacyUniPayUsesFixedRequestSignatureAndVerifiedResponse(t *testing.T) {
	client := New("M", "fixture-secret", true)
	client.SetHTTPClient(&http.Client{Transport: queryFixtureTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path != "/trade/uniPayApi.action" || req.ParseForm() != nil {
			t.Fatal("unexpected legacy prepay request")
		}
		want := unionFixtureSign("2.6MORDER0.501商品描述WEIXIN_NATIVEREPORT")
		if !strings.EqualFold(req.PostForm.Get("hmac"), want) {
			t.Fatalf("legacy prepay signature mismatch: got=%s want=%s", req.PostForm.Get("hmac"), want)
		}
		values := map[string]string{
			"r0_Version": "2.6", "r1_MerchantNo": "M", "r2_OrderNo": "ORDER", "r3_Amount": "0.50", "r4_Cur": "1",
			"r6_FrpCode": TradeType_Wx_Native, "r7_TrxNo": "JP", "ra_Code": "100", "rc_Result": "ticket",
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(legacyResponseBody(unionPrepayFields, values))), Request: req}, nil
	})})

	result, err := client.UniPayApi(BodyMap{
		"p2_OrderNo": "ORDER", "p3_Amount": "0.50", "p4_Cur": "1", "p5_ProductName": "商品", "p6_ProductDesc": "描述",
		"q1_FrpCode": TradeType_Wx_Native, "qa_TradeMerchantNo": "REPORT",
	})
	if err != nil || result == nil || result.R2OrderNo != "ORDER" || result.R7TrxNo != "JP" {
		t.Fatalf("legacy prepay failed: result=%+v err=%v", result, err)
	}
}

func TestLegacyRefundAndQueriesUseTheirOwnResponseFieldOrders(t *testing.T) {
	client := New("M", "fixture-secret", true)
	client.SetHTTPClient(&http.Client{Transport: queryFixtureTransport(func(req *http.Request) (*http.Response, error) {
		if req.ParseForm() != nil {
			t.Fatal("legacy form parsing failed")
		}
		var body string
		switch req.URL.Path {
		case "/trade/refund.action":
			if !strings.EqualFold(req.PostForm.Get("hmac"), unionFixtureSign("MORDERREF0.10")) {
				t.Fatalf("legacy refund request signature mismatch: got=%s", req.PostForm.Get("hmac"))
			}
			body = legacyResponseBody(legacyRefundResponseFields, map[string]string{
				"r0_Version": "2.3", "r1_MerchantNo": "M", "r2_OrderNo": "ORDER", "r3_RefundOrderNo": "REF", "r4_RefundAmount": "0.10",
				"ra_Status": "100", "rb_Code": "100", "rc_CodeMsg": "",
			})
		case "/trade/queryOrder.action":
			if !strings.EqualFold(req.PostForm.Get("hmac"), unionFixtureSign("MORDER")) {
				t.Fatal("legacy order query request signature mismatch")
			}
			body = legacyResponseBody(legacyOrderQueryResponseFields, map[string]string{
				"r0_Version": "2.6", "r1_MerchantNo": "M", "r2_OrderNo": "ORDER", "r3_Amount": "0.10", "r4_Cur": "1",
				"r6_Status": "100", "r7_TrxNo": "JP", "ra_PayTime": "2026-12-28 10:00:00",
			})
		case "/trade/queryRefund.action":
			if !strings.EqualFold(req.PostForm.Get("hmac"), unionFixtureSign("MREF")) {
				t.Fatal("legacy refund query request signature mismatch")
			}
			body = legacyResponseBody(legacyRefundQueryResponseFields, map[string]string{
				"r0_Version": "2.4", "r1_MerchantNo": "M", "r2_OrderNo": "ORDER", "r3_RefundOrderNo": "REF", "r4_RefundAmount": "0.10",
				"r5_RefundTrxNo": "JR", "ra_Status": "100", "rb_Code": "100", "rc_CodeMsg": "",
			})
		default:
			t.Fatalf("unexpected legacy path %s", req.URL.Path)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
	})})

	refund, err := client.Refund(BodyMap{"p2_OrderNo": "ORDER", "p3_RefundOrderNo": "REF", "p4_RefundAmount": "0.10"})
	if err != nil || refund == nil || !refund.Success() {
		t.Fatalf("legacy refund failed: result=%+v err=%v", refund, err)
	}
	if _, err = client.QueryOrder(BodyMap{"p2_OrderNo": "ORDER"}); err != nil {
		t.Fatalf("legacy order query failed: %v", err)
	}
	if _, err = client.QueryRefund(BodyMap{"p2_RefundOrderNo": "REF"}); err != nil {
		t.Fatalf("legacy refund query failed: %v", err)
	}
}

func TestLegacyRefundQueryRejectsSignedForeignRefund(t *testing.T) {
	client := New("M", "fixture-secret", true)
	client.SetHTTPClient(&http.Client{Transport: queryFixtureTransport(func(req *http.Request) (*http.Response, error) {
		values := map[string]string{
			"r0_Version": "2.4", "r1_MerchantNo": "M", "r2_OrderNo": "ORDER", "r3_RefundOrderNo": "OTHER", "r4_RefundAmount": "0.10",
			"r5_RefundTrxNo": "JR", "ra_Status": "100", "rb_Code": "100", "rc_CodeMsg": "",
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(legacyResponseBody(legacyRefundQueryResponseFields, values))), Request: req}, nil
	})})
	if _, err := client.QueryRefund(BodyMap{"p2_RefundOrderNo": "REF"}); err == nil {
		t.Fatal("signed foreign refund was accepted")
	}
}
