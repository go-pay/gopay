package huiju

import "encoding/json"

// 汇聚快捷直接支付 API V1.2 §4，申请短信和支付确认使用 1.0。
const (
	fastpayPathFastpay = "/fastpay"
	fastpayPathQuery   = "/query"
	fastpayPathRefund  = "/refund"

	MethodDirectPaySms       = "fastPay.direct.paySms" // 快捷直接-短信接口
	MethodDirectSmsPay       = "fastPay.direct.smsPay" // 快捷直接-短信支付接口
	MethodFastpayQuery       = "fastPay.query"         // 快捷支付订单查询(直接/协议共用)
	MethodFastpayRefundQuery = "refund.query"
	MethodFastpayRefund      = "fastPay.refund" // 快捷支付退款(直接/协议共用)
)

// putIf 仅在 v 非空时写入 map(可选字段空值不参与请求/签名,对齐官方"空值不参与签名")。
func putIf(m map[string]interface{}, k, v string) {
	if v != "" {
		m[k] = v
	}
}

// DirectPaySmsReq 是直接支付短信申请。SDK 按协议构造加密报文，禁止记录含卡要素的原始对象。
type DirectPaySmsReq struct {
	MchNoTrade    string `json:"mchNoTrade"`    // 报备商户号(可空)
	OrderNo       string `json:"orderNo"`       // mch_order_no 商户订单号
	Amount        string `json:"amount"`        // order_amount 元,两位小数(如 0.10)
	ReqTime       string `json:"reqTime"`       // mch_req_time 下单时间 yyyy-MM-dd HH:mm:ss(须与短信支付一致)
	OrderDesc     string `json:"orderDesc"`     // order_desc 订单描述 ≤60
	CallbackURL   string `json:"-"`             // callback_url，留空使用客户端默认值
	CallbackParam string `json:"callbackParam"` // 透传(可空)
	FaceTrxNo     string `json:"-"`             // 服务端核实的本次交易核身流水。
	PayerName     string `json:"cardName"`      // 持卡人姓名(明文)
	IDType        string `json:"idType"`        // 证件类型(见附录,通常 1=身份证)
	IDNo          string `json:"certId"`        // 证件号(明文)
	BankCardNo    string `json:"cardNo"`        // 银行卡号(明文)
	MobileNo      string `json:"phone"`         // 银行预留手机号(明文)
	ExpireDate    string `json:"expireDate"`    // 信用卡有效期 YY/MM(明文,信用卡必填)
	CVV           string `json:"cvv"`           // 信用卡 CVV(明文,信用卡必填)
	IPNum         string `json:"ipNum"`         // 分期数(可空:3/6/9/12/18/24/36)
	IPMode        string `json:"ipMode"`        // 分期贴息 0/1/2(上送分期数时必传)
}

// MarshalJSON 使用公开字段白名单。原请求字段仍可按既有 JSON 名称反序列化。
func (r DirectPaySmsReq) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]string{"mchNoTrade": r.MchNoTrade, "orderNo": r.OrderNo, "amount": r.Amount, "reqTime": r.ReqTime})
}

// DirectPaySms 快捷直接-短信接口:上送卡信息,银行向预留手机号发短信验证码。
func (c *FastpayClient) DirectPaySms(req DirectPaySmsReq) (*FastpayResp, error) {
	if c == nil || c.signatureType() != "2" {
		return nil, ErrInput
	}
	if req.CallbackURL == "" {
		req.CallbackURL = c.NotifyURL
	}
	if err := ValidateDirectPaySms(req); err != nil {
		return nil, err
	}
	biz := map[string]interface{}{
		"mch_order_no": req.OrderNo,
		"order_amount": req.Amount,
		"mch_req_time": req.ReqTime,
		"order_desc":   req.OrderDesc,
		"callback_url": req.CallbackURL,
		"id_type":      req.IDType,
	}
	putIf(biz, "mch_no_trade", req.MchNoTrade)
	putIf(biz, "callback_param", req.CallbackParam)
	putIf(biz, "face_trx_no", req.FaceTrxNo)
	putIf(biz, "ip_num", req.IPNum)
	putIf(biz, "ip_mode", req.IPMode)
	return c.protected(c.context(), fastpayPathFastpay, MethodDirectPaySms, "1.0", biz, map[string]string{"payer_name": req.PayerName, "id_no": req.IDNo, "bank_card_no": req.BankCardNo, "mobile_no": req.MobileNo, "expire_date": req.ExpireDate, "cvv": req.CVV})
}

// DirectSmsPayReq 直接支付短信确认。验证码只用于本次确认，不能记入日志。
// 订单号/下单时间/报备商户号须与 DirectPaySms 完全一致。
type DirectSmsPayReq struct {
	MchNoTrade string `json:"mchNoTrade"` // 报备商户号(与短信接口一致,可空)
	OrderNo    string `json:"orderNo"`    // mch_order_no(与短信接口一致)
	ReqTime    string `json:"reqTime"`    // mch_req_time(与短信接口一致)
	SmsCode    string `json:"smsCode"`    // 短信验证码
}

