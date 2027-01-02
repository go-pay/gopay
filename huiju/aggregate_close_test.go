package huiju

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestAggregateCloseOriginalSignedRequest(t *testing.T) {
	for _, tc := range []string{"ok", "unsigned", "wrong order", "refused", "cancelled"} {
		t.Run(tc, func(t *testing.T) {
			c := New("M", "fixture", true)
			calls := 0
			c.SetHTTPClient(&http.Client{Transport: queryFixtureTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.Method != http.MethodPost || r.URL.String() != "https://trade.joinpay.com/tradeRt/closeOrder" || r.ParseForm() != nil {
					t.Fatal("unexpected close request")
				}
				if len(r.PostForm) != 5 || r.FormValue("p0_Version") != "1.0" || r.FormValue("p1_MerchantNo") != "M" || r.FormValue("p2_OrderNo") != "X" || r.FormValue("p3_FrpCode") != "ALIPAY_NATIVE" || r.FormValue("hmac") != orderQueryDigest("1.0MXALIPAY_NATIVEfixture") {
					t.Fatal("wrong request identity")
				}
				no, code := "X", "100"
				if tc == "wrong order" {
					no = "other"
				}
				if tc == "refused" {
					code = "101"
				}
				signature := orderQueryDigest("1.0M" + no + code + "fixture")
				if tc == "unsigned" {
					signature = ""
				}
				data := `{"r0_Version":"1.0","r1_MerchantNo":"M","r2_OrderNo":"` + no + `","ra_Code":"` + code + `","hmac":"` + signature + `"}`
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data))}, nil
			})})
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tc == "cancelled" {
				cancel()
			}
			err := c.AggregateClose(ctx, "X", "ALIPAY_NATIVE")
			if (err == nil) != (tc == "ok") || (tc == "cancelled" && calls != 0) || (tc != "cancelled" && calls != 1) {
				t.Fatalf("unexpected result calls=%d err=%v", calls, err)
			}
			if err := c.AggregateClose(ctx, "", ""); err == nil {
				t.Fatal("missing order accepted")
			}
		})
	}
}

func TestAggregateCloseWithTradeUsesTradeRTForUnionPay(t *testing.T) {
	c := New("M", "fixture", true)
	c.SetHTTPClient(&http.Client{Transport: queryFixtureTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != "https://trade.joinpay.com/tradeRt/closeOrder" || r.ParseForm() != nil {
			t.Fatal("unexpected close request")
		}
		if r.FormValue("p3_FrpCode") != TradeType_Unionpay_Cashier || r.FormValue("p4_TrxNo") != "JP123" || r.FormValue("hmac") != orderQueryDigest("1.0MORDERUNIONPAY_SYTJP123fixture") {
			t.Fatal("wrong trade close identity")
		}
		data := `{"r0_Version":"1.0","r1_MerchantNo":"M","r2_OrderNo":"ORDER","r3_FrpCode":"UNIONPAY_SYT","ra_Code":"100","rb_CodeMsg":"accepted","hmac":"` + orderQueryDigest("1.0MORDERUNIONPAY_SYT100acceptedfixture") + `"}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data))}, nil
	})})
	if err := c.AggregateCloseWithTrade(context.Background(), "ORDER", TradeType_Unionpay_Cashier, "JP123"); err != nil {
		t.Fatal(err)
	}
	if err := c.AggregateCloseWithTrade(context.Background(), "ORDER", TradeType_Unionpay_Cashier, ""); err == nil {
		t.Fatal("empty platform trade accepted")
	}
}
