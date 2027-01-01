package shouxinyi

import (
	"encoding/json"

	"github.com/go-pay/gopay/internal/paywire"
)

// CallbackEnvelope is the encrypted callback outer body.
type CallbackEnvelope struct {
	Data string `json:"data"`
}

// VerifyCallback decrypts and verifies a payment callback envelope, then binds
// the signed payload to this client merchant. encryptKey is the HTTP header
// value supplied by 首信易.
func (c *Client) VerifyCallback(body []byte, encryptKey string) (*CallbackData, error) {
	plain, err := c.decryptAndVerifyCallback(body, encryptKey, Pay)
	if err != nil {
		return nil, err
	}
	var callback CallbackData
	if json.Unmarshal(plain, &callback) != nil {
		return nil, paywire.ErrMessage
	}
	if callback.MerchantId != c.MerchantID || callback.PartnerId != "" && callback.PartnerId != c.PartnerID || !validRequestID(callback.RequestId) ||
		!validOrderResult(callback.Status, callback.OrderAmount, callback.OrderCurrency, callback.SerialNumber, callback.TotalRefundAmount, callback.TotalRefundCount, false) {
		return nil, ErrIdentity
	}
	return &callback, nil
}

// VerifyTransferCallback decrypts and verifies a single-transfer terminal
// callback. It keeps transfer notifications separate from payment callbacks.
func (c *Client) VerifyTransferCallback(body []byte, encryptKey string) (*TransferNotify, error) {
	plain, err := c.decryptAndVerifyCallback(body, encryptKey, TransferSingleOrder)
	if err != nil {
		return nil, err
	}
	var notify TransferNotify
	if json.Unmarshal(plain, &notify) != nil {
		return nil, paywire.ErrMessage
	}
	if notify.MerchantId != c.MerchantID || notify.PartnerId != "" && notify.PartnerId != c.PartnerID || !validRequestID(notify.RequestId) ||
		!validTransferResult(notify.Status, notify.Amount, notify.Currency, notify.SerialNumber, false) {
		return nil, ErrIdentity
	}
	return &notify, nil
}

func (c *Client) decryptAndVerifyCallback(body []byte, encryptKey, product string) ([]byte, error) {
	raw, fields, err := c.authenticatedPayload(body, encryptKey)
	if err != nil {
		return nil, err
	}
	// 代付退票也可能为 SUCCESS。不能把退票原因忽略后当作正常到账或原路退款。
	if fields["reason"] != nil || fields["withdrawAmount"] != nil || fields["withdrawStatus"] != nil ||
		fields["receivedAmount"] != nil || product != Refund && fields["orderId"] != nil ||
		(product == Pay && (fields["orderAmount"] == nil || fields["amount"] != nil || fields["currency"] != nil)) ||
		(product != Pay && (fields["amount"] == nil || fields["orderAmount"] != nil || fields["orderCurrency"] != nil)) {
		return nil, ErrIdentity
	}
	return raw, nil
}

func (c *Client) authenticatedPayload(body []byte, encryptKey string) ([]byte, map[string]json.RawMessage, error) {
	raw, err := c.openEnvelope(body, encryptKey)
	if err != nil {
		return nil, nil, err
	}
	fields, err := c.authenticatedFields(raw, false)
	if err != nil {
		return nil, nil, err
	}
	return raw, fields, nil
}
