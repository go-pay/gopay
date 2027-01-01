package shouxinyi

// RefundCollectDetail 退款归集明细，金额单位分。
type RefundCollectDetail struct {
	CollectAccType    string `json:"collectAccType"`
	CollectAmount     string `json:"collectAmount"`
	SubSplitRequestId string `json:"subSplitRequestId,omitempty"`
	Remark            string `json:"remark,omitempty"`
}

// RefundSubsidyDetail 需返还的原补贴方金额，单位分。
type RefundSubsidyDetail struct {
	SubsidyMerchantId   string `json:"subsidyMerchantId"`
	RefundSubsidyAmount string `json:"refundSubsidyAmount"`
}

// RefundData 包含退款交易流水、金额和币种。原支付流水通常不随退款结果返回。
type RefundData struct {
	MerchantId       string `json:"merchantId"`
	PartnerId        string `json:"partnerId"`
	RequestId        string `json:"requestId"`
	SerialNumber     string `json:"serialNumber"`
	OrderId          string `json:"orderId,omitempty"`
	Amount           string `json:"amount"`
	Currency         string `json:"currency"`
	CompleteDateTime string `json:"completeDateTime,omitempty"`
	ErrorMessage     string `json:"errorMessage,omitempty"`
}

// RefundResponse 为退款申请或查询的同步应答。
type RefundResponse struct {
	RefundData
	ResponseObject
}

// RefundNotify 表示已验签的退款终态通知。原退款请求号和金额可用 VerifyRefundCallback 核对。
type RefundNotify struct {
	RefundData
	Status string `json:"status"`
}
