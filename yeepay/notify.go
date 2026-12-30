package yeepay

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"

	"github.com/go-pay/gopay"
	"github.com/go-pay/gopay/internal/paywire"
)

const NotifySuccess = "SUCCESS"

var positiveYuan = regexp.MustCompile(`^[0-9]{1,16}(\.[0-9]{1,2})?$`)

func validAmount(v string) bool { return positiveYuan.MatchString(v) && strings.Trim(v, "0.") != "" }

// PaymentNotification keeps the buyer payment, order amount and actual
// settlement inputs separate. The wallet transaction is channelTrxId.
type PaymentNotification struct {
	MerchantNo, ParentMerchantNo, OrderID, UniqueOrderNo, Status    string
	Channel, PayWay, ChannelTrxID, BankOrderID, PaySuccessDate      string
	OrderAmount, PayAmount, RealPayAmount                           json.Number
	MerchantFee, CustomerFee, ChannelPromotionInfo, YPPromotionInfo json.RawMessage
}

type RefundNotification struct {
	MerchantNo, ParentMerchantNo, OrderID, UniqueOrderNo, RefundRequestID, UniqueRefundNo, Status string
	RefundAmount                                                                                  json.Number
	RealRefundAmount                                                                              json.Number
	CashRefundFee                                                                                 json.Number
	ReturnMerchantFee                                                                             json.Number
	SettleRefundAmount                                                                            json.Number
	RefundSuccessDate                                                                             string
	RefundRequestDate                                                                             string
	BankRefundOrderNo                                                                             string
}

func (c *Client) DecryptNotify(envelope string) ([]byte, error) {
	return c.open(context.Background(), envelope)
}

func (c *Client) open(ctx context.Context, envelope string) ([]byte, error) {
	if ctx == nil || c == nil || c.security == nil {
		return nil, ErrConfig
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(envelope) > paywire.Limit {
		return nil, paywire.ErrTooLarge
	}
	raw, err := c.security.OpenNotification(ctx, envelope)
	if err != nil {
		return nil, securityError(ctx, gopay.VerifySignatureErr)
	}
	var id resultFields
	if paywire.DecodeObject(raw, paywire.Limit, &id) != nil {
		return nil, paywire.ErrMessage
	}
	if id.MerchantNo == "" || id.MerchantNo != c.MerchantNo || id.ParentMerchantNo != "" && id.ParentMerchantNo != c.ParentMerchantNo {
		return nil, ErrIdentity
	}
	return raw, nil
}

func (c *Client) notification(ctx context.Context, form []byte, dst any) error {
	if c == nil {
		return ErrConfig
	}
	v, err := paywire.Form(form)
	if err != nil {
		return err
	}
	if v.Get("customerIdentification") != c.AppKey || v.Get("response") == "" {
		return ErrIdentity
	}
	raw, err := c.open(ctx, v.Get("response"))
	if err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || json.Unmarshal(raw, dst) != nil {
		return paywire.ErrMessage
	}
	if !canonicalResultFields(fields) {
		return paywire.ErrMessage
	}
	switch dst.(type) {
	case *RechargeNotification:
		if fields["amount"] == nil || fields["requestNo"] == nil || !rechargeFields(fields, true) {
			return ErrIdentity
		}
	case *PayoutResult:
		if fields["orderId"] != nil || fields["refundRequestId"] != nil || fields["refundAmount"] != nil || fields["requestNo"] == nil ||
			fields["amount"] != nil || fields["payType"] != nil || fields["creditAmount"] != nil {
			return ErrIdentity
		}
	default:
		_, refund := dst.(*RefundNotification)
		if fields["orderId"] == nil || fields["requestNo"] != nil || (fields["refundRequestId"] != nil) != refund || (fields["refundAmount"] != nil) != refund || (fields["uniqueRefundNo"] != nil) != refund {
			return ErrIdentity
		}
	}
	return nil
}

// JSON 解码结构体允许大小写别名。响应和通知中的身份、状态和金额须使用产品原字段名。
func canonicalResultFields(fields map[string]json.RawMessage) bool {
	for key, value := range fields {
		for _, name := range []string{
			"returnCode", "returnMsg", "amount", "payType", "accountType", "creditAmount", "payUrl", "remitComment", "batchNo",
			"merchantNo", "parentMerchantNo", "orderId", "uniqueOrderNo", "requestNo", "orderNo", "status",
			"refundRequestId", "uniqueRefundNo", "refundAmount", "orderAmount", "payAmount", "realPayAmount",
			"realRefundAmount", "cashRefundFee", "returnMerchantFee", "settleRefundAmount",
			"code", "channelTrxId", "bankOrderId", "bankRefundOrderNo", "isReversed", "fee", "receiveAmount", "debitAmount",
		} {
			if key != name && strings.EqualFold(key, name) {
				return false
			}
		}
		if key == "isReversed" && string(value) == "null" {
			return false
		}
	}
	return true
}

func validNoticeID(id string) bool { return len(id) <= 32 && tokenID.MatchString(id) }

// VerifyPaymentNotify consumes the original application/x-www-form-urlencoded body.
func (c *Client) VerifyPaymentNotify(ctx context.Context, form []byte) (*PaymentNotification, error) {
	var p PaymentNotification
	if err := c.notification(ctx, form, &p); err != nil {
		return nil, err
	}
	if p.ParentMerchantNo != c.ParentMerchantNo || !orderIDPattern.MatchString(p.OrderID) || !validNoticeID(p.UniqueOrderNo) ||
		!validAmount(p.OrderAmount.String()) || p.PayAmount == "" || !validOptionalAmounts(p.PayAmount, p.RealPayAmount) {
		return nil, ErrIdentity
	}
	switch p.Status {
	case "SUCCESS":
		if !validAmount(p.PayAmount.String()) {
			return nil, paywire.ErrMessage
		}
	case "FAIL", "TIME_OUT":
	default:
		return nil, ErrIdentity
	}
	return &p, nil
}

func (c *Client) VerifyRefundNotify(ctx context.Context, form []byte) (*RefundNotification, error) {
	var p RefundNotification
	if err := c.notification(ctx, form, &p); err != nil {
		return nil, err
	}
	if p.ParentMerchantNo != c.ParentMerchantNo || !orderIDPattern.MatchString(p.OrderID) || !orderIDPattern.MatchString(p.RefundRequestID) ||
		!validNoticeID(p.UniqueOrderNo) || !validNoticeID(p.UniqueRefundNo) || !validAmount(p.RefundAmount.String()) ||
		!validOptionalAmounts(p.CashRefundFee, p.RealRefundAmount, p.ReturnMerchantFee, p.SettleRefundAmount) {
		return nil, ErrIdentity
	}
	switch p.Status {
	case "SUCCESS", "FAILED", "CANCEL":
		return &p, nil
	}
	return nil, ErrIdentity
}

func (c *Client) VerifyPayoutNotify(ctx context.Context, form []byte) (*PayoutResult, error) {
	var p PayoutResult
	if err := c.notification(ctx, form, &p); err != nil {
		return nil, err
	}
	if !validPayoutID(p.RequestNo) || !p.validStatus(true) || !validAmount(p.OrderAmount.String()) || !validOptionalAmounts(p.Fee, p.ReceiveAmount, p.DebitAmount) {
		return nil, errors.New("yeepay: incomplete payout notification")
	}
	return &p, nil
}
