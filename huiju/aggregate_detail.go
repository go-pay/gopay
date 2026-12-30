package huiju

import "context"

// AggregateOrder 表示从本地订单取得的预期值。金额单位元，平台流水和原支付产品已知时应传入。
type AggregateOrder struct {
	OrderNo string
	Amount  string
	TrxNo   string
	FrpCode string
}

func (r AggregateOrder) Validate() error {
	if !aggregateOrder.MatchString(r.OrderNo) || aggregateCents(r.Amount) == "" || !validFastpayText(r.TrxNo, 60, false) ||
		r.FrpCode != "" && !aggregateOrder.MatchString(r.FrpCode) {
		return ErrInput
	}
	return nil
}

// AggregateQueryDetail 仅向平台发送查询字段，在本地核对原支付金额、产品和流水。
func (c *JoinClient) AggregateQueryDetail(ctx context.Context, original AggregateOrder) (OrderQueryEvidence, error) {
	if err := original.Validate(); err != nil {
		return nil, err
	}
	result, err := c.AggregateQuery(ctx, original.OrderNo)
	if err != nil {
		return nil, err
	}
	if result["rb_Code"] != "100" {
		return nil, &AggregateError{Code: result["rb_Code"]}
	}
	switch result["ra_Status"] {
	case "100", "101", "102", "105":
	default:
		return nil, ErrIdentity
	}
	if !original.matches(result, "r5_TrxNo", "r8_FrpCode", "r7_Fee") {
		return nil, ErrIdentity
	}
	return result, nil
}

// VerifyPaymentNotifyDetail 使用独立的通知签名表校验后台支付通知，并核对已保存的原单。
func (c *JoinClient) VerifyPaymentNotifyDetail(ctx context.Context, raw []byte, original AggregateOrder) (OrderQueryEvidence, error) {
	if err := original.Validate(); err != nil {
		return nil, err
	}
	result, err := c.VerifyPaymentNotify(ctx, raw)
	if err != nil {
		return nil, err
	}
	if !original.matches(result, "r7_TrxNo", "rk_FrpCode", "rj_Fee") {
		return nil, ErrIdentity
	}
	return result, nil
}

func (r AggregateOrder) matches(v OrderQueryEvidence, trx, product, fee string) bool {
	if r.OrderNo != v["r2_OrderNo"] || aggregateCents(r.Amount) != aggregateCents(v["r3_Amount"]) ||
		r.TrxNo != "" && r.TrxNo != v[trx] || r.FrpCode != "" && r.FrpCode != v[product] {
		return false
	}
	for _, k := range []string{fee, "re_DiscountAmount", "ro_SettleAmount"} {
		if raw := v[k]; raw != "" && !aggregateYuan.MatchString(raw) {
			return false
		}
	}
	return v["ro_SettleAmount"] == "" || validRefundBalance(v["r3_Amount"], v["ro_SettleAmount"])
}
