package huiju

import (
	"context"
	"errors"
	"regexp"
	"strings"
)

// V2.6.12 §4.1 聚合支付同步应答签名顺序。
var unionPrepayFields = []string{
	"r0_Version", "r1_MerchantNo", "r2_OrderNo", "r3_Amount", "r4_Cur", "r5_Mp",
	"r6_FrpCode", "r7_TrxNo", "r8_MerchantBankCode", "r9_SubMerchantNo", "ra_Code", "rb_CodeMsg", "rc_Result", "rd_Pic",
}
var aggregateYuan = regexp.MustCompile(`^[0-9]{1,14}(\.[0-9]{1,2})?$`)
var unionTicket = regexp.MustCompile(`^[0-9]{1,64}$`)
var aggregateResponseCode = regexp.MustCompile(`^[0-9]{1,10}$`)

// UnionAppPrepayError carries the signed prepayment response, including its
// original operation. Message is for redacted diagnostics only.
type UnionAppPrepayError struct {
	Code            string
	Message         string
	OriginalMatched bool
	HasTicket       bool
}

func (e *UnionAppPrepayError) Error() string { return "汇聚云闪付预下单返回码 " + e.Code }

// Rejected identifies a definitive rejection of this exact submission. A duplicate,
// timeout, or response for an unmatched order never releases the original payment.
func (e *UnionAppPrepayError) Rejected() bool {
	if !e.OriginalMatched || e.HasTicket {
		return false
	}
	if e.Code == "101" {
		for _, ambiguous := range []string{"重复", "已存在", "已支付", "已受理", "处理中", "已创建", "超时", "系统异常", "系统忙", "未知"} {
			if strings.Contains(e.Message, ambiguous) {
				return false
			}
		}
		return true
	}
	return prepayRejectionCode(e.Code)
}

// Aggregate payment response codes, V2.6.12 §7.1. System errors, duplicates
// and unknown codes are not proof that an order was rejected.
func prepayRejectionCode(code string) bool {
	switch code {
	case "10080002", "10080004", "10080005", "10080007", "10080013", "10080014", "10080017", "10080018",
		"10080042", "10080043", "10080056", "10080059", "10080061", "10080063", "10080064", "10080075", "10080078", "10080080",
		"10080083", "10080084", "10080085", "10080086", "10080087", "10083009", "10083011", "10084000", "10084001", "10084002", "10084003", "10084004", "10084005",
		"20210001", "20210002", "20220001", "20220002", "20220007", "20220008":
		return true
	}
	return false
}

func (e *UnionAppPrepayError) Processing() bool {
	return e.OriginalMatched && prepayProcessingCode(e.Code)
}

func prepayProcessingCode(code string) bool {
	return code == "102" || code == "10083001"
}

func aggregateCents(s string) string {
	if !aggregateYuan.MatchString(s) {
		return ""
	}
	whole, frac, _ := strings.Cut(s, ".")
	return strings.TrimLeft(whole+(frac + "00")[:2], "0")
}

// IsUnionAppProduct identifies the JoinPay products served by the UnionPay mobile control.
func IsUnionAppProduct(product string) bool {
	return product == TradeType_Unionpay_App || product == TradeType_Unionpay_Cashier
}

// UnionAppPrepay returns a TN only from a signed response for the original order, amount and product.
func (c *JoinClient) UnionAppPrepay(ctx context.Context, b BodyMap) (OrderQueryEvidence, error) {
	product := b.Get("q1_FrpCode")
	if !IsUnionAppProduct(product) {
		return nil, ErrInput
	}
	return c.AggregatePrepay(ctx, b)
}

func unionPrepayResult(r OrderQueryEvidence, product, order, amount string) (OrderQueryEvidence, error) {
	// Both the current table (2.6) and the merchant's mobile control example (1.0)
	// require an authenticated version, echoed transaction type and the original amount.
	matches := (r["r0_Version"] == "2.6" || r["r0_Version"] == "1.0") && r["r2_OrderNo"] == order &&
		r["r4_Cur"] == "1" && r["r6_FrpCode"] == product && aggregateCents(r["r3_Amount"]) == aggregateCents(amount)
	if code := r["ra_Code"]; code != "100" {
		if !aggregateResponseCode.MatchString(code) {
			return nil, errors.New("汇聚未返回有效的预下单响应码")
		}
		return nil, &UnionAppPrepayError{Code: code, Message: r["rb_CodeMsg"], OriginalMatched: matches, HasTicket: unionTicket.MatchString(r["rc_Result"])}
	}
	if !matches || r["r7_TrxNo"] == "" || !unionTicket.MatchString(r["rc_Result"]) {
		return nil, errors.New("汇聚银联App返回的原单、金额或控件流水无效")
	}
	return r, nil
}

func (c *JoinClient) UnionAppQuery(ctx context.Context, order string) (OrderQueryEvidence, error) {
	return c.UnionAppQueryForProduct(ctx, order, TradeType_Unionpay_App)
}

// UnionAppQueryForProduct checks the signed result against the frozen original product.
func (c *JoinClient) UnionAppQueryForProduct(ctx context.Context, order, product string) (OrderQueryEvidence, error) {
	if c == nil || order == "" || !IsUnionAppProduct(product) {
		return nil, errors.New("缺少有效的云闪付原订单或产品")
	}
	r, err := c.AggregateQuery(ctx, order)
	if err != nil {
		return nil, err
	}
	if r["r0_Version"] != "2.6" || r["r2_OrderNo"] != order || (r["rb_Code"] == "100" && r["r8_FrpCode"] != product) {
		return nil, errors.New("汇聚查单返回的原单或银联产品不匹配")
	}
	return r, nil
}
