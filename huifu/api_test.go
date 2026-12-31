package huifu

import (
	"context"
	"errors"
	"testing"
)

func TestBusiOpen(t *testing.T) {
	f := newResponseFixture(t)
	const card = `{"card_type":"1","card_no":"FIXTURE"}`
	req := BusiOpenRequest{ReqDate: "20261201", ReqSeqId: "OPEN01", HuifuId: "USER", UpperHuifuId: "PARENT", ExtendInfos: map[string]any{"card_info": card}}
	gateway := func(reply string) *Client {
		return f.withGateway(t, "/v2/user/busi/open", reply, func(d map[string]any) {
			if d["req_date"] != req.ReqDate || d["req_seq_id"] != req.ReqSeqId || d["huifu_id"] != "USER" || d["upper_huifu_id"] != "PARENT" || d["card_info"] != card || d["card_no"] != nil || d["extend_infos"] != nil {
				t.Fatal("unexpected user identity or card fields")
			}
		})
	}
	c := gateway(`{"huifu_id":"USER","req_seq_id":"OPEN01","resp_code":"00000000","token_no":"TOKEN"}`)
	r, err := c.BusiOpen(t.Context(), req)
	if err != nil || !r.IsAccepted() || r.DataString("token_no") != "TOKEN" {
		t.Fatalf("open response: %v", err)
	}
	for _, reply := range []string{`{"huifu_id":"PARENT","resp_code":"00000000"}`, `{"req_seq_id":"OTHER","resp_code":"00000000"}`} {
		if r, err := gateway(reply).BusiOpen(t.Context(), req); r != nil || err == nil {
			t.Fatal("accepted another user or request")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if r, err := c.BusiOpen(ctx, req); r != nil || !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation lost")
	}
	req.ExtendInfos["huifu_id"] = "OTHER"
	if r, err := c.BusiOpen(t.Context(), req); r != nil || err == nil {
		t.Fatal("allowed identity replacement")
	}
}

// 固定接口路径和关键定位字段，避免不同网关版本或不同产品相互替代。
func TestTypedGatewayRoutes(t *testing.T) {
	f := newResponseFixture(t)
	for _, tc := range []struct {
		path, field, want string
		send              func(*Client) (*Response, error)
	}{
		{"/v3/trade/payment/scanpay/query", "org_req_seq_id", "ORDER", func(c *Client) (*Response, error) {
			return c.ScanpayQuery(t.Context(), ScanpayQueryRequest{HuifuId: "MERCHANT", OrgReqDate: "20261201", OrgReqSeqId: "ORDER"})
		}},
		{"/v3/trade/payment/scanpay/refund", "org_hf_seq_id", "HF", func(c *Client) (*Response, error) {
			return c.ScanpayRefund(t.Context(), ScanpayRefundRequest{HuifuId: "MERCHANT", ReqDate: "20261209", ReqSeqId: "REFUND", OrdAmt: "0.01", OrgReqDate: "20261201", ExtendInfos: map[string]any{"org_hf_seq_id": "HF"}})
		}},
		{"/v3/trade/payment/scanpay/refundquery", "org_req_seq_id", "REFUND", func(c *Client) (*Response, error) {
			return c.ScanpayRefundQuery(t.Context(), ScanpayRefundQueryRequest{HuifuId: "MERCHANT", OrgReqDate: "20261209", OrgReqSeqId: "REFUND"})
		}},
		{"/v2/trade/payment/scanpay/close", "org_req_seq_id", "ORDER", func(c *Client) (*Response, error) {
			return c.ScanpayClose(t.Context(), ScanpayCloseRequest{HuifuId: "MERCHANT", ReqDate: "20261202", ReqSeqId: "CLOSE", OrgReqDate: "20261201", ExtendInfos: map[string]any{"org_req_seq_id": "ORDER"}})
		}},
		{"/v2/trade/onlinepayment/query", "pay_type", "QUICK_PAY", func(c *Client) (*Response, error) {
			return c.OnlinePaymentQuery(t.Context(), OnlinePaymentQueryRequest{HuifuId: "MERCHANT", OrgReqDate: "20261201", OrgReqSeqId: "QUICK", PayType: "QUICK_PAY"})
		}},
		{"/v2/trade/onlinepayment/quickpay/frontpay", "trans_amt", "0.01", func(c *Client) (*Response, error) {
			return c.QuickpayFrontpay(t.Context(), QuickpayFrontpayRequest{HuifuId: "MERCHANT", ReqDate: "20261201", ReqSeqId: "FRONT", TransAmt: "0.01", NotifyUrl: "https://example.invalid/notify"})
		}},
		{"/v3/trade/onlinepayment/quickpay/smssend", "card_bind_id", "BIND", func(c *Client) (*Response, error) {
			return c.QuickpaySmsSend(t.Context(), QuickpaySmsSendRequest{HuifuId: "MERCHANT", ReqDate: "20261201", ReqSeqId: "QUICK", CardBindId: "BIND", UserHuifuId: "USER", TransAmt: "1.20"})
		}},
		{"/v3/trade/onlinepayment/quickpay/pay", "req_seq_id", "QUICK", func(c *Client) (*Response, error) {
			return c.QuickpayPay(t.Context(), QuickpayPayRequest{HuifuId: "MERCHANT", ReqDate: "20261201", ReqSeqId: "QUICK", SmsCode: "123456"})
		}},
		{"/v2/user/basicdata/indv", "cert_validity_type", "1", func(c *Client) (*Response, error) {
			return c.IndividualBasicData(t.Context(), IndividualBasicDataRequest{ReqDate: "20261201", ReqSeqId: "APPLY", CertValidityType: "1"})
		}},
	} {
		t.Run(tc.path, func(t *testing.T) {
			c := f.withGateway(t, tc.path, `{"resp_code":"00000000"}`, func(d map[string]any) {
				if d[tc.field] != tc.want || d["extend_infos"] != nil {
					t.Fatalf("invalid %s", tc.field)
				}
			})
			r, err := tc.send(c)
			if err != nil || !r.IsAccepted() || len(r.DataRaw) == 0 || r.Sign == "" {
				t.Fatalf("response verification failed: %v", err)
			}
		})
	}
}
