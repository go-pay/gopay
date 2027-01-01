package huiju

import (
	"crypto/hmac"
	"encoding/json"
	"reflect"
	"strings"

	"github.com/go-pay/gopay/internal/paywire"
)

// Signature positions from JoinPay payment APIs 104–108. The batch detail
// order is part of the signature. Never convert BigDecimal through float64.
var paymentFields = map[string]string{
	"single":       "errorCode errorDesc userNo merchantOrderNo",
	"single_query": "status errorCode errorDesc userNo tradeMerchantNo merchantOrderNo platformSerialNo receiverAccountNoEnc receiverNameEnc paidAmount fee",
	"batch":        "errorCode errorDesc userNo merchantBatchNo acceptSuccessCount acceptFailCount requestCount requestAmount",
	"batch_query":  "status errorCode errorDesc userNo merchantBatchNo platformBatchNo successCount successAmount failCount failAmount processCount processAmount requestCount requestAmount acceptCount acceptAmount feeSum",
	"account":      "userNo userName currency useAbleSettAmount availableSettAmountFrozen errorCode errorDesc",
	"advance":      "userNo userName currency useAbleAdvanceAmount currentAdvanceAmount usedAdvanceAmount advanceFrozenAmount errorCode errorDesc",
}

const batchResponseFields = "status errorCode errorDesc userNo tradeMerchantNo merchantOrderNo platformSerialNo receiverAccountNoEnc receiverNameEnc paidAmount fee"

func orderedValues(m map[string]any, fields string) (string, error) {
	var b strings.Builder
	for _, k := range strings.Fields(fields) {
		switch v := m[k].(type) {
		case nil:
		case json.Number:
			b.WriteString(v.String())
		case string:
			b.WriteString(v)
		default:
			return "", paywire.ErrMessage
		}
	}
	return b.String(), nil
}

type legacyPayment struct {
	status, message string
	data            map[string]any
}

func signedPayment(body []byte, kind, key string) (*legacyPayment, bool, string, error) {
	fields, ok := paymentFields[kind]
	if !ok || key == "" {
		return nil, false, "", ErrInput
	}
	var top map[string]any
	if err := paywire.DecodeObject(body, maxGatewayBody, &top); err != nil {
		return nil, false, "", err
	}
	data, ok := top["data"].(map[string]any)
	if !ok {
		s, stringData := top["data"].(string)
		if !stringData || paywire.DecodeObject([]byte(s), maxGatewayBody, &data) != nil {
			return nil, false, "", paywire.ErrMessage
		}
	}
	if _, ok := data["userNo"].(string); !ok {
		return nil, false, "", ErrIdentity
	}
	if data["statusCode"] != nil || data["message"] != nil || top["statusCode"] == nil || top["message"] == nil {
		return nil, false, "", paywire.ErrMessage
	}
	prefix, err := orderedValues(top, "statusCode message")
	if err != nil {
		return nil, false, "", err
	}
	values, err := orderedValues(data, fields)
	if err != nil {
		return nil, false, "", err
	}
	var b strings.Builder
	b.WriteString(prefix)
	b.WriteString(values)
	if kind == "batch_query" && data["batchList"] != nil {
		list, ok := data["batchList"].([]any)
		if !ok {
			return nil, false, "", paywire.ErrMessage
		}
		for _, item := range list {
			row, ok := item.(map[string]any)
			if !ok || row["userNo"] != data["userNo"] {
				return nil, false, "", ErrIdentity
			}
			detail, err := orderedValues(row, batchResponseFields)
			if err != nil {
				return nil, false, "", err
			}
			b.WriteString(detail)
		}
	}
	sig, _ := data["hmac"].(string)
	expected := md5Upper(b.String() + key)
	if !hmac.Equal([]byte(expected), []byte(strings.ToUpper(sig))) {
		return nil, false, "", nil
	}
	// Compatibility callers only receive a calculated value on success.
	status, _ := orderedValues(top, "statusCode")
	message, _ := top["message"].(string)
	return &legacyPayment{status, message, data}, true, expected, nil
}

func verifyPayment(body []byte, kind, key string) (bool, string, error) {
	_, ok, value, err := signedPayment(body, kind, key)
	return ok, value, err
}

func VerifySinglePay(raw []byte, key string) (bool, string, error) {
	return verifyPayment(raw, "single", key)
}
func VerifySinglePayQuery(raw []byte, key string) (bool, string, error) {
	return verifyPayment(raw, "single_query", key)
}
func VerifyBatchPay(raw []byte, key string) (bool, string, error) {
	return verifyPayment(raw, "batch", key)
}
func VerifyBatchPayQuery(raw []byte, key string) (bool, string, error) {
	return verifyPayment(raw, "batch_query", key)
}
func VerifyAccountBalance(raw []byte, key string) (bool, string, error) {
	return verifyPayment(raw, "account", key)
}
func VerifyAdvance(raw []byte, key string) (bool, string, error) {
	return verifyPayment(raw, "advance", key)
}

func Verify(s Response, key string) (bool, string) {
	if key == "" || s == nil {
		return false, ""
	}
	if v := reflect.ValueOf(s); v.Kind() == reflect.Pointer && v.IsNil() {
		return false, ""
	}
	expected := md5Upper(s.BuildVerifyString() + key)
	if !hmac.Equal([]byte(strings.ToUpper(s.GetHmac())), []byte(expected)) {
		return false, ""
	}
	return true, expected
}
