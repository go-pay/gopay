package huiju

import (
	"context"
	"errors"
	"net/url"
	"strings"
)

// AggregateClose submits an unpaid-order close for the original, verified
// FrpCode. It does not cancel agreement payments or refund successful orders.
// The merchant must query the original order even after an acknowledgement.
// Reference: Joinpay-Official/hj-payment-skills, aggregation-query, closeOrder.
func (c *JoinClient) AggregateClose(ctx context.Context, order, product string) error {
	if ctx == nil || c == nil || strings.TrimSpace(c.MerchantNo) == "" || !aggregateOrder.MatchString(order) || !aggregateOrder.MatchString(product) {
		return errors.New("汇聚关单缺少原订单或支付产品")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	form := url.Values{"p0_Version": {"1.0"}, "p1_MerchantNo": {c.MerchantNo}, "p2_OrderNo": {order}, "p3_FrpCode": {product}}
	r, err := c.verifiedTradeRt(ctx, "closeOrder", form, []string{"r0_Version", "r1_MerchantNo", "r2_OrderNo", "r3_FrpCode", "ra_Code", "rb_CodeMsg"})
	if err != nil {
		return err
	}
	if r["r0_Version"] != "1.0" || r["r2_OrderNo"] != order || (r["r3_FrpCode"] != "" && r["r3_FrpCode"] != product) || r["ra_Code"] != "100" {
		return errors.New("汇聚关单受理结果待核实")
	}
	return nil
}

// AggregateCloseWithTrade closes an unpaid order while retaining the
// previously verified platform trade number when the protocol requires it.
func (c *JoinClient) AggregateCloseWithTrade(ctx context.Context, order, product, trade string) error {
	if ctx == nil || c == nil || strings.TrimSpace(c.MerchantNo) == "" || !aggregateOrder.MatchString(order) || !aggregateOrder.MatchString(product) || !validFastpayText(trade, 60, true) {
		return errors.New("汇聚关单缺少原订单、支付产品或平台流水")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	form := url.Values{"p0_Version": {"1.0"}, "p1_MerchantNo": {c.MerchantNo}, "p2_OrderNo": {order}, "p3_FrpCode": {product}, "p4_TrxNo": {trade}}
	r, err := c.verifiedTradeRt(ctx, "closeOrder", form, []string{"r0_Version", "r1_MerchantNo", "r2_OrderNo", "r3_FrpCode", "ra_Code", "rb_CodeMsg"})
	if err != nil {
		return err
	}
	if r["r0_Version"] != "1.0" || r["r1_MerchantNo"] != c.MerchantNo || r["r2_OrderNo"] != order || r["r3_FrpCode"] != "" && r["r3_FrpCode"] != product || r["ra_Code"] != "100" {
		return errors.New("汇聚关单受理结果待核实")
	}
	return nil
}
