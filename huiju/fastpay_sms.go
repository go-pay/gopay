package huiju

import "context"

// FastpaySMSReceipt 来自已保存的短信申请。Method 必须取原申请的接口名。
// 支付金额为元字符串，签约短信无扣款金额。
type FastpaySMSReceipt struct {
	Method        string
	OrderNo       string
	PlatformNo    string
	TradeMerchant string
	Amount        string
}

// VerifySMSReceipt 只验签原始同步应答，不发短信、不确认签约或扣款。
// 原始请求时间和未回显的产品名须由接入方另外保存。
func (c *FastpayClient) VerifySMSReceipt(ctx context.Context, raw []byte, expected FastpaySMSReceipt) error {
	if c == nil || ctx == nil || !validFastpayOrder(expected.OrderNo, 32) || !validFastpayText(expected.PlatformNo, 0, true) ||
		!validFastpayText(expected.TradeMerchant, 15, false) {
		return ErrInput
	}
	switch expected.Method {
	case MethodAgreementSignSms:
		if expected.Amount != "" {
			return ErrInput
		}
	case MethodDirectPaySms, MethodAgreementPaySms:
		if !validFastpayAmount(expected.Amount) || expected.Method == MethodDirectPaySms && c.signatureType() != "2" {
			return ErrInput
		}
	default:
		return ErrInput
	}
	r, err := c.verified(ctx, raw)
	if err != nil {
		return err
	}
	if r.Method != "" && r.Method != expected.Method {
		return ErrIdentity
	}
	var p FastpayPayment
	if err := fastpayResult(r, "1.0", "order_status", &p); err != nil {
		return err
	}
	if p.OrderNo != expected.OrderNo || p.PlatformNo != expected.PlatformNo || p.TradeMerchant != expected.TradeMerchant ||
		p.Status != "P1000" || p.ErrorCode != "" && p.ErrorCode != "0" || p.ProductType != "" || p.PaidAt != "" || p.BankNo != "" ||
		r.Data["sign_no"] != nil {
		return ErrIdentity
	}
	if expected.Method == MethodAgreementSignSms {
		if p.Amount != "" || p.OrderDesc != "" {
			return ErrIdentity
		}
	} else if !p.Matches(expected.OrderNo, expected.PlatformNo, expected.Amount) || !validFastpayText(p.OrderDesc, 60, true) {
		return ErrIdentity
	}
	return nil
}
