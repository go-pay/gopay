package huifu_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/go-pay/gopay/huifu"
	"github.com/go-pay/gopay/internal/paytest"
)

func ExampleScanpayOrder_Validate() {
	original := huifu.ScanpayOrder{HuifuID: "DEMO", ReqDate: "20261201", ReqSeqID: "ORDER01", Amount: "0.01"}
	fmt.Println(original.Validate() == nil)
	// Output: true
}

func TestQueryContract(t *testing.T) {
	keys := paytest.NewKeys(t)
	client, err := huifu.NewClient(huifu.Config{ProductID: "P", SysID: "SYSTEM", HuifuID: "M", BaseURL: "https://gateway.invalid", RsaMerchantPrivateKey: keys.MerchantPrivate, RsaHuifuPublicKey: keys.PlatformPublic})
	if err != nil {
		t.Fatal(err)
	}
	original := paytest.Query{Merchant: "M", Order: "ORDER", Transaction: "TX", Amount: "1.23", Status: "S"}
	paytest.RunQuery(t, paytest.Contract{
		Original: original, Pending: "P", Failed: "F", OtherAmount: "1.24",
		Lookup: func(ctx context.Context, h *http.Client) (*paytest.Query, error) {
			c, err := client.WithHttpClient(h)
			if err != nil {
				return nil, err
			}
			v, err := c.V4ScanpayQueryDetail(ctx, huifu.ScanpayOrder{HuifuID: original.Merchant, ReqDate: "20261201", ReqSeqID: original.Order, HFSeqID: original.Transaction, Amount: original.Amount})
			if v == nil {
				return nil, err
			}
			return &paytest.Query{Merchant: v.DataString("huifu_id"), Order: v.DataString("req_seq_id"), Transaction: v.DataString("hf_seq_id"), Amount: v.DataString("trans_amt"), Status: v.DataString("trans_stat")}, err
		},
		Respond: func(t *testing.T, r *http.Request, v paytest.Case) *http.Response {
			var req struct {
				Data  json.RawMessage
				Sign  string
				SysID string `json:"sys_id"`
			}
			if r.Method != "POST" || r.URL.Path != "/v4/trade/payment/scanpay/query" || json.NewDecoder(r.Body).Decode(&req) != nil ||
				req.Sign == "" || req.SysID != "SYSTEM" || string(req.Data) != `{"huifu_id":"M","req_date":"20261201","req_seq_id":"ORDER"}` {
				t.Fatal("unexpected Huifu request")
			}
			data := fmt.Sprintf(`{"huifu_id":"%s","req_date":"20261201","req_seq_id":"%s","hf_seq_id":"%s","trans_amt":"%s","trans_stat":"%s","resp_code":"00000000"}`, v.Merchant, v.Order, v.Transaction, v.Amount, v.Status)
			if v.Duplicate {
				data = strings.Replace(data, "{", `{"trans_amt":"0.01",`, 1)
			}
			sign := keys.SignSHA256(t, data, base64.StdEncoding, v.BadSign)
			if v.OmitSign {
				sign = ""
			}
			if v.AlterAmount {
				data = strings.Replace(data, "1.23", "1.24", 1)
			}
			return paytest.Reply(r, `{"data":`+data+`,"sign":"`+sign+`","sys_id":"SYSTEM","product_id":"P"}`)
		},
	})
}
