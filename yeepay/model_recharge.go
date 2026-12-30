package yeepay

import "encoding/json"

// RechargeRequest 为商户账户充值。Amount 是正数元字符串，Extra 只包含当前支付方式的扩展字段。
// Extra 中可能有银行账户和交易凭证，禁止输出请求或将它们放入公共日志。
type RechargeRequest struct {
	RequestNo   string
	Amount      string
	PayType     string
	AccountType string
	FeeType     string
	NotifyURL   string
	Remark      string
	MacAddress  string
	Extra       map[string]string `json:"-"`
}

// RechargeOrder 从已保存的充值记录取得。RequestNo 和 OrderNo 至少提供一个。
// 查单不发送原金额、银行凭证和付款人资料。
type RechargeOrder struct {
	RequestNo   string
	OrderNo     string
	Amount      string
	PayType     string
	AccountType string
}

// RechargeResult 保留同步应答或查询结果。OrderAmount 是订单金额，CreditAmount 是入账金额。
// PayURL 和 RemitComment 只交给有权限的操作人使用。
type RechargeResult struct {
	ReturnCode   string      `json:"returnCode"`
	ReturnMsg    string      `json:"returnMsg"`
	RequestNo    string      `json:"requestNo"`
	OrderNo      string      `json:"orderNo"`
	MerchantNo   string      `json:"merchantNo"`
	PayType      string      `json:"payType"`
	AccountType  string      `json:"accountType"`
	Status       string      `json:"status"`
	OrderAmount  json.Number `json:"orderAmount"`
	CreditAmount json.Number `json:"creditAmount"`
	Fee          json.Number `json:"fee"`
	RemitComment string      `json:"remitComment"`
	PayURL       string      `json:"payUrl"`
	BankCode     string      `json:"bankCode"`
	BankName     string      `json:"bankName"`
	BankOrderNo  string      `json:"bankOrderNo"`
	CreateTime   string      `json:"createTime"`
	FinishTime   string      `json:"finishTime"`
	FailReason   string      `json:"failReason"`
	Remark       string      `json:"remark"`
}

// RechargeNotification 为验签后的充值结果通知。通知用 amount，不以查单的 orderAmount 代替。
type RechargeNotification struct {
	MerchantNo  string      `json:"merchantNo"`
	RequestNo   string      `json:"requestNo"`
	OrderNo     string      `json:"orderNo"`
	PayType     string      `json:"payType"`
	AccountType string      `json:"accountType"`
	Amount      json.Number `json:"amount"`
	Fee         json.Number `json:"fee"`
	Status      string      `json:"status"`
	CreateTime  string      `json:"createTime"`
	FinishTime  string      `json:"finishTime"`
	BankCode    string      `json:"bankCode"`
	BankOrderNo string      `json:"bankOrderNo"`
	Reason      string      `json:"reason"`
}
