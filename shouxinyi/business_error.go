package shouxinyi

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// BusinessError is a documented ERROR response, not a verified payment or refund terminal result.
// Error responses may omit hmac; successful responses still require a valid provider signature.
type BusinessError struct {
	Verified   bool   `json:"verified"`
	Code       string `json:"code"`
	Message    string `json:"message"`
	MerchantID string `json:"merchantId"`
	RequestID  string `json:"requestId,omitempty"`
}

func (e *BusinessError) Error() string {
	return fmt.Sprintf("首信易业务错误[%s]", e.Code)
}

func businessResponseError(data, merchantID, partnerID, requestID string) error {
	var response struct {
		ResponseObject
		MerchantID string `json:"merchantId"`
		PartnerID  string `json:"partnerId"`
		RequestID  string `json:"requestId"`
	}
	if err := json.Unmarshal([]byte(data), &response); err != nil {
		return fmt.Errorf("解析首信易异常响应失败: %w", err)
	}
	if strings.TrimSpace(response.Status) != TransferStatusError {
		return nil
	}
	if response.MerchantID != merchantID || (response.PartnerID != "" && response.PartnerID != partnerID) {
		return errors.New("首信易异常响应商户身份不一致")
	}
	if response.RequestID != "" && response.RequestID != requestID {
		return errors.New("首信易异常响应订单号不一致")
	}
	code := strings.TrimSpace(response.Code)
	if !errorCode.MatchString(code) || code != response.Code {
		return errors.New("首信易异常响应缺少错误码")
	}
	// Provider descriptions and causes may contain submitted personal or bank
	// fields. Keep only the documented code in the public error string.
	return &BusinessError{Verified: response.Hmac != "", Code: code, Message: "渠道返回业务异常", MerchantID: response.MerchantID, RequestID: response.RequestID}
}
