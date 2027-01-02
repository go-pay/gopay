package huiju

import (
	"context"
	"regexp"
	"strings"
)

// 网银产品 API V1.15 §4。产品文档版本和报文版本分别维护。
const (
	fastpayPathNetpay   = "/netpay"
	MethodNetbankPrePay = "netPay.prePay"
	MethodNetbankQuery  = "netPay.query"
	MethodNetbankRefund = "netPay.refund"
	NetbankB2C          = "NET_B2C"
	NetbankB2B          = "NET_B2B"
)

var netbankPayWay = regexp.MustCompile(`^([A-Z0-9]{1,10}_)?NET_B2[BC]$`)

// NetbankPrePayReq 网银预下单。金额单位元，商户请求时间使用 TimeLayout。
type NetbankPrePayReq struct {
	OrderNo       string
	ReqTime       string
	Amount        string
	PayWayCode    string
	CallbackURL   string
	OrderDesc     string
	PageURL       string
	CallbackParam string
}

// NetbankPrePayResult 交由用户浏览器 POST 到固定的 GatewayURL，不代表付款成功。
type NetbankPrePayResult struct {
	GatewayURL string
	Params     map[string]string
}

func ValidateNetbankPrePay(req NetbankPrePayReq) error {
	if !validFastpayOrder(req.OrderNo, 32) || !fastpayTime(req.ReqTime) || !validFastpayAmount(req.Amount) ||
		!netbankPayWay.MatchString(req.PayWayCode) || !validFastpayText(req.OrderDesc, 60, true) || !validFastpayText(req.CallbackParam, 50, false) ||
		!validOrderURL(req.CallbackURL) || len(req.CallbackURL) > 256 || !validOrderURL(req.PageURL) || len(req.PageURL) > 256 {
		return ErrInput
	}
	for _, s := range []string{req.OrderDesc, req.CallbackParam, req.CallbackURL, req.PageURL} {
		if strings.ContainsAny(s, "\r\n=|%《<+¥$!@#*&") {
			return ErrInput
		}
	}
	return nil
}

func (c *FastpayClient) NetbankPrePayParams(req NetbankPrePayReq) (*NetbankPrePayResult, error) {
	if err := c.ready(c.context(), fastpayPathNetpay); err != nil {
		return nil, err
	}
	if c.signatureType() != "2" {
		return nil, ErrInput
	}
	if err := ValidateNetbankPrePay(req); err != nil {
		return nil, err
	}
	biz := map[string]any{
		"mch_order_no": req.OrderNo, "mch_req_time": req.ReqTime,
		"order_amount": req.Amount, "pay_way_code": req.PayWayCode,
		"callback_url": req.CallbackURL, "order_desc": req.OrderDesc, "page_url": req.PageURL,
	}
	putIf(biz, "callback_param", req.CallbackParam)
	params, err := c.seal(c.context(), MethodNetbankPrePay, "1.0", biz, nil)
	if err != nil {
		return nil, err
	}
	return &NetbankPrePayResult{GatewayURL: c.baseURL + fastpayPathNetpay, Params: params}, nil
}

type NetbankQueryReq struct {
	OrderNo    string
	OrgReqTime string
	JpOrderNo  string
}

// ValidateNetbankQuery 预下单允许 32 位，1.1 查询表的商户单号上限为 15 位。
// 长单号须同时提供已保存的汇聚流水号，仅上送后者，商户单号仍在本地比对。
func ValidateNetbankQuery(req NetbankQueryReq) error {
	if err := ValidateFastpayQuery(FastpayQueryReq(req)); err != nil {
		return err
	}
	if len(req.OrderNo) > 15 && req.JpOrderNo == "" || len(req.JpOrderNo) > 35 {
		return ErrInput
	}
	return nil
}

// NetbankQuery 使用 1.1 报文，不自动重试或回落到旧版本。
func (c *FastpayClient) NetbankQuery(req NetbankQueryReq) (*FastpayResp, error) {
	return c.netbankQuery(req, "1.1")
}

// NetbankQueryV10 保留旧版 1.0 报文，仅用于明确签约旧版的调用方。
func (c *FastpayClient) NetbankQueryV10(req NetbankQueryReq) (*FastpayResp, error) {
	return c.netbankQuery(req, "1.0")
}

