package yeepay

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-pay/gopay/internal/paywire"
)

// RefundRequest 保留原支付的已知定位键和独立退款请求号，Amount 使用两位小数的元字符串。
type RefundRequest struct {
	OrderID, UniqueOrderNo, BankOrderID        string
	RefundRequestID, Amount, Reason, NotifyURL string
}

// Validate 校验退款标识、金额、说明和回调地址，不发起请求。
func (r RefundRequest) Validate() error {
	if r.OrderID == "" && r.UniqueOrderNo == "" && r.BankOrderID == "" || r.OrderID != "" && !orderIDPattern.MatchString(r.OrderID) ||
		r.UniqueOrderNo != "" && (!tokenID.MatchString(r.UniqueOrderNo) || len(r.UniqueOrderNo) > 32) ||
		r.BankOrderID != "" && (!tokenID.MatchString(r.BankOrderID) || len(r.BankOrderID) > 64) ||
		!orderIDPattern.MatchString(r.RefundRequestID) || !validAmount(r.Amount) || len(r.Amount) > 12 || len(r.Amount) < 4 || r.Amount[len(r.Amount)-3] != '.' ||
		!utf8.ValidString(r.Reason) || len(r.Reason) > 256 || r.NotifyURL != "" && (len(r.NotifyURL) > 200 || !callbackURL(r.NotifyURL)) {
		return ErrInput
	}
	return nil
}

// ValidateAmount 按原订单金额及已知已退金额核对本次退款，金额单位元。
// 已退金额为空时仅检查本次不超过原金额。并发退款额度仍须由接入方控制。
func (r RefundRequest) ValidateAmount(originalAmount, refundedAmount string) error {
	if err := r.Validate(); err != nil {
		return err
	}
	if !validAmount(originalAmount) || refundedAmount != "" && !positiveYuan.MatchString(refundedAmount) {
		return ErrInput
	}
	original := yuanCents(originalAmount)
	refunded := yuanCents(refundedAmount)
	if refunded > original || yuanCents(r.Amount) > original-refunded {
		return ErrInput
	}
	return nil
}

// 输入已通过 positiveYuan 的位数与精度校验，最多 18 位整数分。
func yuanCents(value string) uint64 {
	if value == "" {
		return 0
	}
	whole, frac, _ := strings.Cut(value, ".")
	n, _ := strconv.ParseUint(whole+(frac + "00")[:2], 10, 64)
	return n
}

// Refund 按商户单号、易宝单号、银行单号的优先顺序只发送一个定位键。
// 已知的其他定位键仅用于核对平台回显，不自动换键重发。
func (c *Client) Refund(ctx context.Context, r RefundRequest) (json.RawMessage, error) {
	if c == nil {
		return nil, ErrConfig
	}
	if err := r.Validate(); err != nil {
		return nil, err
	}
	params := map[string]string{"merchantNo": c.MerchantNo, "parentMerchantNo": c.ParentMerchantNo,
		"refundRequestId": r.RefundRequestID, "refundAmount": r.Amount, "description": r.Reason, "notifyUrl": r.NotifyURL}
	switch {
	case r.OrderID != "":
		params["orderId"] = r.OrderID
	case r.UniqueOrderNo != "":
		params["uniqueOrderNo"] = r.UniqueOrderNo
	default:
		params["bankOrderId"] = r.BankOrderID
	}
	raw, err := c.PostFormContext(ctx, refundPath, params)
	if err != nil {
		return raw, err
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || !canonicalResultFields(fields) {
		return nil, paywire.ErrMessage
	}
	for name, want := range map[string]string{"orderId": r.OrderID, "uniqueOrderNo": r.UniqueOrderNo, "bankOrderId": r.BankOrderID} {
		if value, ok := fields[name]; ok {
			var got string
			if json.Unmarshal(value, &got) != nil || got == "" || want != "" && got != want {
				return nil, ErrIdentity
			}
		}
	}
	if value, ok := fields["status"]; ok {
		var status string
		if json.Unmarshal(value, &status) != nil || !validRefundStatus(status) {
			return nil, paywire.ErrMessage
		}
	}
	return raw, nil
}

func validRefundStatus(status string) bool {
	switch status {
	case "SUCCESS", "PROCESSING", "FAILED", "CANCEL", "SUSPEND":
		return true
	}
	return false
}

// QueryRefund 只查询原支付订单号与退款请求号，返回已验签的 result。
func (c *Client) QueryRefund(ctx context.Context, orderID, refundID string) (json.RawMessage, error) {
	if c == nil {
		return nil, ErrConfig
	}
	if !orderIDPattern.MatchString(orderID) || !orderIDPattern.MatchString(refundID) {
		return nil, ErrInput
	}
	return c.GetQueryContext(ctx, refundQueryPath, map[string]string{"merchantNo": c.MerchantNo, "orderId": orderID, "refundRequestId": refundID})
}