// MarshalJSON 避免将一次性验证码带入序列化的对象。
func (r DirectSmsPayReq) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]string{"mchNoTrade": r.MchNoTrade, "orderNo": r.OrderNo, "reqTime": r.ReqTime})
}

// DirectSmsPay 快捷直接-短信支付:上送短信验证码确认扣款。
func (c *FastpayClient) DirectSmsPay(req DirectSmsPayReq) (*FastpayResp, error) {
	if c == nil || c.signatureType() != "2" {
		return nil, ErrInput
	}
	if err := ValidateSmsPay(req); err != nil {
		return nil, err
	}
	biz := map[string]interface{}{
		"mch_order_no": req.OrderNo,
		"mch_req_time": req.ReqTime,
		"sms_code":     req.SmsCode,
	}
	putIf(biz, "mch_no_trade", req.MchNoTrade)
	return c.DoRequest(fastpayPathFastpay, MethodDirectSmsPay, "1.0", biz, "")
}

// FastpayQueryReq 快捷支付订单查询(fastPay.query v1.1)。mch_order_no 与 jp_order_no 二选一(后者优先)。
type FastpayQueryReq struct {
	OrderNo    string // mch_order_no 商户原交易订单号
	OrgReqTime string // org_mch_req_time 原交易下单时间
	JpOrderNo  string // jp_order_no 汇聚平台流水号(可空)
}

// Query 按原下单时间查询，返回验签后的原始回执，不判定到账。
// 仅按商户订单号定位时保留平台回显的时间，由调用方核对金额和订单。
// 要求时间、金额及交易凭证同时匹配时使用 QueryFastpayDetail。
func (c *FastpayClient) Query(req FastpayQueryReq) (*FastpayResp, error) {
	if ValidateFastpayQuery(req) != nil {
		return nil, ErrInput
	}
	biz := map[string]interface{}{
		"org_mch_req_time": req.OrgReqTime,
	}
	putIf(biz, "mch_order_no", req.OrderNo)
	putIf(biz, "jp_order_no", req.JpOrderNo)
	if req.OrderNo == "" || req.JpOrderNo != "" {
		return c.DoRequest(fastpayPathQuery, MethodFastpayQuery, "1.1", biz, "")
	}
	// 发送的时间始终来自原单。低层查询不把回显时间替换成请求值。
	r, err := c.protectedFor(c.context(), fastpayPathQuery, MethodFastpayQuery, "1.1", biz, nil, map[string]any{"mch_order_no": req.OrderNo})
	if err != nil {
		return nil, err
	}
	if v, ok := r.Data["org_mch_req_time"]; ok {
		stamp, ok := v.(string)
		if !ok || !fastpayTime(stamp) || r.Data["mch_order_no"] != req.OrderNo {
			return nil, ErrIdentity
		}
	}
	return r, nil
}

// FastpayRefundReq 快捷支付退款(fastPay.refund)。
type FastpayRefundReq struct {
	RefundOrderNo string // refund_order_no 商户退款订单号(全平台唯一,≤30)
	RefundAmount  string // refund_amount 元,两位小数,≤原订单金额
	RefundReason  string // refund_reason(可空 ≤60)
	OrgOrderNo    string // org_mch_order_no 原支付订单号
	OrgReqTime    string // org_mch_req_time 原支付下单时间
	CallbackURL   string // callback_url 退款异步通知
	FundsAccount  string // funds_account 退款资金账户 SETTLED/ADVANCE(可空)
}

// Refund 快捷支付退款(直接/协议共用)。
func (c *FastpayClient) Refund(req FastpayRefundReq) (*FastpayResp, error) {
	return c.refund(MethodFastpayRefund, req)
}

func (c *FastpayClient) refund(method string, req FastpayRefundReq) (*FastpayResp, error) {
	biz := map[string]interface{}{
		"refund_order_no":  req.RefundOrderNo,
		"refund_amount":    req.RefundAmount,
		"org_mch_order_no": req.OrgOrderNo,
		"org_mch_req_time": req.OrgReqTime,
		"callback_url":     req.CallbackURL,
	}
	putIf(biz, "refund_reason", req.RefundReason)
	putIf(biz, "funds_account", req.FundsAccount)
	return c.DoRequest(fastpayPathRefund, method, "1.0", biz, "")
}

// QueryFastpayRefund queries the original merchant refund request (§4.12, V1.6).
func (c *FastpayClient) QueryFastpayRefund(refundOrderNo string) (*FastpayResp, error) {
	return c.DoRequest(fastpayPathRefund, MethodFastpayRefundQuery, "1.0", map[string]any{"refund_order_no": refundOrderNo}, "")
}
