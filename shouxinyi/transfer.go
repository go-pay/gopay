package shouxinyi

import (
	"context"
	"errors"
)

// 单笔代付使用首信易原生分金额。
const (
	TransferSingleOrder = "/transferDomestic/single/order" // 单笔代付提交
	TransferSingleQuery = "/transferDomestic/single/query" // 单笔代付查询
)

// 代付状态(三方协议字符串,同步/异步/查询共用同一状态字面量)
const (
	TransferStatusSuccess  = "SUCCESS"  // 打款到账成功(下单同步应答里=请求受理成功,是否到账以异步/查询为准)
	TransferStatusFailed   = "FAILED"   // 打款失败
	TransferStatusCancel   = "CANCEL"   // 打款取消
	TransferStatusInit     = "INIT"     // 待处理(仅查询)
	TransferStatusRemiting = "REMITING" // 代付中(仅查询)
	TransferStatusError    = "ERROR"    // 异常
)

// TransferPayee 收款人信息
type TransferPayee struct {
	Name           string `json:"name"`           // 收款人姓名
	BankCardNum    string `json:"bankCardNum"`    // 银行卡号
	BankName       string `json:"bankName"`       // 银行名称(对公必填,对私可空)
	BranchBankName string `json:"branchBankName"` // 支行名称(可空)
}

// TransferOrder 单笔代付提交请求
type TransferOrder struct {
	MerchantId string        `json:"merchantId"` // 商户编号
	RequestId  string        `json:"requestId"`  // 商户侧唯一订单号
	PartnerId  string        `json:"partnerId"`  // 服务商编号(可空)
	Amount     string        `json:"amount"`     // 代付金额(分,1元=100)
	Currency   string        `json:"currency"`   // CNY
	NotifyUrl  string        `json:"notifyUrl"`  // 终态异步通知地址
	Remark     string        `json:"remark"`     // 备注
	Payee      TransferPayee `json:"payee"`      // 收款人信息
	Hmac       string        `json:"hmac"`
}

func (t *TransferOrder) ReqID() string       { return t.RequestId }
func (t *TransferOrder) SetHmac(hmac string) { t.Hmac = hmac }

// TransferOrderResponse 单笔代付提交同步应答(status=SUCCESS 仅表示受理成功,不代表打款到账)
type TransferOrderResponse struct {
	MerchantId string `json:"merchantId"`
	RequestId  string `json:"requestId"`
	PartnerId  string `json:"partnerId"`
	ResponseObject
}

// TransferQuery 单笔代付查询请求
type TransferQuery struct {
	MerchantId string `json:"merchantId"`
	RequestId  string `json:"requestId"` // 代付提交时的 requestId
	PartnerId  string `json:"partnerId"`
	Hmac       string `json:"hmac"`
}

func (t *TransferQuery) ReqID() string       { return t.RequestId }
func (t *TransferQuery) SetHmac(hmac string) { t.Hmac = hmac }

// TransferQueryResponse 单笔代付查询应答
type TransferQueryResponse struct {
	MerchantId       string `json:"merchantId"`
	RequestId        string `json:"requestId"`
	PartnerId        string `json:"partnerId"`
	SerialNumber     string `json:"serialNumber"`     // 首信易系统交易流水号
	Amount           string `json:"amount"`           // 代付金额(分)
	Currency         string `json:"currency"`         // CNY
	CompleteDateTime string `json:"completeDateTime"` // 代付完成时间
	Remark           string `json:"remark"`
	ErrorMessage     string `json:"errorMessage"` // 失败原因
	ResponseObject          // Status: SUCCESS/FAILED/CANCEL/INIT/REMITING/ERROR
}

// TransferNotify 单笔代付终态异步通知。金额单位为分。
type TransferNotify struct {
	MerchantId       string `json:"merchantId"`
	RequestId        string `json:"requestId"` // 商户原请求号
	PartnerId        string `json:"partnerId"`
	SerialNumber     string `json:"serialNumber"`
	Amount           string `json:"amount"` // 分
	Currency         string `json:"currency"`
	Status           string `json:"status"` // SUCCESS 打款到账成功 / FAILED 打款失败 / CANCEL 打款取消
	CompleteDateTime string `json:"completeDateTime"`
	Remark           string `json:"remark"`
	ErrorMessage     string `json:"errorMessage"`
}

