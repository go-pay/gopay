package huiju

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

func unionFixtureSign(s string) string {
	sum := md5.Sum([]byte(s + "fixture-secret"))
	return hex.EncodeToString(sum[:])
}

func TestUnionAppOriginalQueryAndRefund(t *testing.T) {
	client := New("merchant", "fixture-secret", true)
	product := TradeType_Unionpay_App
	client.SetHTTPClient(&http.Client{Transport: queryFixtureTransport(func(req *http.Request) (*http.Response, error) {
		if err := req.ParseForm(); err != nil {
			t.Fatal(err)
		}
		if req.URL.Host != "trade.joinpay.com" {
			t.Fatal("unapproved fixture destination")
		}
		form := req.PostForm
		var payload map[string]any
		var input, output string
		switch req.URL.Path {
		case "/tradeRt/queryOrder":
			input = "2.6merchantORDER"
			output = "2.6merchantORDER8.09JP" + product + "1001002026-12-10 10:00:00"
			payload = map[string]any{"r0_Version": "2.6", "r1_MerchantNo": "merchant", "r2_OrderNo": "ORDER", "r3_Amount": "8.09", "r5_TrxNo": "JP", "r8_FrpCode": product, "ra_Status": "100", "rb_Code": "100", "rf_PayTime": "2026-12-10 10:00:00"}
		case "/tradeRt/refund":
			input = "2.4merchantORDERREF0.10原路退款"
			output = "2.3merchantORDERREF0.10JR100100"
			payload = map[string]any{"r0_Version": "2.3", "r1_MerchantNo": "merchant", "r2_OrderNo": "ORDER", "r3_RefundOrderNo": "REF", "r4_RefundAmount": "0.10", "r5_RefundTrxNo": "JR", "ra_Status": "100", "rb_Code": "100"}
		case "/tradeRt/queryRefund":
			input = "2.4merchantREF"
			output = "2.4merchantREF0.10JR2026-12-10 11:00:00100100"
			payload = map[string]any{"r0_Version": "2.4", "r1_MerchantNo": "merchant", "r2_RefundOrderNo": "REF", "r3_RefundAmount": "0.10", "r4_RefundTrxNo": "JR", "r5_RefundCompleteTime": "2026-12-10 11:00:00", "ra_Status": "100", "rb_Code": "100"}
		default:
			t.Fatal("unexpected tradeRt method")
		}
		if !strings.EqualFold(form.Get("hmac"), unionFixtureSign(input)) {
			t.Fatal("incorrect request signature")
		}
		payload["hmac"] = unionFixtureSign(output)
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(raw)))}, nil
	})})
	ctx := context.Background()
	if _, err := client.UnionAppQuery(ctx, "ORDER"); err != nil {
		t.Fatal(err)
	}
	product = TradeType_Unionpay_Cashier
	if _, err := client.UnionAppQueryForProduct(ctx, "ORDER", product); err != nil {
		t.Fatal(err)
	}
	if _, err := client.UnionAppQuery(ctx, "ORDER"); err == nil {
		t.Fatal("cashier query response accepted for a historical App order")
	}
	product = TradeType_Unionpay_App
	if _, err := client.UnionAppQueryForProduct(ctx, "ORDER", TradeType_Unionpay_Cashier); err == nil {
		t.Fatal("historical App query response accepted for a cashier order")
	}
	if _, err := client.AggregateRefund(ctx, "ORDER", "REF", "0.10", "原路退款"); err != nil {
		t.Fatal(err)
	}
	if _, err := client.AggregateRefundQuery(ctx, "REF"); err != nil {
		t.Fatal(err)
	}
}

