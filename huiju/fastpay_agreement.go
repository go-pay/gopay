package huiju

import "context"

// 汇聚快捷协议支付 API V1.6 §4，报文版本 1.0。
const (
	MethodAgreementSignSms = "fastPay.agreement.signSms" // 协议签约-签约短信(收卡)
	MethodAgreementSmsSign = "fastPay.agreement.smsSign" // 协议签约-短信确认(拿 sign_no)
	MethodAgreementGwSign  = "fastPay.agreement.gwSign"  // 网关签约(跳转银行绑卡,不收卡)
	MethodAgreementQrySign = "fastPay.agreement.qrySign" // 签约查询(查 sign_no/状态)
	MethodAgreementPay     = "fastPay.agreement.pay"     // 无短支付(已绑卡直接扣)
	MethodAgreementPaySms  = "fastPay.agreement.paySms"  // 有短支付-发短信
	MethodAgreementSmsPay  = "fastPay.agreement.smsPay"  // 有短支付-短信确认扣款
	MethodAgreementUnSign  = "fastPay.agreement.unSign"  // 解约
)

// AgreementSignSmsReq 协议签约-签约短信(App 内收卡,内部 AES 加密)。签约金额仅校验、不实际扣款。
type AgreementSignSmsReq struct {
	MchNoTrade string // 报备商户号(可空)
	OrderNo    string // mch_order_no
	Amount     string // order_amount 元(仅校验,最低 0.01)
	ReqTime    string // mch_req_time yyyy-MM-dd HH:mm:ss
	PayerName  string `json:"-"` // 持卡人姓名(明文)
	IDType     string // 证件类型
	IDNo       string `json:"-"` // 证件号(明文)
	BankCardNo string `json:"-"` // 卡号(明文)
	MobileNo   string `json:"-"` // 银行预留手机(明文)
	ExpireDate string `json:"-"` // 信用卡有效期 YY/MM(明文,信用卡必填)
	CVV        string `json:"-"` // 信用卡 CVV(明文,信用卡必填)
	SignWay    string // 签约方式:分期签约传 3,其余留空
	FaceTrxNo  string `json:"-"` // 服务端核实可用的本次签约核身流水。
}

// AgreementSignSms 协议签约-签约短信:上送卡信息,银行发短信。
func (c *FastpayClient) AgreementSignSms(req AgreementSignSmsReq) (*FastpayResp, error) {
	if err := ValidateAgreementSignSms(req); err != nil {
		return nil, err
	}
	biz := map[string]interface{}{
		"mch_order_no": req.OrderNo,
		"order_amount": req.Amount,
		"mch_req_time": req.ReqTime,
		"id_type":      req.IDType,
	}
	putIf(biz, "mch_no_trade", req.MchNoTrade)
	if req.Amount == "" {
		delete(biz, "order_amount")
	}
	putIf(biz, "sign_way", req.SignWay)
	putIf(biz, "face_trx_no", req.FaceTrxNo)
	return c.protected(c.context(), fastpayPathFastpay, MethodAgreementSignSms, "1.0", biz, map[string]string{"payer_name": req.PayerName, "id_no": req.IDNo, "bank_card_no": req.BankCardNo, "mobile_no": req.MobileNo, "expire_date": req.ExpireDate, "cvv": req.CVV})
}

// AgreementSmsSign 协议签约-短信确认:上送短信码完成绑卡,成功返回 sign_no(签约ID)。
func (c *FastpayClient) AgreementSmsSign(orderNo, smsCode string) (*FastpayResp, error) {
	return c.AgreementSmsSignFor(c.context(), orderNo, smsCode, "")
}

// AgreementSmsSignFor 绑定发起短信时的报备商户。确认报文仅上送原签约请求号和验证码。
func (c *FastpayClient) AgreementSmsSignFor(ctx context.Context, orderNo, smsCode, tradeMerchant string) (*FastpayResp, error) {
	if !validFastpayText(smsCode, 0, true) || !validFastpayText(tradeMerchant, 15, false) {
		return nil, ErrInput
	}
	data := map[string]any{"mch_order_no": orderNo, "sms_code": smsCode}
	expected := map[string]any{"mch_order_no": orderNo}
	putIf(expected, "mch_no_trade", tradeMerchant)
	return c.protectedFor(ctx, fastpayPathFastpay, MethodAgreementSmsSign, "1.0", data, nil, expected)
}

// AgreementGwSignReq 网关签约(不输卡号,跳转银行绑卡)。仅姓名/证件 AES 加密。
type AgreementGwSignReq struct {
	OrderNo      string // mch_order_no 商户端签约唯一标识
	PayerName    string `json:"-"` // 持卡人姓名(明文,≤20)
	IDType       string // 证件类型
	IDNo         string `json:"-"` // 证件号(明文,≤50)
	BankCardType string // 银行卡类型 1借记/2贷记
	BankCode     string // 银行简码(网关签约仅支持 GRCB/CMBC/PINGANBANK/CGB)
	CallbackURL  string // 签约结果异步通知(可空)
	ReturnURL    string // 签约结束跳转页面地址
	Model        string // REDIRECT(默认,返回 redirect_url) / POST(返回 post_params,推荐)
}

