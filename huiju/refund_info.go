package huiju

import (
	"context"
	"net/url"
	"strconv"

	"github.com/go-pay/gopay"
	"github.com/go-pay/gopay/internal/paywire"
)

// 官方 QueryRefundInfoExample.java 读取 r3 至 r7 和 rb、rc。按聚合协议的
// 字段名顺序拼原值，r7 在验签前必须保持为字符串，不能展开、排序或重新编码。
var refundInfoFields = []string{
	"r0_Version", "r1_MerchantNo", "r2_OrderNo", "r3_OrderAmount", "r4_MarketAmount",
	"r5_RemainOrderAmount", "r6_RemainMarketAmount", "r7_RefundInfo", "rb_Code", "rc_CodeMsg",
}

// RefundInfoResponse 是原支付单维度的汇总。Records 保留列表顺序和数字原文。
// 单笔退款终态应另用 AggregateRefundQuery 或 AggregateRefundQueryV23 核对。
type RefundInfoResponse struct {
	Version            string          `json:"r0_Version"`
	MerchantNo         string          `json:"r1_MerchantNo"`
	OrderNo            string          `json:"r2_OrderNo"`
	OrderAmount        string          `json:"r3_OrderAmount"`
	MarketAmount       string          `json:"r4_MarketAmount"`
	RemainOrderAmount  string          `json:"r5_RemainOrderAmount"`
	RemainMarketAmount string          `json:"r6_RemainMarketAmount"`
	RefundInfo         string          `json:"r7_RefundInfo"`
	Code               string          `json:"rb_Code"`
	CodeMsg            string          `json:"rc_CodeMsg"`
	Records            []gopay.BodyMap `json:"-"`
}

// MatchesOrderAmount 将成功查询的订单金额与已保存的原支付金额（元）精确比对。
func (r *RefundInfoResponse) MatchesOrderAmount(amount string) bool {
	if r == nil || r.Code != "100" {
		return false
	}
	cents := aggregateCents(amount)
	return cents != "" && cents == aggregateCents(r.OrderAmount)
}

// QueryRefundInfo 按汇聚协议版本矩阵上送 2.3，查询一笔支付下的退款记录。
func (c *JoinClient) QueryRefundInfo(ctx context.Context, orderNo string) (*RefundInfoResponse, error) {
	return c.queryRefundInfo(ctx, orderNo, "2.3")
}

// QueryRefundInfoWithoutVersion 按汇聚官方 Go、Java 示例省略 p0_Version。
// 仅用于明确采用这个请求格式的商户，失败时不会换版本重试。
func (c *JoinClient) QueryRefundInfoWithoutVersion(ctx context.Context, orderNo string) (*RefundInfoResponse, error) {
	return c.queryRefundInfo(ctx, orderNo, "")
}

func (c *JoinClient) queryRefundInfo(ctx context.Context, orderNo, version string) (*RefundInfoResponse, error) {
	if c == nil || !aggregateOrder.MatchString(orderNo) {
		return nil, ErrInput
	}
	var form = url.Values{"p1_MerchantNo": {c.MerchantNo}, "p2_OrderNo": {orderNo}}
	if version != "" {
		form.Set("p0_Version", version)
	}
	v, err := c.verifiedTradeRt(ctx, "queryRefundInfo", form, refundInfoFields)
	if err != nil {
		return nil, err
	}
	if v["r1_MerchantNo"] != c.MerchantNo || v["r2_OrderNo"] != orderNo || v["r0_Version"] != "" && v["r0_Version"] != "2.3" || v["rb_Code"] == "" {
		return nil, ErrIdentity
	}
	var r = RefundInfoResponse{
		Version: v["r0_Version"], MerchantNo: v["r1_MerchantNo"], OrderNo: v["r2_OrderNo"],
		Code: v["rb_Code"], CodeMsg: v["rc_CodeMsg"],
	}
	// 20090022 等非成功响应只返回已签名的身份和错误码，不虚构金额或记录。
	if r.Code != "100" {
		return &r, nil
	}
	r.OrderAmount, r.MarketAmount = v["r3_OrderAmount"], v["r4_MarketAmount"]
	r.RemainOrderAmount, r.RemainMarketAmount = v["r5_RemainOrderAmount"], v["r6_RemainMarketAmount"]
	if aggregateCents(r.OrderAmount) == "" || !validRefundBalance(r.OrderAmount, r.RemainOrderAmount) {
		return nil, ErrIdentity
	}
	if (r.MarketAmount != "" || r.RemainMarketAmount != "") && !validRefundBalance(r.MarketAmount, r.RemainMarketAmount) {
		return nil, ErrIdentity
	}
	r.RefundInfo = v["r7_RefundInfo"]
	r.Records, err = parseRefundInfo(r.RefundInfo)
	if err != nil {
		return nil, err
	}
	return &r, nil
}

func validRefundBalance(total, remain string) bool {
	if !aggregateYuan.MatchString(total) || !aggregateYuan.MatchString(remain) {
		return false
	}
	// 验证格式后，金额至多 16 位分。aggregateCents 用空串表示零。
	a, err := strconv.ParseUint("0"+aggregateCents(total), 10, 64)
	if err != nil {
		return false
	}
	b, err := strconv.ParseUint("0"+aggregateCents(remain), 10, 64)
	return err == nil && b <= a
}

func parseRefundInfo(data string) ([]gopay.BodyMap, error) {
	var records []gopay.BodyMap
	if err := paywire.DecodeArray([]byte(data), 2<<20, &records); err != nil {
		return nil, err
	}
	for _, row := range records {
		if len(row) == 0 {
			return nil, paywire.ErrMessage
		}
	}
	return records, nil
}
