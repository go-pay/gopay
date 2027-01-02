package yeepay

import (
	"context"
	"encoding/json"

	"github.com/go-pay/gopay/internal/paywire"
)

const (
	orderQueryPath     = "/rest/v1.0/trade/order/query"
	refundQueryPath    = "/rest/v1.0/trade/refund/query"
	refundPath         = "/rest/v1.0/trade/refund"
	cashierPath        = "/rest/v1.0/cashier/unified/order"
	aggregateClosePath = "/rest/v1.0/aggpay/close-order"
	tradeClosePath     = "/rest/v1.0/trade/order/close"
	supplierPayoutPath = "/rest/v1.0/account/supplier/pay/order"
)

func (c *Client) QueryOrderVerified(id string) (json.RawMessage, error) {
	return c.QueryOrderVerifiedContext(context.Background(), id)
}

func (c *Client) QueryOrderVerifiedContext(ctx context.Context, id string) (json.RawMessage, error) {
	if c == nil || !tokenID.MatchString(id) {
		return nil, ErrIdentity
	}
	return c.GetQueryContext(ctx, orderQueryPath, map[string]string{"merchantNo": c.MerchantNo, "orderId": id})
}

func (c *Client) QueryPayoutVerifiedContext(ctx context.Context, id string) (json.RawMessage, error) {
	if c == nil || !validPayoutID(id) {
		return nil, ErrIdentity
	}
	return c.GetQueryContext(ctx, accountPayoutQueryPath, map[string]string{"merchantNo": c.MerchantNo, "requestNo": id})
}

// QueryOrderDetail 按原订单号查询，并核对已保存的订单金额（元）。不会用支付金额补齐订单金额。
func (c *Client) QueryOrderDetail(ctx context.Context, orderID, amount string) (*OrderQueryResponse, error) {
	if !orderIDPattern.MatchString(orderID) || !validAmount(amount) {
		return nil, ErrInput
	}
	raw, err := c.QueryOrderVerifiedContext(ctx, orderID)
	if err != nil {
		return nil, err
	}
	var out OrderQueryResponse
	if json.Unmarshal(raw, &out) != nil {
		return nil, paywire.ErrMessage
	}
	if out.UniqueOrderNo == "" || !sameAmount(out.OrderAmount.String(), amount) {
		return nil, ErrIdentity
	}
	switch out.Status {
	case "SUCCESS", "PROCESSING", "TIME_OUT", "FAIL", "CLOSE":
	default:
		return nil, paywire.ErrMessage
	}
	if !validOptionalAmounts(out.PayAmount, out.RealPayAmount, out.TotalRefundAmount) {
		return nil, paywire.ErrMessage
	}
	return &out, nil
}

// QueryRefundDetail 只发送原订单号和退款请求号查询。用原请求中的金额、可选平台单号核对结果。
func (c *Client) QueryRefundDetail(ctx context.Context, original RefundRequest) (*RefundQueryResponse, error) {
	if !validAmount(original.Amount) || original.UniqueOrderNo != "" && !tokenID.MatchString(original.UniqueOrderNo) {
		return nil, ErrInput
	}
	raw, err := c.QueryRefund(ctx, original.OrderID, original.RefundRequestID)
	if err != nil {
		return nil, err
	}
	var out RefundQueryResponse
	if json.Unmarshal(raw, &out) != nil {
		return nil, paywire.ErrMessage
	}
	if !sameAmount(out.RefundAmount.String(), original.Amount) ||
		original.UniqueOrderNo != "" && out.UniqueOrderNo != original.UniqueOrderNo ||
		out.Status == "SUCCESS" && (out.UniqueRefundNo == "" || out.UniqueOrderNo == "") {
		return nil, ErrIdentity
	}
	if !validRefundStatus(out.Status) {
		return nil, paywire.ErrMessage
	}
	if !validOptionalAmounts(out.RealRefundAmount) {
		return nil, paywire.ErrMessage
	}
	return &out, nil
}

func validOptionalAmounts(values ...json.Number) bool {
	for _, n := range values {
		if n != "" && !positiveYuan.MatchString(n.String()) {
			return false
		}
	}
	return true
}

// QueryPayoutDetail 按原企业付款请求号查询并核对付款金额（元）。保留冲退、到账、扣账和费用字段。
func (c *Client) QueryPayoutDetail(ctx context.Context, requestNo, amount string) (*PayoutResult, error) {
	if !validPayoutID(requestNo) || !validAmount(amount) {
		return nil, ErrInput
	}
	raw, err := c.QueryPayoutVerifiedContext(ctx, requestNo)
	if err != nil {
		return nil, err
	}
	var out PayoutResult
	if json.Unmarshal(raw, &out) != nil {
		return nil, paywire.ErrMessage
	}
	if !sameAmount(out.OrderAmount.String(), amount) || !out.validStatus(false) {
		return nil, ErrIdentity
	}
	if !validOptionalAmounts(out.Fee, out.ReceiveAmount, out.DebitAmount) {
		return nil, paywire.ErrMessage
	}
	return &out, nil
}
