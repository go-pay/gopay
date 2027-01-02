package shouxinyi

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/go-pay/gopay"
	"github.com/go-pay/gopay/internal/paywire"
	"github.com/go-pay/gopay/shouxinyi/utils"
)

func (c *Client) signJSON(data []byte) (string, error) {
	source, err := utils.GetDelJson(string(data), "hmac")
	if err != nil {
		return "", err
	}
	return utils.Sign(utils.Sha1(source), c.privateKey)
}

// Go 的结构体解码还会接受大小写别名。验签和业务字段必须指向同一个键。
func validWireNames(fields map[string]json.RawMessage) bool {
	for key := range fields {
		for _, canonical := range []string{
			"reason", "withdrawAmount", "withdrawStatus", "receivedAmount", "deputeMark", "accountType", "completeDateTime", "errorMessage",
			"accountName", "bankCardNumberDec", "bankCode",
			"accountList", "balance", "transitFund", "availableBalance", "dateTime", "availableTransferBalance",
			"queryAccountType", "queryStatus", "snapshotBalance", "snapshotDate", "responseTime",
			"hmac", "merchantId", "partnerId", "requestId", "amount",
			"orderAmount", "orderCurrency", "currency", "serialNumber", "status",
			"code", "orderId", "totalRefundAmount", "totalRefundCount", "feeAmount",
			"orderSplitAmount", "canSplitAmount", "redirectUrl", "scanCode", "scanCodeUrl",
			"appParams", "jsString", "openLink", "paymentOrderId", "wechatId",
			"tradeNo", "token", "realBankRequestNumber", "realBankSerialNumber",
		} {
			if key != canonical && strings.EqualFold(key, canonical) {
				return false
			}
		}
	}
	return true
}

func decryptResponseData(data, key string) (string, error) {
	if len(key) != AesKeyLength || len(data) > maxResponseBody {
		return "", paywire.ErrMessage
	}
	return utils.AesECBDecrypt(data, key)
}

// openEnvelope 只负责解密。所有入口还需 authenticate，之后才能读取产品字段。
func (c *Client) openEnvelope(body []byte, encryptKey string) ([]byte, error) {
	if !c.configured() {
		return nil, ErrInput
	}
	if encryptKey == "" || len(encryptKey) > 4096 {
		return nil, errors.New("首信易响应缺少encryptKey或格式错误")
	}
	var wrapper struct {
		ResponseBack
		Error json.RawMessage `json:"error"`
		Code  string          `json:"code"`
	}
	if err := paywire.DecodeObject(body, maxResponseBody, &wrapper); err != nil {
		return nil, fmt.Errorf("解析首信易响应封装失败: %w", err)
	}
	if wrapper.Code != "" || (len(wrapper.Error) != 0 && string(wrapper.Error) != "null" && string(wrapper.Error) != `""`) {
		return nil, errors.New("首信易响应封装报告错误")
	}
	if wrapper.Data == "" {
		return nil, errors.New("首信易响应缺少data")
	}
	key, err := utils.PrivateDecrypt(encryptKey, c.privateKey)
	if err != nil {
		return nil, gopay.VerifySignatureErr
	}
	plain, err := decryptResponseData(wrapper.Data, key)
	if err != nil {
		return nil, gopay.VerifySignatureErr
	}
	return []byte(plain), nil
}

func (c *Client) authenticate(plain []byte, allowError bool) error {
	_, err := c.authenticatedFields(plain, allowError)
	return err
}

func (c *Client) authenticatedFields(plain []byte, allowError bool) (map[string]json.RawMessage, error) {
	var fields map[string]json.RawMessage
	if err := paywire.DecodeObject(plain, maxResponseBody, &fields); err != nil {
		return nil, fmt.Errorf("解析响应明文JSON失败: %w", err)
	}
	if !validWireNames(fields) {
		return nil, paywire.ErrMessage
	}
	var sig string
	if fields["hmac"] != nil && json.Unmarshal(fields["hmac"], &sig) != nil {
		return nil, paywire.ErrMessage
	}
	if sig == "" {
		if allowError && string(fields["status"]) == `"ERROR"` {
			return fields, nil
		}
		return nil, fmt.Errorf("首信易响应缺少签名: %w", gopay.VerifySignatureErr)
	}
	source, err := utils.GetDelJson(string(plain), "hmac")
	if err != nil || utils.VerifySign(utils.Sha1(source), c.publicKey, sig) != nil {
		return nil, fmt.Errorf("首信易响应签名验证失败: %w", gopay.VerifySignatureErr)
	}
	return fields, nil
}
