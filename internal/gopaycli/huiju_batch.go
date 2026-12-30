package gopaycli

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-pay/gopay/huiju"
	"github.com/go-pay/gopay/internal/paywire"
)

// 摘要中不包含姓名、账户、单笔订单号、失败原因或可解密的密文。
type batchSummary struct {
	Accepted       int    `json:"acceptedCount"`
	AcceptedAmount string `json:"acceptedAmount"`
	*BatchOutcomes
}

type BatchOutcomes struct {
	Success       int    `json:"successCount"`
	SuccessAmount string `json:"successAmount,omitempty"`
	Failed        int    `json:"failedCount"`
	FailedAmount  string `json:"failedAmount,omitempty"`
	Pending       int    `json:"pendingCount"`
	PendingAmount string `json:"pendingAmount,omitempty"`
	Fee           string `json:"fee,omitempty"`
}

func prepareBatchRemit(c *call) error {
	a := c.args
	c.host = "api.joinpay.com"
	c.merchant, c.scope, c.Reference, c.Amount, c.Unit = a["merchant-no"], "batch-remit", a["batch-no"], a["amount"], "yuan"
	if !validID(c.merchant, 15) || !validOrder(c.Reference, 30) || !validYuan(c.Amount) || !validFastpaySign(a["sign-type"]) ||
		a["transaction"] != "" && !validID(a["transaction"], 30) {
		return invalid("invalid merchant, batch number, amount, transaction or signing type")
	}
	c.Product = a["product"]
	if c.Product == "" {
		c.Product = huiju.ProductCodeDailyOrder
	}
	req := huiju.BatchRemitRequest{MerchantBatchNo: c.Reference, CallbackURL: a["notify-url"], ProductCode: c.Product, FirstProductCode: a["first-product"]}
	var rows []json.RawMessage
	if err := paywire.DecodeArray(c.body, requestLimit, &rows); err != nil || len(rows) < 1 || len(rows) > 200 {
		return invalid("expected an array of 1 to 200 payment instructions")
	}
	c.BatchSize = len(rows)
	for _, raw := range rows {
		row := call{body: raw}
		m, err := row.textFields("merchant_order_no receiver_account_no receiver_name receiver_account_type receiver_bank_channel_no trade_merchant_no paid_amount paid_desc paid_use is_checked")
		if err != nil {
			return err
		}
		review := m["is_checked"]
		if review == "" {
			review = "201"
		}
		if c.kind == submit && review != "201" {
			return invalid("batch submission requires merchant review")
		}
		req.Details = append(req.Details, huiju.BatchRemitDetail{
			MerchantOrderNo: m["merchant_order_no"], ReceiverAccountNo: m["receiver_account_no"], ReceiverName: m["receiver_name"],
			ReceiverAccountType: m["receiver_account_type"], ReceiverBankChannelNo: m["receiver_bank_channel_no"], TradeMerchantNo: m["trade_merchant_no"],
			PaidAmount: m["paid_amount"], PaidDesc: m["paid_desc"], PaidUse: m["paid_use"], IsChecked: review,
		})
		if c.kind == submit {
			c.related = append(c.related, reference{scope: "remit", id: m["merchant_order_no"]})
		}
	}
	total, err := req.TotalAmount()
	if err != nil || total != c.Amount {
		return invalid("invalid batch details or total differs from --amount")
	}
	c.execute = func(ctx context.Context, h *http.Client) (evidence, error) {
		client, err := c.fastpayClient(h)
		if err != nil {
			return evidence{}, err
		}
		var r *huiju.BatchRemitResult
		switch c.kind {
		case submit:
			r, err = client.SubmitBatchRemit(ctx, req)
		case query:
			r, err = client.QueryBatchRemitDetail(ctx, req)
		case verify:
			r, err = client.VerifyBatchRemitNotifyDetail(ctx, c.notice, req)
		}
		if err != nil {
			return evidence{}, err
		}
		if r == nil || !matches(a["transaction"], r.PlatformBatchNo) {
			return evidence{}, huiju.ErrIdentity
		}
		return c.batchResult(r)
	}
	return nil
}

func (c *call) batchResult(r *huiju.BatchRemitResult) (evidence, error) {
	ev := evidence{Status: r.Status.String(), Transaction: r.PlatformBatchNo}
	if c.kind == submit {
		ev.Status = r.SubmitStatus.String()
	}
	if c.kind == query && ev.Status == "204" {
		ev.Outcome = "rejected"
		return ev, nil
	}
	count, err := strconv.Atoi(r.AcceptCount.String())
	if err != nil || count < 0 || count > c.BatchSize {
		return evidence{}, huiju.ErrIdentity
	}
	b := &batchSummary{Accepted: count, AcceptedAmount: r.AcceptAmount.String()}
	ev.Batch = b
	if c.kind == submit {
		switch ev.Status {
		case "201":
			ev.Outcome = "accepted"
		case "204":
			ev.Outcome = "rejected"
		}
		return ev, nil
	}
	// SDK 已核对明细、分组笔数、金额和手续费。这里按每条状态计算公开统计。
	b.BatchOutcomes = &BatchOutcomes{}
	for _, item := range r.Details {
		switch item.Status {
		case "205":
			b.Success++
		case "204", "208":
			b.Failed++
		default:
			b.Pending++
		}
	}
	b.SuccessAmount, b.FailedAmount, b.PendingAmount, b.Fee = r.SuccessAmount.String(), r.FailAmount.String(), r.ProcessAmount.String(), r.FeeSum.String()
	switch ev.Status {
	case "201", "202":
		ev.Outcome = "pending"
	case "203":
		switch {
		case b.Success == c.BatchSize:
			ev.Outcome = "succeeded"
		case b.Success > 0 || b.Accepted < c.BatchSize:
			ev.Outcome = "partial"
		default:
			ev.Outcome = "failed"
		}
	}
	return ev, nil
}
