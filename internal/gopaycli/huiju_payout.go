package gopaycli

import (
	"context"
	"net/http"

	"github.com/go-pay/gopay/huiju"
)

func prepareLegacyPayout(c *call) error {
	if err := c.legacyMerchant(); err != nil {
		return err
	}
	a := c.args
	c.Reference, c.Amount, c.Unit = a["order-no"], a["amount"], "yuan"
	fields, err := c.textFields("tradeMerchantNo receiverAccountNoEnc receiverNameEnc")
	if err != nil {
		return err
	}
	original := huiju.LegacyPayoutOrder{MerchantOrderNo: c.Reference, TradeMerchantNo: fields["tradeMerchantNo"], PlatformSerialNo: a["transaction"],
		ReceiverAccountNoEnc: fields["receiverAccountNoEnc"], ReceiverNameEnc: fields["receiverNameEnc"], PaidAmount: c.Amount}
	if !validYuan(c.Amount) || a["transaction"] != "" && !validID(a["transaction"], 64) || original.Validate() != nil {
		return invalid("invalid original legacy payout")
	}
	c.execute = func(ctx context.Context, h *http.Client) (evidence, error) {
		client, err := c.legacyClient(h)
		if err != nil {
			return evidence{}, err
		}
		var v *huiju.LegacyPayoutResult
		if c.kind == verify {
			v, err = client.VerifyLegacyPayoutNotifyDetail(c.notice, original)
		} else {
			v, err = client.QueryLegacyPayoutDetail(ctx, original)
		}
		if err != nil {
			return evidence{}, err
		}
		ev := evidence{Status: v.Status, Transaction: v.PlatformSerialNo, ReturnCode: v.ErrorCode, Fee: v.Fee}
		switch v.Status {
		case "205":
			ev.Outcome = "succeeded"
		case "204":
			ev.Outcome = "failed"
		case "208":
			ev.Outcome = "cancelled"
		case "201", "202", "203", "210", "211", "212", "213":
			ev.Outcome = "pending"
			// 214 只表示未查到，交由命令入口按未知结果处理。
		}
		return ev, nil
	}
	return nil
}
