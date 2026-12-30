package huiju

import (
	"context"
	"net/url"
	"slices"
)

// 2.3 文档 177 的前 13 个位置与 V2.6.12 表 4-11 一致。2.4 增加第 14 位退款优惠金额。
var refundQueryFieldsV23 = []string{
	"r0_Version", "r1_MerchantNo", "r2_RefundOrderNo", "r3_RefundAmount", "r4_RefundTrxNo", "r5_RefundCompleteTime",
	"r8_RefundWay", "r9_ReceiveAccountNo", "ra_Status", "rb_Code", "rc_CodeMsg", "rd_MarketRefAmount", "re_FundsAccount",
}

var refundQueryFieldsV24 = append(slices.Clone(refundQueryFieldsV23), "rf_RefundDiscountAmount")

// AggregateRefundQuery 按商户退款订单号查询 2.4 单笔退款。
func (c *JoinClient) AggregateRefundQuery(ctx context.Context, refund string) (OrderQueryEvidence, error) {
	return c.queryRefund(ctx, refund, "2.4", refundQueryFieldsV24)
}

// AggregateRefundQueryV23 按 2.3 查询单笔退款，不自动切换协议版本。
func (c *JoinClient) AggregateRefundQueryV23(ctx context.Context, refund string) (OrderQueryEvidence, error) {
	return c.queryRefund(ctx, refund, "2.3", refundQueryFieldsV23)
}

func (c *JoinClient) queryRefund(ctx context.Context, refund, version string, fields []string) (OrderQueryEvidence, error) {
	if c == nil || !validRefundNo(refund) {
		return nil, ErrInput
	}
	var form = url.Values{"p0_Version": {version}, "p1_MerchantNo": {c.MerchantNo}, "p2_RefundOrderNo": {refund}}
	r, err := c.verifiedTradeRt(ctx, "queryRefund", form, fields)
	if err != nil {
		return nil, err
	}
	if r["r0_Version"] != version || r["r2_RefundOrderNo"] != refund || !validRefundState(r["ra_Status"], r["rb_Code"]) {
		return nil, ErrIdentity
	}
	if (r["rb_Code"] == "100" || r["r3_RefundAmount"] != "") && aggregateCents(r["r3_RefundAmount"]) == "" {
		return nil, ErrIdentity
	}
	for _, key := range []string{"rd_MarketRefAmount", "rf_RefundDiscountAmount"} {
		if amount := r[key]; amount != "" && !aggregateYuan.MatchString(amount) {
			return nil, ErrIdentity
		}
	}
	return r, nil
}

// ra_Status 退款状态
const (
	RefundQueryStatusSuccess    = "100" // 成功
	RefundQueryStatusFailed     = "101" // 失败
	RefundQueryStatusProcessing = "102" // 处理中
)

// RefundQueryResponse 退款查询应答(新接口 JSON)
type RefundQueryResponse struct {
	R0Version            string `json:"r0_Version"`
	R1MerchantNo         string `json:"r1_MerchantNo"`
	R2RefundOrderNo      string `json:"r2_RefundOrderNo"`
	R3RefundAmount       string `json:"r3_RefundAmount"`       // 退款金额(元)
	R4RefundTrxNo        string `json:"r4_RefundTrxNo"`        // 退款流水号
	R5RefundCompleteTime string `json:"r5_RefundCompleteTime"` // 退款完成时间
	R9ReceiveAccountNo   string `json:"r9_ReceiveAccountNo"`   // 退款入账账户
	RaStatus             string `json:"ra_Status"`             // 100成功/101失败/102处理中
	RbCode               string `json:"rb_Code"`               // 响应码
	RcCodeMsg            string `json:"rc_CodeMsg"`            // 响应码描述
	Hmac                 string `json:"hmac"`
}

// IsSuccess 退款是否已成功到账
func (r *RefundQueryResponse) IsSuccess() bool {
	return r != nil && r.RaStatus == RefundQueryStatusSuccess && r.RbCode == "100"
}

// QueryRefundStatus 返回 2.4 退款查询中已验签的字段，Hmac 留空。
func (c *JoinClient) QueryRefundStatus(id string) (*RefundQueryResponse, error) {
	v, err := c.AggregateRefundQuery(c.context(), id)
	if err != nil {
		return nil, err
	}
	return &RefundQueryResponse{
		R0Version: v["r0_Version"], R1MerchantNo: v["r1_MerchantNo"], R2RefundOrderNo: v["r2_RefundOrderNo"],
		R3RefundAmount: v["r3_RefundAmount"], R4RefundTrxNo: v["r4_RefundTrxNo"], R5RefundCompleteTime: v["r5_RefundCompleteTime"],
		R9ReceiveAccountNo: v["r9_ReceiveAccountNo"], RaStatus: v["ra_Status"], RbCode: v["rb_Code"], RcCodeMsg: v["rc_CodeMsg"],
	}, nil
}
