package shouxinyi

import "context"

// Pay 发起统一收单。SUCCESS 或 REDIRECT 只说明已受理或需要拉起支付。
func (c *Client) Pay(ctx context.Context, order *PayOrder) (*PayOrderResponse, error) {
	if !c.configured() || order == nil {
		return nil, ErrInput
	}
	if err := ValidatePay(*order); err != nil {
		return nil, err
	}
	if !c.matchesMerchant(order.MerchantId, order.PartnerId) {
		return nil, ErrIdentity
	}
	req := *order
	req.MerchantId, req.PartnerId = c.MerchantID, c.PartnerID
	var r PayOrderResponse
	if err := c.ExecuteRequestContext(ctx, Pay, &req, &r); err != nil {
		return nil, err
	}
	if r.OrderAmount != "" && r.OrderAmount != req.OrderAmount || r.OrderCurrency != "" && r.OrderCurrency != req.OrderCurrency {
		return nil, ErrIdentity
	}
	switch r.Status {
	case "SUCCESS", "FAILED":
	case "REDIRECT":
		if r.RedirectUrl == "" && r.OpenLink == "" && r.WechatId == "" {
			return nil, ErrIdentity
		}
	default:
		return nil, ErrIdentity
	}
	return &r, nil
}

func (c *Client) matchesMerchant(merchant, partner string) bool {
	return (merchant == "" || merchant == c.MerchantID) && (partner == "" || partner == c.PartnerID)
}

func (c *Client) orderRequest(ctx context.Context, path, requestID string, dst Response) error {
	if !c.configured() || !validRequestID(requestID) {
		return ErrInput
	}
	req := &QueryOrder{MerchantId: c.MerchantID, PartnerId: c.PartnerID, RequestId: requestID}
	return c.ExecuteRequestContext(ctx, path, req, dst)
}

// QueryOrder 按原支付请求号查单。不要传银行流水或退款请求号。
func (c *Client) QueryOrder(ctx context.Context, requestID string) (*OrderResponse, error) {
	var r OrderResponse
	if err := c.orderRequest(ctx, Query, requestID, &r); err != nil {
		return nil, err
	}
	if !validOrderResult(r.Status, r.OrderAmount, r.OrderCurrency, r.SerialNumber, r.TotalRefundAmount, r.TotalRefundCount, true) {
		return nil, ErrIdentity
	}
	return &r, nil
}

// QueryOrderDetail 同时核对原支付金额，金额单位分。
func (c *Client) QueryOrderDetail(ctx context.Context, requestID, amount string) (*OrderResponse, error) {
	if !validFen(amount) {
		return nil, ErrInput
	}
	r, err := c.QueryOrder(ctx, requestID)
	if err != nil {
		return nil, err
	}
	if r.OrderAmount != amount {
		return nil, ErrIdentity
	}
	return r, nil
}

// CancelOrder 请求取消未支付订单。同步 SUCCESS 仅为接口调用成功。
func (c *Client) CancelOrder(ctx context.Context, requestID string) (*CancelOrderResponse, error) {
	var r CancelOrderResponse
	if err := c.orderRequest(ctx, CancelOrder, requestID, &r); err != nil {
		return nil, err
	}
	if r.Status != "SUCCESS" && r.Status != "FAILED" {
		return nil, ErrIdentity
	}
	return &r, nil
}
