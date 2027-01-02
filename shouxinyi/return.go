package shouxinyi

import (
	"encoding/json"
	"strings"

	"github.com/go-pay/gopay/internal/paywire"
)

// BankReturn 是银行退票通知。SUCCESS 表示退票成功。代付使用 SerialNumber，提现使用 OrderId。
type BankReturn struct {
	MerchantId   string `json:"merchantId"`
	PartnerId    string `json:"partnerId,omitempty"`
	RequestId    string `json:"requestId"`
	SerialNumber string `json:"serialNumber,omitempty"`
	OrderId      string `json:"orderId,omitempty"`
	Amount       string `json:"amount"`
	Currency     string `json:"currency"`
	Status       string `json:"status"`
	Reason       string `json:"reason"`
}

// VerifyTransferReturnCallback 只接收单独配置的代付退票通知，核对原代付流水与金额（分）。
func (c *Client) VerifyTransferReturnCallback(body []byte, encryptKey, requestID, serialNumber, amount string) (*BankReturn, error) {
	return c.verifyReturn(body, encryptKey, requestID, serialNumber, amount, "serialNumber")
}

// VerifyWithdrawReturnCallback 只接收单独配置的提现退票通知，核对原提现流水与金额（分）。
func (c *Client) VerifyWithdrawReturnCallback(body []byte, encryptKey, requestID, orderID, amount string) (*BankReturn, error) {
	return c.verifyReturn(body, encryptKey, requestID, orderID, amount, "orderId")
}

func (c *Client) verifyReturn(body []byte, encryptKey, requestID, transaction, amount, key string) (*BankReturn, error) {
	if !validRequestID(requestID) || !validHeaderIdentity(transaction, true) || !validFen(amount) {
		return nil, ErrInput
	}
	raw, fields, err := c.authenticatedPayload(body, encryptKey)
	if err != nil {
		return nil, err
	}
	// 以退票接口的独立字段表排除普通终态通知及混合流水。缺乏退票原因时转人工核实。
	for name := range fields {
		switch name {
		case "merchantId", "partnerId", "requestId", "amount", "currency", "status", "reason", "hmac", key:
		default:
			return nil, ErrIdentity
		}
	}
	var n BankReturn
	if json.Unmarshal(raw, &n) != nil {
		return nil, paywire.ErrMessage
	}
	if n.MerchantId != c.MerchantID || n.PartnerId != "" && n.PartnerId != c.PartnerID || n.RequestId != requestID ||
		n.Currency != "CNY" || n.Amount != amount || n.Status != "SUCCESS" || strings.TrimSpace(n.Reason) == "" ||
		key == "serialNumber" && n.SerialNumber != transaction || key == "orderId" && n.OrderId != transaction {
		return nil, ErrIdentity
	}
	return &n, nil
}
