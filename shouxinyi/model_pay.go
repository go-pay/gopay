package shouxinyi

// WeboxParams 微包支付附加参数。
type WeboxParams struct {
	PayAuthType string `json:"payAuthType,omitempty"`
}

// InstalmentParams 分期支付参数。
type InstalmentParams struct {
	InterestType  string `json:"interestType,omitempty"`
	SuppBankCodes string `json:"suppBankCodes,omitempty"`
	LimitNum      string `json:"limitNum,omitempty"`
	StoreNo       string `json:"storeNo,omitempty"`
	StoreName     string `json:"storeName,omitempty"`
}

// SubsidyDetail 补贴方和补贴金额，单位分。
type SubsidyDetail struct {
	SubsidyMerchantId   string `json:"subsidyMerchantId"`
	SubsidyDetailAmount string `json:"subsidyDetailAmount"`
}

// PayeeInfo 是线下汇款的收款信息，不能写入公共日志。
type PayeeInfo struct {
	AccountNumber      string `json:"accountNumber"`
	BankUnionNumber    string `json:"bankUnionNumber"`
	BranchBank         string `json:"branchBank"`
	Payee              string `json:"payee"`
	PostscriptNumber   string `json:"postscriptNumber"`
	RemittancesAddress string `json:"remittancesAddress"`
}

// PayOrderResponse 是统一收单同步响应，保留原 PayOrderBacks 类型。
type PayOrderResponse = PayOrderBacks

// CancelOrderResponse 表示取消接口的调用结果，原订单终态仍应通过查单确认。
type CancelOrderResponse struct {
	MerchantId   string `json:"merchantId"`
	PartnerId    string `json:"partnerId"`
	RequestId    string `json:"requestId"`
	ErrorMessage string `json:"errorMessage"`
	ResponseObject
}