// SingleTransfer 单笔代付提交(签名/AES 加密/发送/解密/验签由 ExecuteRequest 收口)。
func (c *Client) SingleTransfer(req *TransferOrder) (*TransferOrderResponse, error) {
	return c.SingleTransferContext(context.Background(), req)
}

// SingleTransferContext submits one transfer with the caller's deadline and cancellation.
func (c *Client) SingleTransferContext(ctx context.Context, req *TransferOrder) (*TransferOrderResponse, error) {
	if c == nil {
		return nil, errors.New("首信易客户端未初始化")
	}
	if req == nil {
		return nil, errors.New("首信易代付请求为空")
	}
	if ctx == nil {
		return nil, ErrInput
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := ValidateTransfer(*req); err != nil {
		return nil, err
	}
	if req.MerchantId != "" && req.MerchantId != c.MerchantID || req.PartnerId != "" && req.PartnerId != c.PartnerID {
		return nil, ErrIdentity
	}
	copyReq := *req
	copyReq.MerchantId = c.MerchantID
	copyReq.PartnerId = c.PartnerID
	var resp TransferOrderResponse
	if err := c.ExecuteRequestContext(ctx, TransferSingleOrder, &copyReq, &resp); err != nil {
		return nil, err
	}
	if resp.Status != TransferStatusSuccess && resp.Status != TransferStatusFailed {
		return nil, ErrIdentity
	}
	return &resp, nil
}

// SingleTransferQuery 单笔代付查询。
func (c *Client) SingleTransferQuery(requestId string) (*TransferQueryResponse, error) {
	return c.SingleTransferQueryContext(context.Background(), requestId)
}

// SingleTransferQueryContext queries one transfer with the caller's deadline and cancellation.
func (c *Client) SingleTransferQueryContext(ctx context.Context, requestId string) (*TransferQueryResponse, error) {
	if c == nil {
		return nil, errors.New("首信易客户端未初始化")
	}
	if !validRequestID(requestId) {
		return nil, ErrInput
	}
	req := &TransferQuery{MerchantId: c.MerchantID, PartnerId: c.PartnerID, RequestId: requestId}
	var resp TransferQueryResponse
	if err := c.ExecuteRequestContext(ctx, TransferSingleQuery, req, &resp); err != nil {
		return nil, err
	}
	if !validTransferResult(resp.Status, resp.Amount, resp.Currency, resp.SerialNumber, true) {
		return nil, ErrIdentity
	}
	return &resp, nil
}

// ValidateTransfer 根据单笔代付请求表校验收款资料，金额为正整数分。
func ValidateTransfer(req TransferOrder) error {
	if !validRequestID(req.RequestId) || !validFen(req.Amount) || req.Currency != "CNY" || !validURL(req.NotifyUrl) || !validText(req.Remark, 64, false) {
		return ErrInput
	}
	p := req.Payee
	if !validText(p.Name, 100, true) || !validText(p.BankCardNum, 100, true) || !validText(p.BankName, 100, false) || !validText(p.BranchBankName, 100, false) {
		return ErrInput
	}
	return nil
}

func validTransferResult(status, amount, currency, serial string, query bool) bool {
	if !validFen(amount) || currency != "CNY" {
		return false
	}
	switch status {
	case TransferStatusSuccess:
		return validText(serial, 128, true)
	case TransferStatusFailed, TransferStatusCancel:
		return true
	case TransferStatusInit, TransferStatusRemiting:
		return query
	default:
		return false
	}
}

// QueryTransferDetail 将查单结果与原代付金额核对，网络请求不携带收款资料。
func (c *Client) QueryTransferDetail(ctx context.Context, requestID, amount string) (*TransferQueryResponse, error) {
	if !validFen(amount) {
		return nil, ErrInput
	}
	r, err := c.SingleTransferQueryContext(ctx, requestID)
	if err != nil {
		return nil, err
	}
	if r.Amount != amount {
		return nil, ErrIdentity
	}
	return r, nil
}