func TestUnionAppPrepaySignedOriginalAndExactTN(t *testing.T) {
	for _, tc := range []struct {
		name, key string
		value     any
		valid     bool
	}{
		{"current version", "r0_Version", "2.6", true}, {"mobile example", "r0_Version", "1.0", true},
		{"numeric response amount", "r3_Amount", json.Number("0.50"), true},
		{"other order", "r2_OrderNo", "other", false}, {"other merchant", "r1_MerchantNo", "another", false},
		{"different amount", "r3_Amount", "0.01", false}, {"currency", "r4_Cur", "2", false},
		{"historical App product", "r6_FrpCode", TradeType_Unionpay_App, false}, {"missing provider trade", "r7_TrxNo", "", false},
		{"missing TN", "rc_Result", "", false}, {"numeric TN", "rc_Result", json.Number("230019"), false},
		{"URL instead of TN", "rc_Result", "https://fixture.invalid", false}, {"missing signature", "hmac", "", false},
		{"invalid signature", "hmac", "1234", false}, {"not accepted", "ra_Code", "101", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := New("merchant", "fixture-secret", true)
			c.SetHTTPClient(&http.Client{Transport: queryFixtureTransport(func(req *http.Request) (*http.Response, error) {
				if req.URL.String() != "https://trade.joinpay.com/tradeRt/uniPay" || req.Method != "POST" {
					t.Fatalf("wrong prepay endpoint: %v", req.URL)
				}
				if err := req.ParseForm(); err != nil {
					t.Fatal(err)
				}
				b := req.PostForm
				want := unionFixtureSign("2.6merchantORDER0.501商品描述https://callback.invalid/payUNIONPAY_SYTregistered")
				if !strings.EqualFold(b.Get("hmac"), want) || b.Get("qa_TradeMerchantNo") != "registered" || b.Get("q1_FrpCode") != TradeType_Unionpay_Cashier {
					t.Fatal("request deviated from the aggregate signing contract")
				}
				m := map[string]any{"r0_Version": "2.6", "r1_MerchantNo": "merchant", "r2_OrderNo": "ORDER", "r3_Amount": "0.50", "r4_Cur": "1", "r5_Mp": "memo",
					"r6_FrpCode": TradeType_Unionpay_Cashier, "r7_TrxNo": "JP123", "r8_MerchantBankCode": "", "r9_SubMerchantNo": "", "ra_Code": json.Number("100"), "rb_CodeMsg": "", "rc_Result": "000123456789012345678", "rd_Pic": ""}
				m[tc.key] = tc.value
				var signed strings.Builder
				for _, key := range []string{"r0_Version", "r1_MerchantNo", "r2_OrderNo", "r3_Amount", "r4_Cur", "r5_Mp", "r6_FrpCode", "r7_TrxNo", "r8_MerchantBankCode", "r9_SubMerchantNo", "ra_Code", "rb_CodeMsg", "rc_Result", "rd_Pic"} {
					fmt.Fprint(&signed, m[key])
				}
				if tc.key != "hmac" {
					m["hmac"] = unionFixtureSign(signed.String())
				}
				raw, err := json.Marshal(m)
				if err != nil {
					t.Fatal(err)
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(raw)))}, nil
			})})
			res, err := c.UnionAppPrepay(context.Background(), BodyMap{"p2_OrderNo": "ORDER", "p3_Amount": "0.50", "p4_Cur": "1", "p5_ProductName": "商品", "p6_ProductDesc": "描述", "p9_NotifyUrl": "https://callback.invalid/pay", "q1_FrpCode": TradeType_Unionpay_Cashier, "qa_TradeMerchantNo": "registered"})
			if tc.name == "not accepted" {
				var outcome *UnionAppPrepayError
				if !errors.As(err, &outcome) || outcome.Code != "101" || !outcome.OriginalMatched || outcome.Rejected() {
					t.Fatal("ambiguous signed response with a TN must remain unresolved")
				}
			}
			if (err == nil) != tc.valid || tc.valid && res["rc_Result"] != "000123456789012345678" {
				t.Fatalf("unexpected ticket or error %v", err)
			}
		})
	}
}

func TestUnionAppPrepayResponseCodes(t *testing.T) {
	for _, tc := range []struct {
		code, msg                     string
		matched, rejected, processing bool
	}{
		{"10080059", "未开通交易类型", true, true, false}, {"101", "交易失败", true, true, false},
		{"101", "订单重复", true, false, false}, {"102", "订单处理中", true, false, true},
		{"0", "连接超时", true, false, false}, {"10080000", "系统异常", true, false, false},
		{"10084000", "报备商户审核中", false, false, false}, {"999999", "未分类", true, false, false},
	} {
		e := &UnionAppPrepayError{Code: tc.code, Message: tc.msg, OriginalMatched: tc.matched}
		if e.Rejected() != tc.rejected || e.Processing() != tc.processing {
			t.Errorf("code %s: wrong prepayment outcome", tc.code)
		}
	}
}
