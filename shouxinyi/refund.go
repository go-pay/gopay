package shouxinyi

import (
	"context"
	"encoding/json"

	"github.com/go-pay/gopay/internal/paywire"
)

// ValidateRefund 校验退款申请。OrderId 是原支付的 serialNumber，RequestId 是新退款请求号。
func ValidateRefund(req RefundOrder) error {
	if !validRequestID(req.RequestId) || !validHeaderIdentity(req.OrderId, true) || len(req.OrderId) > 32 ||
		!validFen(req.Amount) || !validURL(req.NotifyUrl) || !validText(req.Remark, 300, false) {
		return ErrInput
	}
	if !option(req.IsCollect, "0", "1") || (req.IsCollect == "1") != (len(req.RefundCollectDetail) > 0) {
		return ErrInput
	}
	seen := make(map[string]bool, len(req.RefundCollectDetail))
	for _, item := range req.RefundCollectDetail {
		if !validFen(item.CollectAmount) || !validText(item.Remark, 300, false) {
			return ErrInput
		}
		switch item.CollectAccType {
		case "SPLIT_ACC":
			id := item.SubSplitRequestId
			if !validRequestID(id) || seen[id] {
				return ErrInput
			}
			seen[id] = true
		case "PLAT_ACC", "WAIT_ACC":
			if item.SubSplitRequestId != "" {
				return ErrInput
			}
		default:
			return ErrInput
		}
	}
	if !option(req.RefundSubsidy, "0", "1") || req.SubsidyMoney != "" && !validFen(req.SubsidyMoney) ||
		req.RefundSubsidy != "1" && (req.SubsidyMoney != "" || len(req.RefundSubsidyDetail) > 0) {
		return ErrInput
	}
	for _, row := range req.RefundSubsidyDetail {
		if !validText(row.SubsidyMerchantId, 30, true) || !validFen(row.RefundSubsidyAmount) {
			return ErrInput
		}
	}
	return nil
}

// Refund 发起一次退款。同步 SUCCESS 表示已提交，不代表款项已退回。
func (c *Client) Refund(ctx context.Context, order *RefundOrder) (*RefundResponse, error) {
	if !c.configured() || order == nil {
		return nil, ErrInput
	}
	if err := ValidateRefund(*order); err != nil {
		return nil, err
	}
	if !c.matchesMerchant(order.MerchantId, order.PartnerId) {
		return nil, ErrIdentity
	}
	req := *order
	req.MerchantId, req.PartnerId = c.MerchantID, c.PartnerID
	var r RefundResponse
	if err := c.ExecuteRequestContext(ctx, Refund, &req, &r); err != nil {
		return nil, err
	}
	if !validRefundResult(r.RefundData, r.Status, false) || r.Amount != req.Amount || r.OrderId != "" && r.OrderId != req.OrderId {
		return nil, ErrIdentity
	}
	return &r, nil
}

// QueryRefund 仅按退款请求号查询，查询请求不携带原支付流水或退款金额。
func (c *Client) QueryRefund(ctx context.Context, requestID string) (*RefundResponse, error) {
	var r RefundResponse
	if err := c.orderRequest(ctx, RefundQuery, requestID, &r); err != nil {
		return nil, err
	}
	if !validRefundResult(r.RefundData, r.Status, true) {
		return nil, ErrIdentity
	}
	return &r, nil
}

// QueryRefundDetail 核对已保存的退款请求号和本次退款金额，单位为分。
func (c *Client) QueryRefundDetail(ctx context.Context, requestID, amount string) (*RefundResponse, error) {
	if !validFen(amount) {
		return nil, ErrInput
	}
	r, err := c.QueryRefund(ctx, requestID)
	if err != nil {
		return nil, err
	}
	if r.Amount != amount {
		return nil, ErrIdentity
	}
	return r, nil
}

// VerifyRefundCallback 处理独立退款回调路由，核对已保存的退款请求号和金额。
// 退款与代付通知可能具有相同字段，不能根据 JSON 推断产品。
func (c *Client) VerifyRefundCallback(body []byte, encryptKey, requestID, amount string) (*RefundNotify, error) {
	if !validRequestID(requestID) || !validFen(amount) {
		return nil, ErrInput
	}
	n, err := c.ParseRefundCallback(body, encryptKey)
	if err != nil {
		return nil, err
	}
	if n.RequestId != requestID || n.Amount != amount {
		return nil, ErrIdentity
	}
	return n, nil
}

// ParseRefundCallback 解密退款通知，验证签名、商户及终态字段。
// 当请求号仅在信封内时，用返回的 RequestId 查找本地退款记录，再核对产品、
// 原支付流水、金额和退款流水。退款与代付可能同形，单凭解析成功不能入账。
func (c *Client) ParseRefundCallback(body []byte, encryptKey string) (*RefundNotify, error) {
	plain, err := c.decryptAndVerifyCallback(body, encryptKey, Refund)
	if err != nil {
		return nil, err
	}
	var n RefundNotify
	if err := json.Unmarshal(plain, &n); err != nil {
		return nil, paywire.ErrMessage
	}
	if n.MerchantId != c.MerchantID || n.PartnerId != "" && n.PartnerId != c.PartnerID ||
		!validRequestID(n.RequestId) || !validHeaderIdentity(n.OrderId, false) || len(n.OrderId) > 32 ||
		!validRefundResult(n.RefundData, n.Status, false) {
		return nil, ErrIdentity
	}
	return &n, nil
}

func validRefundResult(r RefundData, status string, query bool) bool {
	if !validFen(r.Amount) || r.Currency != "CNY" || !validHeaderIdentity(r.SerialNumber, status == "SUCCESS") {
		return false
	}
	return status == "SUCCESS" || status == "FAILED" || query && status == "INIT"
}
