package gopaycli

import (
	"context"
	"net/http"
	"strings"

	"github.com/go-pay/gopay/huiju"
)

func fastpayCommands() []command {
	const auth = "merchant-no sign-type" + keyFlags
	const order = auth + " order-no amount transaction"
	const refund = auth + " refund-no amount"
	const submitRefund = refund + " original-amount order-no request-time notify-url reason funds-account"
	const verifyRefund = refund + " transaction funds-account request-file"
	return []command{
		{"huiju fastpay-query", query, "快捷支付查单，匹配原申请时间和原金额", order + " request-time", prepareFastpayResult},
		{"huiju fastpay-notify", verify, "验证快捷支付终态和原报备商户", order + " request-file trade-merchant-no", prepareFastpayResult},
		{"huiju fastpay-refund-submit", submit, "按原支付时间和金额申请快捷退款", submitRefund, prepareFastpayResult},
		{"huiju fastpay-refund-query", query, "按退款号与申请金额查证快捷退款", refund + " transaction funds-account", prepareFastpayResult},
		{"huiju fastpay-refund-notify", verify, "验证快捷退款完成通知", verifyRefund, prepareFastpayResult},
		{"huiju netbank-prepay", issue, "签发汇聚网银待提交表单，仅写入新文件，不访问银行", auth + " order-no request-time amount pay-way-code notify-url page-url product-name callback-param launch-file", prepareNetbankForm},
		{"huiju netbank-query", query, "按个人或企业网银产品核对订单状态", order + " request-time product", prepareFastpayResult},
		{"huiju netbank-notify", verify, "验证网银后台通知，核对商户、银行产品、金额和流水", order + " request-file product", prepareFastpayResult},
		{"huiju netbank-refund-submit", submit, "按原支付时间和金额申请网银退款", submitRefund, prepareFastpayResult},
		{"huiju netbank-refund-query", query, "按退款号与申请金额核对网银退款", refund + " transaction funds-account", prepareFastpayResult},
		{"huiju netbank-refund-notify", verify, "验证网银退款通知", verifyRefund, prepareFastpayResult},
	}
}

func (c *call) fastpayIdentity() error {
	a := c.args
	c.host = "api.joinpay.com"
	c.merchant = a["merchant-no"]
	if !validID(c.merchant, 15) || !validFastpaySign(a["sign-type"]) {
		return invalid("invalid merchant or sign-type")
	}
	if v := a["transaction"]; v != "" && !validID(v, 128) {
		return invalid("invalid platform transaction")
	}
	if v := a["trade-merchant-no"]; v != "" && !validID(v, 15) {
		return invalid("invalid reporting merchant")
	}
	return nil
}

func prepareFastpayResult(c *call) error {
	if err := c.fastpayIdentity(); err != nil {
		return err
	}
	a := c.args
	c.Amount, c.Unit, c.Reference = a["amount"], "yuan", a["order-no"]
	if !validYuan(c.Amount) || len(c.Amount) > 13 {
		return invalid("expected a positive amount with two decimals in yuan")
	}
	if c.kind == verify && len(c.body) == 0 {
		return invalid("raw notification required")
	}
	netbank := strings.HasPrefix(c.name, "huiju netbank-")
	c.Product = "FASTPAY"
	if netbank {
		if a["sign-type"] == "3" {
			return invalid("netbank requires sign-type 2")
		}
		c.Product = "NETBANK"
	}
	if strings.Contains(c.name, "-refund-") {
		return c.fastpayRefund(netbank)
	}
	if !validOrder(c.Reference, 32) {
		return invalid("invalid payment order number")
	}
	if netbank {
		c.Product = a["product"]
		if c.Product != huiju.NetbankB2B && c.Product != huiju.NetbankB2C {
			return invalid("netbank product must be NET_B2B or NET_B2C")
		}
	}
	req := huiju.FastpayQueryReq{OrderNo: c.Reference, JpOrderNo: a["transaction"], OrgReqTime: a["request-time"]}
	if c.kind == query {
		if netbank {
			if err := huiju.ValidateNetbankQuery(huiju.NetbankQueryReq(req)); err != nil {
				return invalid("invalid netbank query, long order IDs require --transaction")
			}
		} else if err := huiju.ValidateFastpayQuery(req); err != nil {
			return err
		}
	}
	c.execute = func(ctx context.Context, h *http.Client) (evidence, error) {
		client, err := c.fastpayClient(h)
		if err != nil {
			return evidence{}, err
		}
		var p *huiju.FastpayPayment
		switch {
		case netbank && c.kind == query:
			p, err = client.QueryNetbankDetail(ctx, huiju.NetbankQueryReq(req), c.Amount, c.Product)
		case netbank:
			p, err = client.VerifyNetbankPaymentNotify(ctx, c.body, c.Product)
		case c.kind == query:
			p, err = client.QueryFastpayDetail(ctx, req, c.Amount)
		default:
			p, err = client.VerifyPaymentNotify(ctx, c.body, a["trade-merchant-no"])
		}
		if err != nil {
			return evidence{}, err
		}
		if !p.Matches(c.Reference, a["transaction"], c.Amount) {
			return evidence{}, huiju.ErrIdentity
		}
		return fastpayStatus(p.Status, p.PlatformNo, p.ErrorCode), nil
	}
	return nil
}

