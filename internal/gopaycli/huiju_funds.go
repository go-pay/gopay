package gopaycli

import (
	"context"
	"net/http"

	"github.com/go-pay/gopay/huiju"
)

type fundsEvidence struct {
	State    string `json:"state"`
	Frozen   string `json:"frozenAmount,omitempty"`
	Unfrozen string `json:"unfrozenAmount,omitempty"`
	Refunded string `json:"refundedAmount,omitempty"`
	Fee      string `json:"fee,omitempty"`
}

func (c *call) prepareFunds(alg string) error {
	a := c.args
	tx := a["transaction"]
	if tx != "" && !validID(tx, 50) || c.name == "huiju unfreeze-notify" && tx == "" {
		return invalid("provide the original platform transaction")
	}
	var expected huiju.PlatformRefund
	if c.name == "huiju platform-refund-notify" {
		c.OriginalReference, c.OriginalAmount = c.Reference, a["original-amount"]
		c.Reference = a["refund-no"]
		expected = huiju.PlatformRefund{OrderNo: c.OriginalReference, RefundNo: c.Reference, OrderAmount: c.OriginalAmount, RefundAmount: c.Amount}
		if !validYuan(c.OriginalAmount) || expected.Validate() != nil {
			return invalid("invalid order and refund amounts or references")
		}
	}
	c.execute = func(ctx context.Context, h *http.Client) (evidence, error) {
		client, err := c.aggregateClient(alg, h)
		if err != nil {
			return evidence{}, err
		}
		var data huiju.OrderQueryEvidence
		var status string
		switch c.name {
		case "huiju funds-query":
			data, err = client.QueryFundsDetail(ctx, c.Reference, c.Amount, tx)
			status = data["ra_Status"]
		case "huiju unfreeze-notify":
			data, err = client.VerifyUnfreezeNotifyDetail(ctx, c.body, c.Reference, c.Amount, tx)
			status = huiju.FundsUnfrozen
		case "huiju platform-refund-notify":
			data, err = client.VerifyPlatformRefundNotifyDetail(ctx, c.body, expected)
			status = data["r7_OrderStatus"]
		}
		if err != nil {
			return evidence{}, err
		}
		fields := &fundsEvidence{Frozen: data["r6_FreezeAmount"], Unfrozen: data["r8_UnfreezeAmount"], Refunded: data["r7_RefundAmount"], Fee: data["r5_Fee"]}
		switch status {
		case huiju.FundsUnfrozen:
			fields.State = "unfrozen"
		case huiju.FundsFrozen:
			fields.State = "frozen"
		default:
			return evidence{}, huiju.ErrIdentity
		}
		// r7_OrderStatus 不是退款状态。只报告查证到的资金状态。
		return evidence{Outcome: "observed", Funds: fields, Status: status, ReturnCode: data["rb_Code"], Transaction: data["r3_TrxNo"]}, nil
	}
	return nil
}
