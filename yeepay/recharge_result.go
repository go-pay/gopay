package yeepay

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/go-pay/gopay/internal/paywire"
)

// Validate 校验原充值凭据。金额为原始充值金额，不能用入账金额或手续费替代。
func (r RechargeOrder) Validate() error {
	if r.RequestNo == "" && r.OrderNo == "" || r.RequestNo != "" && !validPayoutID(r.RequestNo) ||
		r.OrderNo != "" && !validPayoutID(r.OrderNo) || !validAmount(r.Amount) ||
		r.PayType != "" && !rechargePayType(r.PayType) && r.PayType != "BANK_TRANSFER_AUTO" ||
		r.AccountType != "" && !rechargeAccount(r.AccountType) {
		return ErrInput
	}
	return nil
}

// QueryRechargeDetail 使用已有的商户充值请求号或易宝充值订单号，只查询一次。
// 同时保存两个单号时选择商户请求号查询，在本地同时核对两个单号。
func (c *Client) QueryRechargeDetail(ctx context.Context, original RechargeOrder) (*RechargeResult, error) {
	if !c.accountConfigured() {
		return nil, ErrConfig
	}
	if err := original.Validate(); err != nil {
		return nil, err
	}
	p := map[string]string{"merchantNo": c.MerchantNo, "parentMerchantNo": c.ParentMerchantNo}
	if original.RequestNo != "" {
		p["requestNo"] = original.RequestNo
	} else {
		p["orderNo"] = original.OrderNo
	}
	raw, err := c.GetQueryContext(ctx, rechargeQueryPath, p)
	if err != nil {
		return nil, err
	}
	return c.rechargeResult(raw, original, true)
}

func (r RechargeOrder) matches(request, order string) bool {
	return validPayoutID(request) && validPayoutID(order) &&
		(r.RequestNo == "" || request == r.RequestNo) && (r.OrderNo == "" || order == r.OrderNo)
}

// 充值、付款和退款共享部分字段。限定产品特有的金额和身份，禁止交叉接收。
func rechargeFields(fields map[string]json.RawMessage, notification bool) bool {
	for _, key := range strings.Fields("orderId uniqueOrderNo refundRequestId uniqueRefundNo refundAmount receiveAmount debitAmount isReversed receiverAccountNo receiverAccountName") {
		if fields[key] != nil {
			return false
		}
	}
	if notification {
		return fields["orderAmount"] == nil && fields["creditAmount"] == nil && fields["returnCode"] == nil
	}
	return fields["amount"] == nil
}

func (c *Client) rechargeResult(raw []byte, expected RechargeOrder, query bool) (*RechargeResult, error) {
	var fields map[string]json.RawMessage
	var v RechargeResult
	if json.Unmarshal(raw, &fields) != nil || !canonicalResultFields(fields) || json.Unmarshal(raw, &v) != nil {
		return nil, paywire.ErrMessage
	}
	if !rechargeFields(fields, false) || v.MerchantNo != c.MerchantNo || !expected.matches(v.RequestNo, v.OrderNo) ||
		!sameAmount(v.OrderAmount.String(), expected.Amount) || !validOptionalAmounts(v.CreditAmount, v.Fee) {
		return nil, ErrIdentity
	}
	if fields["payType"] != nil && (!rechargePayType(v.PayType) && v.PayType != "BANK_TRANSFER_AUTO" || expected.PayType != "" && expected.PayType != v.PayType) ||
		fields["accountType"] != nil && (!rechargeAccount(v.AccountType) || expected.AccountType != "" && expected.AccountType != v.AccountType) {
		return nil, ErrIdentity
	}
	if query {
		if v.PayType == "" || fields["payUrl"] != nil {
			return nil, ErrIdentity
		}
		switch v.Status {
		case "INIT", "ACCOUNTING", "ACCOUNTING_EXCEPTION", "SUCCESS", "FAIL", "CANCELED":
			return &v, nil
		}
		return nil, ErrIdentity
	}
	switch v.Status {
	case "INIT", "PAY_SUCCESS", "SUCCESS", "FAIL":
	default:
		return nil, ErrIdentity
	}
	if v.PayURL != "" && (expected.PayType != RechargeB2B && expected.PayType != RechargeB2C || !callbackURL(v.PayURL)) ||
		v.RemitComment != "" && (expected.PayType != RechargeBankTransfer || !rechargeText(v.RemitComment, 32)) {
		return nil, ErrIdentity
	}
	return &v, nil
}

// VerifyRechargeNotify 对原始 YOP 表单解密验签，并按原充值记录核对。
// ACCOUNTING_EXCEPTION 表示入账异常，只能继续查证。
func (c *Client) VerifyRechargeNotify(ctx context.Context, form []byte, original RechargeOrder) (*RechargeNotification, error) {
	if err := original.Validate(); err != nil {
		return nil, err
	}
	var v RechargeNotification
	if err := c.notification(ctx, form, &v); err != nil {
		return nil, err
	}
	if !original.matches(v.RequestNo, v.OrderNo) || !sameAmount(v.Amount.String(), original.Amount) || !validOptionalAmounts(v.Fee) ||
		!rechargeAccount(v.AccountType) || original.AccountType != "" && original.AccountType != v.AccountType ||
		original.PayType != "" && original.PayType != v.PayType {
		return nil, ErrIdentity
	}
	// 结果通知的支付方式表与下单表不同。未列入表的类型通过原单查询处理。
	switch v.PayType {
	case RechargeBankTransfer, "BANK_TRANSFER_AUTO", RechargeB2B, RechargeB2C:
	default:
		return nil, ErrIdentity
	}
	switch v.Status {
	case "SUCCESS", "FAIL", "ACCOUNTING_EXCEPTION":
		return &v, nil
	}
	return nil, ErrIdentity
}
