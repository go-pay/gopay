package shouxinyi

// 统一收单
type PayOrder struct {
	MerchantId       string            `json:"merchantId"`
	OrderAmount      string            `json:"orderAmount"`
	OrderCurrency    string            `json:"orderCurrency"`
	RequestId        string            `json:"requestId"`
	PartnerId        string            `json:"partnerId"`
	NotifyUrl        string            `json:"notifyUrl"`
	CallbackUrl      string            `json:"callbackUrl"`
	Remark           string            `json:"remark"`
	PaymentModeCode  string            `json:"paymentModeCode,omitempty"`
	AuthCode         string            `json:"authCode"`
	OpenId           string            `json:"openId"`
	AppId            string            `json:"appId"`
	ProductDetails   []ProductDetail   `json:"productDetails"`
	SplitMark        string            `json:"splitMark"`
	Payer            Payer             `json:"payer"`
	ClientIp         string            `json:"clientIp"`
	Timeout          string            `json:"timeout"`
	MerchantUserId   string            `json:"merchantUserId"`
	BindCardId       string            `json:"bindCardId"`
	ReportSerialNo   string            `json:"reportSerialNo"`
	ReportTerminalNo string            `json:"reportTerminalNo,omitempty"`
	LimitAccType     string            `json:"limitAccType"`
	SubsidyMark      string            `json:"subsidyMark"`
	SubsidyAmount    string            `json:"subsidyAmount"`
	NeedOpenLink     string            `json:"needOpenLink"`
	PayMerchantId    string            `json:"payMerchantId,omitempty"`
	IsBackUsersSign  string            `json:"isBackUsersSign,omitempty"`
	LanguageType     string            `json:"languageType,omitempty"`
	WeboxParams      *WeboxParams      `json:"weboxParams,omitempty"`
	InstalmentParams *InstalmentParams `json:"instalmentParams,omitempty"`
	ProjectId        string            `json:"projectId,omitempty"`
	SubsidyDetail    []SubsidyDetail   `json:"subsidyDetail,omitempty"`
	SerialNumber     string            `json:"serialNumber,omitempty"`
	Hmac             string            `json:"hmac"`
}

func (p *PayOrder) ReqID() string {
	return p.RequestId
}

func (p *PayOrder) SetHmac(hmac string) {
	p.Hmac = hmac
	return
}

// 身份信息
type Payer struct {
	Name        string `json:"name"`
	PhoneNum    string `json:"phoneNum"`
	IdType      string `json:"idType"`
	IdNum       string `json:"idNum"`
	BankCardNum string `json:"bankCardNum"`
	Email       string `json:"email"`
}

// 商品信息
type ProductDetail struct {
	Name        string `json:"name"`
	Quantity    uint   `json:"quantity"`
	Amount      string `json:"amount"`
	Receiver    string `json:"receiver"`
	Description string `json:"description"`
}

// 提交查询订单信息
type QueryOrder struct {
	MerchantId string `json:"merchantId"`
	RequestId  string `json:"requestId"`
	PartnerId  string `json:"partnerId"`
	Hmac       string `json:"hmac"`
}

func (s *QueryOrder) ReqID() string {
	return s.RequestId
}

func (s *QueryOrder) SetHmac(hmac string) {
	s.Hmac = hmac
}

// 提交退款订单信息
type RefundOrder struct {
	MerchantId          string                `json:"merchantId"`
	RequestId           string                `json:"requestId"`
	PartnerId           string                `json:"partnerId"`
	Amount              string                `json:"amount"`
	OrderId             string                `json:"orderId"`
	NotifyUrl           string                `json:"notifyUrl"`
	Remark              string                `json:"remark"`
	IsCollect           string                `json:"isCollect,omitempty"`
	RefundCollectDetail []RefundCollectDetail `json:"refundCollectDetail,omitempty"`
	RefundSubsidy       string                `json:"refundSubsidy,omitempty"`
	SubsidyMoney        string                `json:"subsidyMoney,omitempty"`
	RefundSubsidyDetail []RefundSubsidyDetail `json:"refundSubsidyDetail,omitempty"`
	Hmac                string                `json:"hmac"`
}

func (s *RefundOrder) ReqID() string {
	return s.RequestId
}

func (s *RefundOrder) SetHmac(hmac string) {
	s.Hmac = hmac
}

// 分账
type SplitOrder struct {
	MerchantId       string        `json:"merchantId"`
	RequestId        string        `json:"requestId"`
	PartnerId        string        `json:"partnerId"`
	OrderId          string        `json:"orderId"`
	TotalSplitAmount string        `json:"totalSplitAmount"`
	SplitDetails     []SplitDetail `json:"splitDetails"`
	NotifyUrl        string        `json:"notifyUrl"`
	Hmac             string        `json:"hmac"`
}

// 分账信息
type SplitDetail struct {
	SubSplitRequestId string `json:"subSplitRequestId"`
	SplitAccType      string `json:"splitAccType"`
	SplitAccId        string `json:"splitAccId"`
	SplitAmount       string `json:"splitAmount"`
	Remark            string `json:"remark"`
}

// 分账查询啊
type SplitQuery struct {
	MerchantId        string `json:"merchantId"`
	RequestId         string `json:"requestId"`
	PartnerId         string `json:"partnerId"`
	SubSplitRequestId string `json:"subSplitRequestId"`
	Hmac              string `json:"hmac"`
}
