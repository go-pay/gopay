package gopaycli

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strings"

	"github.com/go-pay/gopay/yeepay"
)

func yeepayCommands() []command {
	const auth = "merchant-no parent-merchant-no app-key" + keyFlags
	const order = auth + " order-no amount"
	const pay = order + " goods-name notify-url request-file launch-file"
	const payout = auth + " request-no amount"
	const recharge = auth + " request-no amount pay-type"
	const refund = order + " refund-no transaction"
	return []command{
		{"yeepay account-balance-query", query, "查询资金账户余额和账户状态", auth, prepareYeeBalance},
		{"yeepay all-balances-query", query, "分别查询各账户余额和状态，保留平台总额", auth, prepareYeeBalance},
		{"yeepay account-book-query", query, "按易宝记账簿编号查询可用和冻结金额", auth + " request-file", prepareYeeBalance},
		{"yeepay recharge-submit", submit, "商户账户充值，汇款备注码和网银地址仅写入新文件", recharge + " account-type fee-type notify-url request-file launch-file", prepareRecharge},
		{"yeepay recharge-query", query, "按原充值请求号、金额和方式查询入账结果", recharge + " transaction", prepareRecharge},
		{"yeepay recharge-notify", verify, "核验充值通知、充值金额、账户类型和原请求号", recharge + " account-type transaction request-file", prepareRecharge},
		{"yeepay cashier-order", submit, "统一收银台下单，调起地址写入独立文件", pay, prepareYeePay},
		{"yeepay aggregate-prepay", submit, "聚合支付预下单，支付参数写入独立文件", pay, prepareYeePay},
		{"yeepay trade-close", submit, "按原商户订单号或已核实的易宝单号申请交易关单", auth + " order-no transaction", prepareYeeClose},
		{"yeepay aggregate-close", submit, "聚合关单，仅限微信和支付宝，排除微信直连 B2B", auth + " order-no transaction channel", prepareYeeClose},
		{"yeepay combined-close", submit, "按合单主单申请关单，使用发起方商编", "parent-merchant-no app-key order-no transaction" + keyFlags, prepareYeeClose},
		{"yeepay order-query", query, "按原订单号与订单金额查证支付", order + " transaction", prepareYeePay},
		{"yeepay order-notify", verify, "验签原始支付通知表单并核对原单与金额", order + " transaction request-file", prepareYeePay},
		{"yeepay refund-submit", submit, "按独立退款请求号申请退款", refund + " reason notify-url original-amount refunded-amount", prepareYeePay},
		{"yeepay refund-query", query, "按原单和退款请求号查证退款", refund + " refund-transaction", prepareYeePay},
		{"yeepay refund-notify", verify, "验签退款通知，核对原单和退款请求", refund + " request-file refund-transaction", prepareYeePay},
		{"yeepay payout-validate", validate, "离线校验企业付款", "merchant-no parent-merchant-no request-no amount request-file", prepareYeePay},
		{"yeepay payout-submit", submit, "发起一笔企业付款", payout + " request-file", prepareYeePay},
		{"yeepay payout-query", query, "按原请求号与付款金额查询，保留冲退状态", payout + " transaction", prepareYeePay},
		{"yeepay payout-notify", verify, "解密并验签企业付款通知", payout + " transaction request-file", prepareYeePay},
		{"yeepay yjzf-firstpay", submit, "易宝 YJZF 首次用卡申请", auth + " request-no request-file", prepareYeeYJZF},
		{"yeepay yjzf-bindpay", submit, "易宝 YJZF 绑卡支付申请", auth + " request-no request-file", prepareYeeYJZF},
		{"yeepay yjzf-sendsms", submit, "易宝 YJZF 发送快捷支付短信", auth + " request-no request-file", prepareYeeYJZF},
		{"yeepay yjzf-confirm", submit, "易宝 YJZF 确认快捷支付", auth + " request-no request-file", prepareYeeYJZF},
	}
}

