package yeepay_test

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/go-pay/gopay/internal/paytest"
	"github.com/go-pay/gopay/yeepay"
)

func ExampleValidateCashierOrder() {
	order := yeepay.Order{OrderID: "DEMO_01", Amount: "0.01", GoodsName: "图书", NotifyURL: "https://shop.invalid/pay"}
	fmt.Println(yeepay.ValidateCashierOrder(order) == nil)
	// Output: true
}

func TestQueryContract(t *testing.T) {
	keys := paytest.NewKeys(t)
	client, err := yeepay.NewClient("APP", "M", "P", keys.MerchantPrivate, keys.PlatformPublic, "https://gateway.invalid/yop-center")
	if err != nil {
		t.Fatal(err)
	}
	original := paytest.Query{Merchant: "M", Order: "ORDER", Transaction: "TX", Amount: "1.23", Status: "SUCCESS"}
	paytest.RunQuery(t, paytest.Contract{
		Original: original, Pending: "PROCESSING", Failed: "FAIL", OtherAmount: "1.24",
		Lookup: func(ctx context.Context, h *http.Client) (*paytest.Query, error) {
			c, err := client.WithHttpClient(h)
			if err != nil {
				return nil, err
			}
			v, err := c.QueryOrderDetail(ctx, original.Order, original.Amount)
			if v == nil {
				return nil, err
			}
			if v.UniqueOrderNo != original.Transaction {
				return nil, yeepay.ErrIdentity
			}
			return &paytest.Query{Merchant: v.MerchantNo, Order: v.OrderID, Transaction: v.UniqueOrderNo, Amount: v.OrderAmount.String(), Status: v.Status}, err
		},
		Respond: func(t *testing.T, r *http.Request, v paytest.Case) *http.Response {
			if r.Method != "GET" || r.URL.Path != "/yop-center/rest/v1.0/trade/order/query" || r.URL.Query().Get("merchantNo") != "M" || r.URL.Query().Get("orderId") != "ORDER" || r.Header.Get("Authorization") == "" {
				t.Fatal("unexpected YOP request")
			}
			body := fmt.Sprintf(`{"state":"SUCCESS","result":{"code":"OPR00000","merchantNo":"%s","parentMerchantNo":"P","orderId":"%s","orderAmount":%s,"uniqueOrderNo":"%s","status":"%s"}}`, v.Merchant, v.Order, v.Amount, v.Transaction, v.Status)
			if v.Duplicate {
				body = strings.Replace(body, `"orderId":`, `"orderId":"DUP","orderId":`, 1)
			}
			sign := keys.SignSHA256(t, body, base64.RawURLEncoding, v.BadSign)
			if v.AlterAmount {
				body = strings.Replace(body, "1.23", "1.24", 1)
			}
			response := paytest.Reply(r, body)
			if !v.OmitSign {
				response.Header.Set("X-Yop-Sign", sign)
			}
			return response
		},
	})
}
