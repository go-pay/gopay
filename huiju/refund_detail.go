package huiju

import "context"

// AggregateRefundOrder 保存原退款记录。Version 选择 2.3 或 2.4，TrxNo 是平台退款流水。
// OrderNo 是原支付订单号，只用于通知。单笔查询应答不含原支付单号。
type AggregateRefundOrder struct {
	Version      string
	OrderNo      string
	RefundNo     string
	Amount       string
	TrxNo        string
	FundsAccount string
}

func validRefundAccount(s string) bool {
	return s == "" || s == "ADVANCE" || s == "SETTLED"
}

func (r AggregateRefundOrder) Validate() error {
	if r.Version != "2.3" && r.Version != "2.4" || !validRefundNo(r.RefundNo) || aggregateCents(r.Amount) == "" ||
		r.OrderNo != "" && (!aggregateOrder.MatchString(r.OrderNo) || r.OrderNo == r.RefundNo) ||
		!validFastpayText(r.TrxNo, 50, false) || !validRefundAccount(r.FundsAccount) {
		return ErrInput
	}
	return nil
}

// AggregateRefundResult 为单笔查询或异步通知的签名结果。未回显的字段保持为空。
type AggregateRefundResult struct {
	Version            string
	OrderNo            string
	RefundNo           string
	Amount             string
	TrxNo              string
	Status             string
	Code               string
	FundsAccount       string
	CompleteTime       string
	RefundWay          string
	MarketRefundAmount string
	DiscountAmount     string
}

// AggregateRefundQueryDetail 只按原退款号查单，另核对金额、状态、流水和可选的资金账户。
func (c *JoinClient) AggregateRefundQueryDetail(ctx context.Context, original AggregateRefundOrder) (*AggregateRefundResult, error) {
	if err := original.Validate(); err != nil {
		return nil, err
	}
	query := c.AggregateRefundQuery
	if original.Version == "2.3" {
		query = c.AggregateRefundQueryV23
	}
	data, err := query(ctx, original.RefundNo)
	if err != nil {
		return nil, err
	}
	return original.result(data, false)
}

// VerifyRefundNotifyDetail 对照原支付订单和退款记录验证 2.3 或 2.4 终态通知。
func (c *JoinClient) VerifyRefundNotifyDetail(ctx context.Context, raw []byte, original AggregateRefundOrder) (*AggregateRefundResult, error) {
	if original.Validate() != nil || original.OrderNo == "" || original.Version == "2.3" && original.FundsAccount != "" {
		return nil, ErrInput
	}
	verify := c.VerifyRefundNotify
	if original.Version == "2.3" {
		verify = c.VerifyRefundNotifyV23
	}
	data, err := verify(ctx, raw)
	if err != nil {
		return nil, err
	}
	return original.result(data, true)
}

func (r AggregateRefundOrder) result(v OrderQueryEvidence, notify bool) (*AggregateRefundResult, error) {
	out := &AggregateRefundResult{Version: v["r0_Version"], Status: v["ra_Status"], Code: v["rb_Code"], FundsAccount: v["re_FundsAccount"],
		MarketRefundAmount: v["rd_MarketRefAmount"], DiscountAmount: v["rf_RefundDiscountAmount"]}
	if notify {
		out.OrderNo, out.RefundNo = v["r2_OrderNo"], v["r3_RefundOrderNo"]
		out.Amount, out.TrxNo = v["r4_RefundAmount"], v["r5_RefundTrxNo"]
		out.CompleteTime, out.RefundWay = v["r6_RefundCompleteTime"], v["r7_RefundWay"]
		if out.OrderNo != r.OrderNo {
			return nil, ErrIdentity
		}
	} else {
		out.RefundNo = v["r2_RefundOrderNo"]
		out.Amount, out.TrxNo = v["r3_RefundAmount"], v["r4_RefundTrxNo"]
		out.CompleteTime, out.RefundWay = v["r5_RefundCompleteTime"], v["r8_RefundWay"]
	}
	if out.Version != r.Version || out.RefundNo != r.RefundNo || aggregateCents(out.Amount) != aggregateCents(r.Amount) ||
		out.Status == "" || !validRefundState(out.Status, out.Code) ||
		!validFastpayText(out.TrxNo, 50, notify || out.Status == RefundQueryStatusSuccess) || r.TrxNo != "" && r.TrxNo != out.TrxNo ||
		!validRefundAccount(out.FundsAccount) || r.FundsAccount != "" && r.FundsAccount != out.FundsAccount ||
		!validCompleteTime(out.CompleteTime, false) || out.Status == RefundQueryStatusProcessing && out.CompleteTime != "" {
		return nil, ErrIdentity
	}
	for _, amount := range []string{out.MarketRefundAmount, out.DiscountAmount} {
		if amount != "" && !aggregateYuan.MatchString(amount) {
			return nil, ErrIdentity
		}
	}
	switch out.RefundWay {
	case "", "ORIGINAL", "BALANCE", "OTHER_BALANCE", "OTHER_BANKCARD":
	default:
		return nil, ErrIdentity
	}
	return out, nil
}
