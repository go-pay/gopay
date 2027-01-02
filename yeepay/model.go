package yeepay

import "encoding/json"

// OrderQueryResponse 保存查单应答的已验签字段。订单、支付、实付和累计已退各有独立口径，单位为元。
type OrderQueryResponse struct {
	MerchantNo        string      `json:"merchantNo"`
	ParentMerchantNo  string      `json:"parentMerchantNo"`
	OrderID           string      `json:"orderId"`
	UniqueOrderNo     string      `json:"uniqueOrderNo"`
	Status            string      `json:"status"`
	OrderAmount       json.Number `json:"orderAmount"`
	PayAmount         json.Number `json:"payAmount"`
	RealPayAmount     json.Number `json:"realPayAmount"`
	TotalRefundAmount json.Number `json:"totalRefundAmount"`
	Currency          string      `json:"currency"`
	CurrencyCode      string      `json:"currencyCode"`
	Channel           string      `json:"channel"`
	PayWay            string      `json:"payWay"`
	ChannelOrderID    string      `json:"channelOrderId"`
	ChannelTrxID      string      `json:"channelTrxId"`
	BankOrderID       string      `json:"bankOrderId"`
	PaySuccessDate    string      `json:"paySuccessDate"`
	FailCode          string      `json:"failCode"`
}

// RefundQueryResponse 区分申请退款金额和实际退款金额。退费时二者可不同。
type RefundQueryResponse struct {
	MerchantNo        string      `json:"merchantNo"`
	ParentMerchantNo  string      `json:"parentMerchantNo"`
	OrderID           string      `json:"orderId"`
	UniqueOrderNo     string      `json:"uniqueOrderNo"`
	RefundRequestID   string      `json:"refundRequestId"`
	UniqueRefundNo    string      `json:"uniqueRefundNo"`
	Status            string      `json:"status"`
	RefundAmount      json.Number `json:"refundAmount"`
	RealRefundAmount  json.Number `json:"realRefundAmount"`
	RefundRequestDate string      `json:"refundRequestDate"`
	RefundSuccessDate string      `json:"refundSuccessDate"`
	BankRefundOrderNo string      `json:"bankRefundOrderNo"`
}