func prepareYeePay(c *call) error {
	a := c.args
	c.host = "openapi.yeepay.com"
	c.merchant = a["merchant-no"]
	if !validID(c.merchant, 32) || a["parent-merchant-no"] != "" && !validID(a["parent-merchant-no"], 32) {
		return invalid("invalid merchant or parent merchant")
	}
	c.Amount, c.Unit = a["amount"], "yuan"
	if !validYuan(c.Amount) {
		return invalid("amount must be positive yuan with two decimal places")
	}
	if a["transaction"] != "" && !validID(a["transaction"], 64) {
		return invalid("invalid transaction")
	}
	if c.kind != validate {
		if err := c.yeeAppKey(); err != nil {
			return err
		}
	}
	if c.kind == verify && len(c.body) == 0 {
		return invalid("provide the original form via --request-file")
	}
	if strings.HasPrefix(c.name, "yeepay payout-") {
		c.scope, c.Reference = "payout", a["request-no"]
		if !validID(c.Reference, 32) {
			return invalid("invalid --request-no")
		}
	} else {
		c.scope, c.Reference = "payment", a["order-no"]
		if !validOrder(c.Reference, 64) {
			return invalid("invalid --order-no")
		}
	}
	var order yeepay.Order
	var refund yeepay.RefundRequest
	var params map[string]string
	var err error
	switch c.name {
	case "yeepay payout-submit", "yeepay payout-validate":
		params, err = c.textFields("receiveType receiverAccountNo receiverAccountName bankAccountType receiverBankCode branchBankCode feeChargeSide comments terminalType notifyUrl remark receiptComments")
		if err != nil {
			return err
		}
		params["requestNo"], params["orderAmount"] = c.Reference, c.Amount
		if err = yeepay.ValidatePayoutParams(c.merchant, a["parent-merchant-no"], params); err != nil {
			return err
		}
		c.Product = params["receiveType"]
	case "yeepay cashier-order", "yeepay aggregate-prepay":
		order = yeepay.Order{OrderID: c.Reference, Amount: c.Amount, GoodsName: a["goods-name"], NotifyURL: a["notify-url"]}
		if len(c.body) > 0 {
			if order.Extra, err = c.textFields("channel payWay scene userIp openId appId returnUrl csNotifyUrl memo expiredTime fundProcessType limitPayType payerInfo"); err != nil {
				return err
			}
			if v := order.Extra["returnUrl"]; v != "" && !httpsURL(v) {
				return invalid("invalid returnUrl")
			}
		}
		if c.name == "yeepay cashier-order" {
			err = yeepay.ValidateCashierOrder(order)
		} else {
			err = yeepay.ValidateAggregatePrepay(order)
			c.Product = order.Extra["channel"]
			if !validID(c.Product, 64) {
				return invalid("invalid aggregate channel")
			}
		}
		if err != nil {
			return err
		}
	case "yeepay refund-submit", "yeepay refund-query", "yeepay refund-notify":
		c.scope, c.Reference = "refund", a["refund-no"]
		refund = yeepay.RefundRequest{OrderID: a["order-no"], UniqueOrderNo: a["transaction"], RefundRequestID: c.Reference, Amount: c.Amount, NotifyURL: a["notify-url"], Reason: a["reason"]}
		if err = refund.Validate(); err != nil {
			return err
		}
		c.OriginalReference, c.OriginalAmount, c.RefundedAmount = refund.OrderID, a["original-amount"], a["refunded-amount"]
		if c.OriginalAmount != "" || c.RefundedAmount != "" {
			if !validYuan(c.OriginalAmount) || c.RefundedAmount != "" && !amountPattern.MatchString(c.RefundedAmount) ||
				refund.ValidateAmount(c.OriginalAmount, c.RefundedAmount) != nil {
				return invalid("invalid original, prior or current refund amount")
			}
		}
		if v := a["refund-transaction"]; v != "" && !validID(v, 32) {
			return invalid("invalid platform refund number")
		}
	}
	c.execute = func(ctx context.Context, h *http.Client) (evidence, error) {
		client, err := c.yeeClient(h)
		if err != nil {
			return evidence{}, err
		}
		switch c.name {
		case "yeepay payout-submit":
			raw, err := client.CreatePayoutContext(ctx, params)
			if err != nil {
				return evidence{}, err
			}
			var v yeepay.PayoutResult
			if json.Unmarshal(raw, &v) != nil || v.IsReversed {
				return evidence{}, yeepay.ErrIdentity
			}
			return yeeReceipt(v.ReturnCode, v.Status, v.OrderNo), nil
		case "yeepay payout-query", "yeepay payout-notify":
			var v *yeepay.PayoutResult
			if c.kind == verify {
				v, err = client.VerifyPayoutNotify(ctx, c.body)
			} else {
				v, err = client.QueryPayoutDetail(ctx, c.Reference, c.Amount)
			}
			if err != nil {
				return evidence{}, err
			}
			if v.RequestNo != c.Reference || !sameYuan(v.OrderAmount.String(), c.Amount) || !matches(a["transaction"], v.OrderNo) {
				return evidence{}, yeepay.ErrIdentity
			}
			ev := yeeStatus(v.Status, v.OrderNo)
			ev.ReturnCode = v.ReturnCode
			if v.IsReversed {
				ev.IsReversed = true
				ev.Outcome = "reversed"
			}
			return ev, nil
		case "yeepay cashier-order", "yeepay aggregate-prepay":
			var raw json.RawMessage
			if c.name == "yeepay cashier-order" {
				raw, err = client.CashierOrder(ctx, order)
			} else {
				raw, err = client.AggregatePrepay(ctx, order)
			}
			if err != nil {
				return evidence{}, err
			}
			return yeeOrderReceipt(c.name, raw)
		case "yeepay order-query":
			v, err := client.QueryOrderDetail(ctx, c.Reference, c.Amount)
			if err != nil {
				return evidence{}, err
			}
			if !matches(a["transaction"], v.UniqueOrderNo) {
				return evidence{}, yeepay.ErrIdentity
			}
			res := yeeStatus(v.Status, v.UniqueOrderNo)
			if v.Status == "CLOSE" {
				res.Outcome = "closed"
			}
			return res, nil
		case "yeepay order-notify":
			v, err := client.VerifyPaymentNotify(ctx, c.body)
			if err != nil {
				return evidence{}, err
			}
			if v.OrderID != c.Reference || !sameYuan(v.OrderAmount.String(), c.Amount) || !matches(a["transaction"], v.UniqueOrderNo) {
				return evidence{}, yeepay.ErrIdentity
			}
			return yeeStatus(v.Status, v.UniqueOrderNo), nil
		case "yeepay refund-submit":
			raw, err := client.Refund(ctx, refund)
			if err != nil {
				return evidence{}, err
			}
			var v struct{ Code, Status, UniqueRefundNo string }
			if json.Unmarshal(raw, &v) != nil {
				return evidence{}, yeepay.ErrIdentity
			}
			return yeeReceipt(v.Code, v.Status, v.UniqueRefundNo), nil
		case "yeepay refund-query":
			v, err := client.QueryRefundDetail(ctx, refund)
			if err != nil {
				return evidence{}, err
			}
			if !matches(a["refund-transaction"], v.UniqueRefundNo) {
				return evidence{}, yeepay.ErrIdentity
			}
			return yeeStatus(v.Status, v.UniqueRefundNo), nil
		case "yeepay refund-notify":
			v, err := client.VerifyRefundNotify(ctx, c.body)
			if err != nil {
				return evidence{}, err
			}
			if !matches(a["refund-transaction"], v.UniqueRefundNo) || v.RefundRequestID != c.Reference || v.OrderID != refund.OrderID || !matches(refund.UniqueOrderNo, v.UniqueOrderNo) || !sameYuan(v.RefundAmount.String(), c.Amount) {
				return evidence{}, yeepay.ErrIdentity
			}
			return yeeStatus(v.Status, v.UniqueRefundNo), nil
		}
		return evidence{}, yeepay.ErrInput
	}
	return nil
}

