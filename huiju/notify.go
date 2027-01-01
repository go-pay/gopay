package huiju

import (
	"bytes"
	"context"
	"slices"

	"github.com/go-pay/gopay/internal/paywire"
)

const NotifySuccess = "success"

// V2.6.12 tables 4.1.6 and 4.3.8 differ from their query counterparts.
var payNoticeFields = []string{
	"r0_Version", "r1_MerchantNo", "r2_OrderNo", "r3_Amount", "r4_Cur", "r5_Mp", "r6_Status", "r7_TrxNo", "r8_BankOrderNo", "r9_BankTrxNo",
	"ra_PayTime", "rb_DealTime", "rc_BankCode", "rd_OpenId", "re_DiscountAmount", "rh_cardType", "rj_Fee", "rk_FrpCode", "rl_ContractId", "rm_SpecialInfo", "ro_SettleAmount",
}
var refundNoticeFieldsV23 = []string{
	"r0_Version", "r1_MerchantNo", "r2_OrderNo", "r3_RefundOrderNo", "r4_RefundAmount", "r5_RefundTrxNo", "r6_RefundCompleteTime", "r7_RefundWay", "r8_ReceiveAccountNo",
	"ra_Status", "rb_Code", "rc_CodeMsg",
}
var refundNoticeFieldsV24 = append(slices.Clone(refundNoticeFieldsV23), "rd_MarketRefAmount", "re_FundsAccount", "rf_RefundDiscountAmount")

var unfreezeFields = []string{"r1_MerchantNo", "r2_OrderNo", "r3_TrxNo", "r4_OrderAmount", "r5_Fee", "r6_FreezeAmount", "r7_RefundAmount", "r8_UnfreezeAmount", "r9_UnfreezeTime"}
var fundsFields = []string{"r0_Version", "r1_MerchantNo", "r2_OrderNo", "r3_TrxNo", "r4_OrderAmount", "r5_Fee", "r6_FreezeAmount", "r7_RefundAmount", "r8_UnfreezeAmount", "r9_UnfreezeTime", "ra_Status", "rb_Code", "rc_CodeMsg", "rd_BankTrxNo"}
var platformRefundFields = []string{"r0_Version", "r1_MerchantNo", "r2_OrderNo", "r3_RefundOrderNo", "r4_OrderAmount", "r5_RefundAmount", "r6_RefundTime", "r7_OrderStatus"}

func (c *JoinClient) notice(ctx context.Context, kind string, raw []byte, fields []string) (OrderQueryEvidence, error) {
	if len(raw) > paywire.Limit {
		return nil, paywire.ErrTooLarge
	}
	var out OrderQueryEvidence
	var err error
	if bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{")) {
		out, err = c.verifyAggregate(ctx, kind, raw, fields)
	} else {
		v, parseErr := paywire.Form(raw)
		if parseErr != nil {
			return nil, parseErr
		}
		obj := make(map[string]any, len(v))
		for k, vs := range v {
			obj[k] = vs[0]
		}
		out, err = c.verifyAggregateFields(ctx, kind, obj, fields)
	}
	if err != nil {
		return nil, err
	}
	if !aggregateOrder.MatchString(out["r2_OrderNo"]) {
		return nil, ErrIdentity
	}
	return out, nil
}

// VerifyPaymentNotify accepts a raw GET query, POST form or JSON body.
// Unknown fields are excluded from the authenticated result.
func (c *JoinClient) VerifyPaymentNotify(ctx context.Context, raw []byte) (OrderQueryEvidence, error) {
	n, err := c.notice(ctx, "paymentNotify", raw, payNoticeFields)
	if err != nil {
		return nil, err
	}
	if n["r0_Version"] != "2.6" || n["r4_Cur"] != "1" || aggregateCents(n["r3_Amount"]) == "" || n["r7_TrxNo"] == "" || n["r6_Status"] != "100" && n["r6_Status"] != "101" {
		return nil, ErrIdentity
	}
	return n, nil
}

// VerifyRefundNotify 验证 2.4 聚合退款通知，包括第 15 位退款优惠金额。
func (c *JoinClient) VerifyRefundNotify(ctx context.Context, raw []byte) (OrderQueryEvidence, error) {
	return c.verifyRefundNotify(ctx, raw, "2.4", refundNoticeFieldsV24)
}

// VerifyRefundNotifyV23 验证 2.3 聚合退款通知，按文档 64 的 12 个位置验签。
func (c *JoinClient) VerifyRefundNotifyV23(ctx context.Context, raw []byte) (OrderQueryEvidence, error) {
	return c.verifyRefundNotify(ctx, raw, "2.3", refundNoticeFieldsV23)
}

func (c *JoinClient) verifyRefundNotify(ctx context.Context, raw []byte, version string, fields []string) (OrderQueryEvidence, error) {
	n, err := c.notice(ctx, "refundNotify", raw, fields)
	if err != nil {
		return nil, err
	}
	if n["r0_Version"] != version || !validRefundNo(n["r3_RefundOrderNo"]) || aggregateCents(n["r4_RefundAmount"]) == "" || n["r5_RefundTrxNo"] == "" {
		return nil, ErrIdentity
	}
	status := n["ra_Status"]
	if status != RefundQueryStatusSuccess && status != RefundQueryStatusFailed || !validRefundState(status, n["rb_Code"]) {
		return nil, ErrIdentity
	}
	return n, nil
}
