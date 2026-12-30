package huiju

import (
	"context"
	"net/url"
)

// 发货管理的冻结状态与支付、退款的交易状态彼此独立。
const (
	FundsUnfrozen = "100"
	FundsFrozen   = "101"
)

// PlatformRefund 保存商户已核实的付款和平台退款指令，金额单位元。
type PlatformRefund struct {
	OrderNo      string
	RefundNo     string
	OrderAmount  string
	RefundAmount string
}

func (r PlatformRefund) Validate() error {
	if !aggregateOrder.MatchString(r.OrderNo) || !aggregateOrder.MatchString(r.RefundNo) ||
		aggregateCents(r.OrderAmount) == "" || aggregateCents(r.RefundAmount) == "" || !validRefundBalance(r.OrderAmount, r.RefundAmount) {
		return ErrInput
	}
	return nil
}

func validFundsFields(n OrderQueryEvidence, notification bool) bool {
	amount := n["r4_OrderAmount"]
	if amount != "" && aggregateCents(amount) == "" {
		return false
	}
	if notification && (amount == "" || n["r3_TrxNo"] == "" || n["r5_Fee"] == "" || n["r6_FreezeAmount"] == "" || n["r8_UnfreezeAmount"] == "") {
		return false
	}
	for _, name := range []string{"r5_Fee", "r6_FreezeAmount", "r7_RefundAmount", "r8_UnfreezeAmount"} {
		if v := n[name]; v != "" && !aggregateYuan.MatchString(v) {
			return false
		}
	}
	if amount != "" && n["r7_RefundAmount"] != "" && !validRefundBalance(amount, n["r7_RefundAmount"]) {
		return false
	}
	if n["r6_FreezeAmount"] != "" && n["r8_UnfreezeAmount"] != "" && !validRefundBalance(n["r6_FreezeAmount"], n["r8_UnfreezeAmount"]) {
		return false
	}
	if !validCompleteTime(n["r9_UnfreezeTime"], notification) {
		return false
	}
	if !notification && n["ra_Status"] == FundsFrozen && (aggregateCents(n["r8_UnfreezeAmount"]) != "" || n["r9_UnfreezeTime"] != "") {
		return false
	}
	return validFastpayText(n["r3_TrxNo"], 50, notification) && validFastpayText(n["rd_BankTrxNo"], 50, false)
}

// QueryFunds 查询发货管理订单。协议可选字段未返回时保持缺失，不补造金额或状态。
func (c *JoinClient) QueryFunds(ctx context.Context, order string) (OrderQueryEvidence, error) {
	if c == nil || !aggregateOrder.MatchString(order) {
		return nil, ErrInput
	}
	f := url.Values{"p0_Version": {"1.0"}, "p1_MerchantNo": {c.MerchantNo}, "p2_OrderNo": {order}}
	n, err := c.verifiedTradeRt(ctx, "queryFundsControlOrder", f, fundsFields)
	if err != nil {
		return nil, err
	}
	state := n["ra_Status"]
	if n["r0_Version"] != "1.0" || n["r2_OrderNo"] != order || n["rb_Code"] == "" ||
		state != "" && state != FundsUnfrozen && state != FundsFrozen || !validFundsFields(n, false) {
		return nil, ErrIdentity
	}
	return n, nil
}

// QueryFundsDetail 只在成功响应同时回显原单金额、流水和资金状态时返回。
func (c *JoinClient) QueryFundsDetail(ctx context.Context, order, amount, transaction string) (OrderQueryEvidence, error) {
	if aggregateCents(amount) == "" || !validFastpayText(transaction, 50, false) {
		return nil, ErrInput
	}
	n, err := c.QueryFunds(ctx, order)
	if err != nil {
		return nil, err
	}
	if n["rb_Code"] != "100" || n["ra_Status"] == "" || n["r3_TrxNo"] == "" || transaction != "" && n["r3_TrxNo"] != transaction ||
		aggregateCents(n["r4_OrderAmount"]) != aggregateCents(amount) {
		return nil, ErrIdentity
	}
	return n, nil
}

// VerifyUnfreezeNotify 验证 V2.6.12 §4.5 的 9 个通知签名字段。
func (c *JoinClient) VerifyUnfreezeNotify(ctx context.Context, raw []byte) (OrderQueryEvidence, error) {
	n, err := c.notice(ctx, "unfreezeNotify", raw, unfreezeFields)
	if err != nil {
		return nil, err
	}
	if !validFundsFields(n, true) {
		return nil, ErrIdentity
	}
	return n, nil
}

// VerifyUnfreezeNotifyDetail 将解冻通知绑定原支付商户单、平台流水和订单金额。
func (c *JoinClient) VerifyUnfreezeNotifyDetail(ctx context.Context, raw []byte, order, amount, transaction string) (OrderQueryEvidence, error) {
	if !aggregateOrder.MatchString(order) || aggregateCents(amount) == "" || !validFastpayText(transaction, 50, true) {
		return nil, ErrInput
	}
	n, err := c.VerifyUnfreezeNotify(ctx, raw)
	if err != nil {
		return nil, err
	}
	if n["r2_OrderNo"] != order || n["r3_TrxNo"] != transaction || aggregateCents(n["r4_OrderAmount"]) != aggregateCents(amount) {
		return nil, ErrIdentity
	}
	return n, nil
}

// VerifyPlatformRefundNotify 验证 V2.6.12 §4.7 的 8 个签名字段，r7_OrderStatus 只表示解冻状态。
func (c *JoinClient) VerifyPlatformRefundNotify(ctx context.Context, raw []byte) (OrderQueryEvidence, error) {
	n, err := c.notice(ctx, "platformRefundNotify", raw, platformRefundFields)
	if err != nil {
		return nil, err
	}
	r := PlatformRefund{OrderNo: n["r2_OrderNo"], RefundNo: n["r3_RefundOrderNo"], OrderAmount: n["r4_OrderAmount"], RefundAmount: n["r5_RefundAmount"]}
	if n["r0_Version"] != "1.0" || r.Validate() != nil || !validCompleteTime(n["r6_RefundTime"], true) ||
		n["r7_OrderStatus"] != FundsUnfrozen && n["r7_OrderStatus"] != FundsFrozen {
		return nil, ErrIdentity
	}
	return n, nil
}

// VerifyPlatformRefundNotifyDetail 对照已有记录校验原支付号、退款号和两种金额。
func (c *JoinClient) VerifyPlatformRefundNotifyDetail(ctx context.Context, raw []byte, expected PlatformRefund) (OrderQueryEvidence, error) {
	if err := expected.Validate(); err != nil {
		return nil, err
	}
	n, err := c.VerifyPlatformRefundNotify(ctx, raw)
	if err != nil {
		return nil, err
	}
	if n["r2_OrderNo"] != expected.OrderNo || n["r3_RefundOrderNo"] != expected.RefundNo ||
		aggregateCents(n["r4_OrderAmount"]) != aggregateCents(expected.OrderAmount) ||
		aggregateCents(n["r5_RefundAmount"]) != aggregateCents(expected.RefundAmount) {
		return nil, ErrIdentity
	}
	return n, nil
}
