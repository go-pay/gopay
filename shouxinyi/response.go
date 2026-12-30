package shouxinyi

import "strings"

type ResponseObject struct {
	Hmac     string `json:"hmac"`     //参数签名
	Status   string `json:"status"`   //请求状态
	Code     string `json:"code"`     //错误编码
	Cause    string `json:"cause"`    //错误内容
	Error    string `json:"error"`    //异常信息
	ErrorMsg string `json:"errorMsg"` //错误信息
}

func (p *ResponseObject) GetHmac() string {
	return p.Hmac
}

// 支付订单响应
type PayOrderBacks struct {
	MerchantId            string     `json:"merchantId"`
	RequestId             string     `json:"requestId"`
	PartnerId             string     `json:"partnerId"`
	OrderAmount           string     `json:"orderAmount,omitempty"`
	OrderCurrency         string     `json:"orderCurrency,omitempty"`
	PayeeInfo             *PayeeInfo `json:"payeeInfo,omitempty"`
	WalletId              string     `json:"walletId,omitempty"`
	WechatId              string     `json:"wechatId,omitempty"`
	TradeNo               string     `json:"tradeNo,omitempty"`
	Token                 string     `json:"token,omitempty"`
	OpenLink              string     `json:"openLink,omitempty"`
	PayMerchantId         string     `json:"payMerchantId,omitempty"`
	NeedKaptcha           *bool      `json:"needKaptcha,omitempty"`
	ErrorMessage          string     `json:"errorMessage,omitempty"`
	RedirectUrl           string     `json:"redirectUrl"`
	ScanCode              string     `json:"scanCode"`
	ScanCodeURL           string     `json:"scanCodeUrl"`
	AppParams             string     `json:"appParams"`
	JsString              string     `json:"jsString"`
	PaymentOrderId        string     `json:"paymentOrderId"`
	RealBankRequestNumber string     `json:"realBankRequestNumber"` // 上游银行订单号
	RealBankSerialNumber  string     `json:"realBankSerialNumber"`  // 银行流水号
	ResponseObject
}

// 订单响应内容
type OrderResponse struct {
	MerchantId            string `json:"merchantId"`
	RequestId             string `json:"requestId"`
	PartnerId             string `json:"partnerId"`
	OrderAmount           string `json:"orderAmount,omitempty"`
	OrderCurrency         string `json:"orderCurrency,omitempty"`
	TotalRefundAmount     string `json:"totalRefundAmount,omitempty"`
	TotalRefundCount      string `json:"totalRefundCount,omitempty"`
	CompleteDateTime      string `json:"completeDateTime,omitempty"`
	ClearingOrg           string `json:"clearingOrg,omitempty"`
	PaymentModeAlias      string `json:"paymentModeAlias,omitempty"`
	ProjectId             string `json:"projectId,omitempty"`
	BindCardId            string `json:"bindCardId,omitempty"`
	SplitMark             string `json:"splitMark,omitempty"`
	CanSplitAmount        string `json:"canSplitAmount,omitempty"`
	OrderSplitAmount      string `json:"orderSplitAmount,omitempty"`
	PayMerchantId         string `json:"payMerchantId,omitempty"`
	Remark                string `json:"remark,omitempty"`
	ErrorMessage          string `json:"errorMessage,omitempty"`
	CardType              string `json:"cardType,omitempty"`
	UsersSign             string `json:"usersSign,omitempty"`
	FinalPaymentType      string `json:"finalPaymentType,omitempty"`
	BankCode              string `json:"bankCode,omitempty"`
	FeeAmount             string `json:"feeAmount,omitempty"`
	FeeBear               string `json:"feeBear,omitempty"`
	DeliveryStatus        string `json:"deliveryStatus,omitempty"`
	DeliveryDateTime      string `json:"deliveryDateTime,omitempty"`
	SerialNumber          string `json:"serialNumber"`          // 首信易支付流水号
	RealBankRequestNumber string `json:"realBankRequestNumber"` // 上游银行订单号
	RealBankSerialNumber  string `json:"realBankSerialNumber"`  // 银行流水号
	ResponseObject
}

// CallbackData 为支付终态通知，OrderAmount 和 TotalRefundAmount 的单位为分。
type CallbackData struct {
	FeeAmount             string `json:"feeAmount,omitempty"`
	OrderSplitAmount      string `json:"orderSplitAmount,omitempty"`
	CanSplitAmount        string `json:"canSplitAmount,omitempty"`
	BindCardId            string `json:"bindCardId,omitempty"`
	PayMerchantId         string `json:"payMerchantId,omitempty"`
	ErrorMessage          string `json:"errorMessage,omitempty"`
	CardType              string `json:"cardType,omitempty"`
	FinalPaymentType      string `json:"finalPaymentType,omitempty"`
	BankCode              string `json:"bankCode,omitempty"`
	UsersSign             string `json:"usersSign,omitempty"`
	DeliveryDateTime      string `json:"deliveryDateTime,omitempty"`
	PartnerId             string `json:"partnerId"`
	ClearingOrg           string `json:"clearingOrg"`           // 清算机构
	CompleteDateTime      string `json:"completeDateTime"`      // 完成时间
	DeliveryStatus        string `json:"deliveryStatus"`        // 交付状态
	FeeBear               string `json:"feeBear"`               // 费用承担方
	MerchantId            string `json:"merchantId"`            // 商户ID
	OrderAmount           string `json:"orderAmount"`           // 订单金额
	OrderCurrency         string `json:"orderCurrency"`         // 订单币种
	PaymentModeAlias      string `json:"paymentModeAlias"`      // 支付方式别名
	RealBankRequestNumber string `json:"realBankRequestNumber"` // 银行请求号
	RealBankSerialNumber  string `json:"realBankSerialNumber"`  // 银行流水号
	Remark                string `json:"remark"`                // 备注
	RequestId             string `json:"requestId"`             // 请求ID
	SerialNumber          string `json:"serialNumber"`          // 流水号
	Status                string `json:"status"`                // 状态
	TotalRefundAmount     string `json:"totalRefundAmount"`     // 总退款金额
	TotalRefundCount      string `json:"totalRefundCount"`      // 总退款次数
}

// UpstreamTradeNo 返回首信易回传的上游订单号；realBankSerialNumber 单独保留。
func (c *CallbackData) UpstreamTradeNo() string {
	if c == nil {
		return ""
	}
	return strings.TrimSpace(c.RealBankRequestNumber)
}