// AgreementGwSign 网关签约:返回 data.redirect_url 或 data.post_params 供前端跳转/表单提交到银行完成绑卡。
func (c *FastpayClient) AgreementGwSign(req AgreementGwSignReq) (*FastpayResp, error) {
	if err := ValidateAgreementGwSign(req); err != nil {
		return nil, err
	}
	biz := map[string]interface{}{
		"mch_order_no":   req.OrderNo,
		"id_type":        req.IDType,
		"bank_card_type": req.BankCardType,
		"bank_code":      req.BankCode,
		"return_url":     req.ReturnURL,
	}
	putIf(biz, "callback_url", req.CallbackURL)
	putIf(biz, "model", req.Model)
	return c.protected(c.context(), fastpayPathFastpay, MethodAgreementGwSign, "1.0", biz, map[string]string{"payer_name": req.PayerName, "id_no": req.IDNo})
}

// AgreementQuerySign 签约查询:按 mch_order_no 查 sign_no / op_type(01签约/02解约) / status(01已创建/02成功/03失败)。
func (c *FastpayClient) AgreementQuerySign(orderNo string) (*FastpayResp, error) {
	biz := map[string]interface{}{"mch_order_no": orderNo}
	return c.DoRequest(fastpayPathFastpay, MethodAgreementQrySign, "1.0", biz, "")
}

// AgreementPayReq 协议支付请求(无短 pay / 有短 paySms 共用)。SignNo 与 BankCardNo 二选一(不可同时提供),均 AES 加密。
type AgreementPayReq struct {
	MchNoTrade    string // 报备商户号(可空)
	OrderNo       string // mch_order_no
	Amount        string // order_amount 元
	ReqTime       string // mch_req_time yyyy-MM-dd HH:mm:ss
	OrderDesc     string // order_desc ≤60
	CallbackURL   string // callback_url 异步通知
	CallbackParam string // 透传(可空)
	SignNo        string `json:"-"` // 签约ID(明文,优先;内部 AES 加密)
	FaceTrxNo     string `json:"-"` // 支付短信应答要求核身后使用。
	BankCardNo    string `json:"-"` // 卡号(明文,与 SignNo 二选一;内部 AES 加密)
	IPNum         string // 分期数(可空)
	IPMode        string // 分期贴息(可空)
}

// Both agreement variants bind exactly one encrypted payment identifier.
func (c *FastpayClient) agreementPay(req AgreementPayReq, method string) (*FastpayResp, error) {
	if err := ValidateAgreementPay(req); err != nil {
		return nil, err
	}
	biz := map[string]interface{}{
		"mch_order_no": req.OrderNo,
		"order_amount": req.Amount,
		"mch_req_time": req.ReqTime,
		"order_desc":   req.OrderDesc,
		"callback_url": req.CallbackURL,
	}
	putIf(biz, "mch_no_trade", req.MchNoTrade)
	putIf(biz, "callback_param", req.CallbackParam)
	putIf(biz, "face_trx_no", req.FaceTrxNo)
	putIf(biz, "ip_num", req.IPNum)
	putIf(biz, "ip_mode", req.IPMode)
	return c.withAgreement(method, biz, req.SignNo, req.BankCardNo)
}

func (c *FastpayClient) withAgreement(method string, biz map[string]any, signNo, cardNo string) (*FastpayResp, error) {
	if (signNo == "") == (cardNo == "") {
		return nil, ErrInput
	}
	return c.protected(c.context(), fastpayPathFastpay, method, "1.0", biz, map[string]string{"sign_no": signNo, "bank_card_no": cardNo})
}

func (c *FastpayClient) AgreementPay(req AgreementPayReq) (*FastpayResp, error) {
	return c.agreementPay(req, MethodAgreementPay)
}
func (c *FastpayClient) AgreementPaySms(req AgreementPayReq) (*FastpayResp, error) {
	return c.agreementPay(req, MethodAgreementPaySms)
}

// AgreementSmsPay 有短支付-短信确认:上送短信码确认扣款(订单号/下单时间须与 paySms 一致)。
func (c *FastpayClient) AgreementSmsPay(mchNoTrade, orderNo, reqTime, smsCode string) (*FastpayResp, error) {
	if err := ValidateSmsPay(DirectSmsPayReq{OrderNo: orderNo, ReqTime: reqTime, SmsCode: smsCode, MchNoTrade: mchNoTrade}); err != nil {
		return nil, err
	}
	biz := map[string]interface{}{
		"mch_order_no": orderNo,
		"mch_req_time": reqTime,
		"sms_code":     smsCode,
	}
	putIf(biz, "mch_no_trade", mchNoTrade)
	return c.DoRequest(fastpayPathFastpay, MethodAgreementSmsPay, "1.0", biz, "")
}

// AgreementUnSignReq 解约请求。SignNo 与 BankCardNo 二选一(不可同时提供),AES 加密。
type AgreementUnSignReq struct {
	OrderNo    string // mch_order_no
	ReqTime    string // mch_req_time
	SignNo     string `json:"-"` // 签约ID(明文,优先)
	BankCardNo string `json:"-"` // 卡号(明文,与 SignNo 二选一)
}

// AgreementUnSign 解约:解除银行卡绑定,之后该 sign_no/卡号不能再发起协议支付扣款。
func (c *FastpayClient) AgreementUnSign(req AgreementUnSignReq) (*FastpayResp, error) {
	if err := ValidateAgreementUnSign(req); err != nil {
		return nil, err
	}
	biz := map[string]interface{}{
		"mch_order_no": req.OrderNo,
		"mch_req_time": req.ReqTime,
	}
	return c.withAgreement(MethodAgreementUnSign, biz, req.SignNo, req.BankCardNo)
}
