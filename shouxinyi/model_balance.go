package shouxinyi

import "encoding/json"

// BalanceRequest 实时商户账户余额查询。DateTime 使用 yyyy-MM-dd HH:mm:ss。
type BalanceRequest struct {
	RequestId   string `json:"requestId,omitempty"`
	Currency    string `json:"currency"`
	AccountType string `json:"accountType,omitempty"`
	DateTime    string `json:"dateTime"`
}

// BalanceResult 只保留实际回显的请求号和账户类型。平台允许二者缺失。
type BalanceResult struct {
	MerchantId  string           `json:"merchantId"`
	PartnerId   string           `json:"partnerId,omitempty"`
	RequestId   string           `json:"requestId,omitempty"`
	AccountType string           `json:"accountType,omitempty"`
	DateTime    string           `json:"dateTime"`
	Status      string           `json:"status"`
	AccountList []BalanceAccount `json:"accountList"`
}

// BalanceAccount 的金额为币种最小单位整数，日元按元，其他币种按本产品字段表。
type BalanceAccount struct {
	Currency         string      `json:"currency"`
	Balance          json.Number `json:"balance"`
	AvailableBalance json.Number `json:"availableBalance"`
	TransitFund      json.Number `json:"transitFund"`
}

// AccountSnapshotRequest 按指定日期和账户类型查询日终余额。该协议没有 requestId。
type AccountSnapshotRequest struct {
	SnapshotDate     string `json:"snapshotDate"`
	Currency         string `json:"currency"`
	QueryAccountType string `json:"queryAccountType,omitempty"`
	RequestTime      string `json:"requestTime"`
}

// AccountSnapshot 为指定日期的日终余额，状态取 queryStatus。
type AccountSnapshot struct {
	MerchantId       string      `json:"merchantId"`
	PartnerId        string      `json:"partnerId,omitempty"`
	SnapshotDate     string      `json:"snapshotDate"`
	Currency         string      `json:"currency"`
	QueryAccountType string      `json:"queryAccountType"`
	SnapshotBalance  json.Number `json:"snapshotBalance"`
	ResponseTime     string      `json:"responseTime"`
	QueryStatus      string      `json:"queryStatus"`
}

// TransferBalance 仅表示会员可代付余额，金额为人民币分。
type TransferBalance struct {
	MerchantId               string      `json:"merchantId"`
	PartnerId                string      `json:"partnerId,omitempty"`
	RequestId                string      `json:"requestId"`
	AvailableTransferBalance json.Number `json:"availableTransferBalance"`
	DateTime                 string      `json:"dateTime"`
	ResponseObject
}