func fastpayStatus(status, tx, code string) evidence {
	ev := evidence{Status: status, Transaction: tx, ReturnCode: code}
	switch status {
	case "P1000":
		ev.Outcome = "succeeded"
	case "P2000":
		ev.Outcome = "failed"
	case "P3000":
		ev.Outcome = "pending"
	case "P4000":
		ev.Outcome = "cancelled"
	case "P5000":
		ev.Outcome = "rejected"
	case "P6000":
		ev.Outcome = "closed"
	}
	return ev
}

func (c *call) fastpayRefund(netbank bool) error {
	a := c.args
	c.scope, c.Reference = "refund", a["refund-no"]
	limit := 30
	if c.kind == query {
		limit = 32
	}
	if !validOrder(c.Reference, limit) {
		return invalid("invalid refund number")
	}
	if v := a["funds-account"]; v != "" && v != "SETTLED" && v != "ADVANCE" {
		return invalid("invalid refund funds account")
	}
	var req huiju.FastpayRefundReq
	if c.kind == submit {
		c.OriginalReference, c.OriginalAmount = a["order-no"], a["original-amount"]
		req = huiju.FastpayRefundReq{RefundOrderNo: c.Reference, RefundAmount: c.Amount, RefundReason: a["reason"], OrgOrderNo: c.OriginalReference,
			OrgReqTime: a["request-time"], CallbackURL: a["notify-url"], FundsAccount: a["funds-account"]}
		if err := huiju.ValidateFastpayRefund(req, c.OriginalAmount); err != nil {
			return invalid("invalid original payment, date, notification or refund amount")
		}
	}
	c.execute = func(ctx context.Context, h *http.Client) (evidence, error) {
		client, err := c.fastpayClient(h)
		if err != nil {
			return evidence{}, err
		}
		var r *huiju.FastpayRefund
		switch {
		case netbank && c.kind == submit:
			r, err = client.SubmitNetbankRefund(ctx, req, c.OriginalAmount)
		case netbank && c.kind == query:
			r, err = client.QueryNetbankRefundDetail(ctx, c.Reference, c.Amount)
		case netbank:
			r, err = client.VerifyNetbankRefundNotify(ctx, c.body)
		case c.kind == submit:
			r, err = client.SubmitFastpayRefund(ctx, req, c.OriginalAmount)
		case c.kind == query:
			r, err = client.QueryFastpayRefundDetail(ctx, c.Reference, c.Amount)
		default:
			r, err = client.VerifyRefundNotify(ctx, c.body)
		}
		if err != nil {
			return evidence{}, err
		}
		if !r.Matches(c.Reference, a["transaction"], c.Amount) || c.kind != submit && !matches(a["funds-account"], r.FundsAccount) {
			return evidence{}, huiju.ErrIdentity
		}
		ev := evidence{Status: r.Status.String(), Transaction: r.Serial, ReturnCode: r.ErrorCode}
		switch ev.Status {
		case "100":
			ev.Outcome = "succeeded"
		case "101":
			ev.Outcome = "failed"
		case "102":
			ev.Outcome = "pending"
		}
		if c.kind == submit && ev.Status != "101" {
			ev.Outcome = "accepted"
		}
		return ev, nil
	}
	return nil
}