func (c *FastpayClient) netbankQuery(req NetbankQueryReq, version string) (*FastpayResp, error) {
	if c == nil || c.signatureType() != "2" {
		return nil, ErrInput
	}
	if version == "1.1" {
		if err := ValidateNetbankQuery(req); err != nil {
			return nil, err
		}
	} else if err := ValidateFastpayQuery(FastpayQueryReq(req)); err != nil {
		return nil, err
	}
	biz := map[string]any{"org_mch_req_time": req.OrgReqTime}
	if version == "1.0" || len(req.OrderNo) <= 15 {
		putIf(biz, "mch_order_no", req.OrderNo)
	}
	putIf(biz, "jp_order_no", req.JpOrderNo)
	r, err := c.DoRequest(fastpayPathQuery, MethodNetbankQuery, version, biz, "")
	if err != nil {
		return nil, err
	}
	if r.AcceptOK() && r.BizCode == "JS000000" && req.OrderNo != "" && r.Data["mch_order_no"] != req.OrderNo {
		return nil, ErrIdentity
	}
	return r, nil
}

// QueryNetbankDetail 验证支付产品、订单标识、原交易下单时间和金额。
func (c *FastpayClient) QueryNetbankDetail(ctx context.Context, req NetbankQueryReq, amount, product string) (*FastpayPayment, error) {
	if ctx == nil || !validFastpayAmount(amount) || !netbankProduct(product) {
		return nil, ErrInput
	}
	r, err := c.WithContext(ctx).NetbankQuery(req)
	if err != nil {
		return nil, err
	}
	var p FastpayPayment
	if err := fastpayResult(r, "1.1", "order_status", &p); err != nil {
		return nil, err
	}
	if !p.valid(true) || p.ProductType != product || p.OrgReqTime != req.OrgReqTime || !p.Matches(req.OrderNo, req.JpOrderNo, amount) || p.Status == "P1000" && p.BankCode == "" {
		return nil, ErrIdentity
	}
	return &p, nil
}

func netbankProduct(p string) bool { return p == NetbankB2B || p == NetbankB2C }

// VerifyNetbankPaymentNotify 只接受已签名的后台网银支付通知。
func (c *FastpayClient) VerifyNetbankPaymentNotify(ctx context.Context, raw []byte, product string) (*FastpayPayment, error) {
	if c == nil || c.signatureType() != "2" || !netbankProduct(product) {
		return nil, ErrInput
	}
	var p FastpayPayment
	if err := c.verifiedNotice(ctx, raw, "order_status", &p); err != nil {
		return nil, err
	}
	if !p.valid(false) || p.ProductType != product || p.TradeMerchant != "" || p.Status == "P1000" && p.BankCode == "" {
		return nil, ErrIdentity
	}
	return &p, nil
}

// NetbankRefundReq 网银退款与快捷退款的申请字段相同，网关方法不同。
type NetbankRefundReq = FastpayRefundReq

func (c *FastpayClient) SubmitNetbankRefund(ctx context.Context, req NetbankRefundReq, originalAmount string) (*FastpayRefund, error) {
	if c == nil || c.signatureType() != "2" {
		return nil, ErrInput
	}
	return c.submitRefund(ctx, MethodNetbankRefund, req, originalAmount)
}

// QueryNetbankRefundDetail 使用两个产品共用的 refund.query 1.0。
func (c *FastpayClient) QueryNetbankRefundDetail(ctx context.Context, refundNo, amount string) (*FastpayRefund, error) {
	if c == nil || c.signatureType() != "2" {
		return nil, ErrInput
	}
	return c.QueryFastpayRefundDetail(ctx, refundNo, amount)
}

// VerifyNetbankRefundNotify 网银退款通知表没有快捷退款的 refund_way 和收款账户字段。
func (c *FastpayClient) VerifyNetbankRefundNotify(ctx context.Context, raw []byte) (*FastpayRefund, error) {
	if c == nil || c.signatureType() != "2" {
		return nil, ErrInput
	}
	var r FastpayRefund
	if err := c.verifiedNotice(ctx, raw, "refund_status", &r); err != nil {
		return nil, err
	}
	if !r.valid(false) || len(r.RefundNo) > 30 || r.CompleteTime == "" || r.RefundWay != "" {
		return nil, ErrIdentity
	}
	return &r, nil
}
