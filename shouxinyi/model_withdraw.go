package shouxinyi

// WithdrawOrder 是商户提现到已绑定结算卡的请求。金额按人民币分填写。
type WithdrawOrder struct {
	MerchantId     string            `json:"merchantId"`
	RequestId      string            `json:"requestId"`
	PartnerId      string            `json:"partnerId,omitempty"`
	WithdrawAmount string            `json:"withdrawAmount"`
	NotifyUrl      string            `json:"notifyUrl"`
	Remark         string            `json:"remark,omitempty"`
	DeputeMark     string            `json:"deputeMark,omitempty"`
	ReceivedAmount string            `json:"receivedAmount,omitempty"`
	Location       *WithdrawLocation `json:"location,omitempty"`
	Hmac           string            `json:"hmac"`
}

func (r *WithdrawOrder) ReqID() string    { return r.RequestId }
func (r *WithdrawOrder) SetHmac(s string) { r.Hmac = s }

// WithdrawLocation 为近场支付场景的 WGS84 经纬度。
type WithdrawLocation struct {
	Lng string `json:"lng"`
	Lat string `json:"lat"`
}

// WithdrawResponse 只表示提现申请受理。后续以提现查询或独立终态通知为准。
type WithdrawResponse struct {
	MerchantId string `json:"merchantId"`
	PartnerId  string `json:"partnerId,omitempty"`
	RequestId  string `json:"requestId"`
	OrderId    string `json:"orderId"`
	ResponseObject
}

// WithdrawRecord 是接入方已保存的原提现信息。已知平台流水、到账金额或收款资料时一并核对。
// 这些数据仅用于本地匹配，不随查询请求上送。
type WithdrawRecord struct {
	RequestId         string
	OrderId           string
	WithdrawAmount    string
	ReceivedAmount    string
	DeputeMark        string
	AccountType       string
	BankCode          string
	AccountName       string `json:"-"`
	BankCardNumberDec string `json:"-"`
}

// WithdrawResult 是提现交易本身的结果。收款人姓名和卡号不在返回对象中。
type WithdrawResult struct {
	MerchantId     string `json:"merchantId"`
	PartnerId      string `json:"partnerId,omitempty"`
	RequestId      string `json:"requestId"`
	OrderId        string `json:"orderId"`
	WithdrawAmount string `json:"withdrawAmount"`
	WithdrawStatus string `json:"withdrawStatus"`
	ReceivedAmount string `json:"receivedAmount,omitempty"`
	DeputeMark     string `json:"deputeMark,omitempty"`
	AccountType    string `json:"accountType,omitempty"`
	BankCode       string `json:"bankCode,omitempty"`
}

type withdrawResponse struct {
	ResponseObject
	WithdrawResult
	AccountName       string `json:"accountName"`
	BankCardNumberDec string `json:"bankCardNumberDec"`
}
