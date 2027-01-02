package huiju_test

import (
	"context"
	"crypto/md5"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/go-pay/gopay/huiju"
	"github.com/go-pay/gopay/internal/paytest"
)

func ExampleAggregateOrder_Validate() {
	order := huiju.AggregateOrder{OrderNo: "DEMO_01", Amount: "0.01", FrpCode: "WEIXIN_NATIVE"}
	fmt.Println(order.Validate() == nil)
	// Output: true
}

func TestQueryContract(t *testing.T) {
	const key = "offline-demo-only"
	signing, err := huiju.NewAggregateMD5(key)
	if err != nil {
		t.Fatal(err)
	}
	original := paytest.Query{Merchant: "M", Order: "ORDER", Transaction: "TX", Amount: "1.23", Status: "100"}
	paytest.RunQuery(t, paytest.Contract{
		Original: original, Pending: "102", Failed: "101", OtherAmount: "1.24",
		Lookup: func(ctx context.Context, h *http.Client) (*paytest.Query, error) {
			client, err := huiju.NewAggregateClient(original.Merchant, signing, h)
			if err != nil {
				return nil, err
			}
			v, err := client.AggregateQueryDetail(ctx, huiju.AggregateOrder{OrderNo: original.Order, TrxNo: original.Transaction, Amount: original.Amount, FrpCode: "WEIXIN_NATIVE"})
			if v == nil {
				return nil, err
			}
			return &paytest.Query{Merchant: v["r1_MerchantNo"], Order: v["r2_OrderNo"], Transaction: v["r5_TrxNo"], Amount: v["r3_Amount"], Status: v["ra_Status"]}, err
		},
		Respond: func(t *testing.T, r *http.Request, v paytest.Case) *http.Response {
			if r.Method != "POST" || r.URL.Path != "/tradeRt/queryOrder" || r.ParseForm() != nil || r.PostForm.Get("p2_OrderNo") != "ORDER" ||
				!strings.EqualFold(r.PostForm.Get("hmac"), fmt.Sprintf("%x", md5.Sum([]byte("2.6MORDER"+key)))) {
				t.Fatal("unexpected aggregate request")
			}
			// 独立按文档签名位置构造原文，不调用生产字段表。
			source := "2.6" + v.Merchant + v.Order + v.Amount + v.Transaction + "WEIXIN_NATIVE" + v.Status + "100"
			if v.BadSign {
				source += "different"
			}
			signature := fmt.Sprintf("%x", md5.Sum([]byte(source+key)))
			if v.OmitSign {
				signature = ""
			}
			if v.AlterAmount {
				v.Amount = "1.24"
			}
			body := fmt.Sprintf(`{"r0_Version":"2.6","r1_MerchantNo":"%s","r2_OrderNo":"%s","r3_Amount":%s,"r5_TrxNo":"%s","r8_FrpCode":"WEIXIN_NATIVE","ra_Status":"%s","rb_Code":"100","hmac":"%s"}`, v.Merchant, v.Order, v.Amount, v.Transaction, v.Status, signature)
			if v.Duplicate {
				body = strings.Replace(body, "{", `{"r2_OrderNo":"DUP",`, 1)
			}
			return paytest.Reply(r, body)
		},
	})
}
