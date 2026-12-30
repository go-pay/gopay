package gopaycli

import (
	"context"
	"net/http"

	"github.com/go-pay/gopay/shouxinyi"
)

func (c *call) prepareWithdraw() error {
	a := c.args
	c.scope = "withdraw"
	c.ExpectedReceivedFen, c.FeeFen = a["received-fen"], a["fee-fen"]
	original := shouxinyi.WithdrawRecord{RequestId: c.Reference, OrderId: a["transaction"], WithdrawAmount: c.Amount, ReceivedAmount: c.ExpectedReceivedFen, DeputeMark: a["depute-mark"]}
	if b := c.attachments["account-file"]; len(b) > 0 {
		source := call{body: b}
		fields, err := source.textFields("accountType accountName bankCardNumberDec bankCode")
		if err != nil {
			return err
		}
		original.AccountType, original.AccountName = fields["accountType"], fields["accountName"]
		original.BankCardNumberDec, original.BankCode = fields["bankCardNumberDec"], fields["bankCode"]
	}
	if err := original.Validate(); err != nil {
		return err
	}
	c.Product = original.DeputeMark
	var req shouxinyi.WithdrawOrder
	if c.kind == submit {
		if len(c.body) > 0 {
			fields, err := shouxinyiInput(c.body, "withdrawAmount", "receivedAmount", "deputeMark", "notifyUrl")
			if err != nil {
				return err
			}
			// 下单不接受结算卡、商户身份、签名和金额覆盖。
			if err := decodeOrderInput(fields, &req); err != nil {
				return err
			}
		}
		req.RequestId, req.NotifyUrl = c.Reference, a["notify-url"]
		req.WithdrawAmount, req.ReceivedAmount, req.DeputeMark = c.Amount, c.ExpectedReceivedFen, original.DeputeMark
		if err := shouxinyi.ValidateWithdraw(req); err != nil {
			return err
		}
		if (c.ExpectedReceivedFen != "" || c.FeeFen != "") && req.CheckFee(c.FeeFen) != nil {
			return invalid("confirm the expected received amount and fee in fen for a deputed withdrawal")
		}
	}
	c.execute = func(ctx context.Context, h *http.Client) (evidence, error) {
		client, err := c.shouxinyiClient(h)
		if err != nil {
			return evidence{}, err
		}
		var r *shouxinyi.WithdrawResult
		switch c.kind {
		case submit:
			ack, err := client.Withdraw(ctx, &req)
			if err != nil {
				return evidence{}, err
			}
			return evidence{Outcome: "accepted", Transaction: ack.OrderId, Status: ack.Status, ReturnCode: ack.Code}, nil
		case query:
			r, err = client.QueryWithdrawDetail(ctx, original)
		case verify:
			key, errKey := readKey(a["encrypt-key-file"], "GOPAY_SHOUXINYI_ENCRYPT_KEY")
			if errKey != nil {
				return evidence{}, errKey
			}
			r, err = client.VerifyWithdrawCallback(c.body, key, original)
		default:
			return evidence{}, shouxinyi.ErrInput
		}
		if err != nil {
			return evidence{}, err
		}
		ev := evidence{Status: r.WithdrawStatus, Transaction: r.OrderId, ReceivedFen: r.ReceivedAmount}
		switch r.WithdrawStatus {
		case "SUCCESS":
			ev.Outcome = "succeeded"
		case "FAIL":
			ev.Outcome = "failed"
		case "INIT", "REMITING":
			ev.Outcome = "pending"
		}
		return ev, nil
	}
	return nil
}