// Only the launch field for the requested product belongs in the private receipt.
func yeeOrderReceipt(name string, raw json.RawMessage) (evidence, error) {
	var v struct{ UniqueOrderNo, CashierURL, PrePayTn, Code string }
	if json.Unmarshal(raw, &v) != nil || v.Code != yeepay.YeepaySuccessCode || strings.TrimSpace(v.UniqueOrderNo) == "" {
		return evidence{}, yeepay.ErrIdentity
	}
	ev := yeeReceipt(v.Code, "", v.UniqueOrderNo)
	switch {
	case name == "yeepay cashier-order" && strings.TrimSpace(v.CashierURL) != "":
		ev.launch = map[string]string{"cashierUrl": v.CashierURL}
	case name == "yeepay aggregate-prepay" && strings.TrimSpace(v.PrePayTn) != "":
		ev.launch = map[string]string{"prePayTn": v.PrePayTn}
	default:
		return evidence{}, yeepay.ErrIdentity
	}
	return ev, nil
}

func yeeReceipt(code, status, tx string) evidence {
	v := yeeStatus(status, tx)
	v.ReturnCode = code
	if status == "" || v.Outcome == "succeeded" || v.Outcome == "pending" {
		v.Outcome = "accepted"
	}
	return v
}
func yeeStatus(status, tx string) evidence {
	var v = evidence{Status: status, Transaction: tx}
	switch status {
	case "SUCCESS":
		v.Outcome = "succeeded"
	case "SUSPEND":
		v.Outcome = "suspended"
	case "FAIL", "FAILED", "TIME_OUT":
		v.Outcome = "failed"
	case "CANCELED", "CANCEL", "CLOSE":
		v.Outcome = "cancelled"
	case "PROCESSING", "REQUEST_ACCEPT", "REQUEST_RECEIVE", "REMITING":
		v.Outcome = "pending"
	}
	return v
}

func (c *call) yeeAppKey() error {
	if c.args["app-key"] == "" {
		c.args["app-key"] = os.Getenv("GOPAY_YEEPAY_APP_KEY")
	}
	if v := c.args["app-key"]; v != "" && !validID(v, 128) {
		return invalid("invalid YOP app key")
	}
	return nil
}

func (c *call) yeeClient(h *http.Client) (*yeepay.Client, error) {
	priv, pub, err := c.keys("YEEPAY")
	if err != nil {
		return nil, err
	}
	client, err := yeepay.NewClient(c.args["app-key"], c.merchant, c.args["parent-merchant-no"], priv, pub, "")
	if err != nil {
		return nil, err
	}
	return client.SetHttpClient(h), nil
}
