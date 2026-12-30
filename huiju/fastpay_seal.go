package huiju

import (
	"reflect"
	"strings"

	"github.com/go-pay/gopay/internal/paywire"
)

// 下列产品的敏感字段必须由签验层独立加密。批量付款另有逐笔加密接口。
func privateFields(method string) string {
	switch method {
	case MethodDirectPaySms, MethodAgreementSignSms:
		return "payer_name id_no bank_card_no mobile_no expire_date cvv"
	case MethodAgreementGwSign:
		return "payer_name id_no"
	case MethodAgreementPay, MethodAgreementPaySms, MethodAgreementUnSign:
		return "sign_no bank_card_no"
	case MethodFaceApply:
		return "name id_no"
	case MethodRemit:
		return "receiver_account_no receiver_name"
	}
	return ""
}

func checkPrivateFields(method string, public map[string]any, encrypted bool) error {
	names := strings.Fields(privateFields(method))
	if len(names) == 0 {
		return nil
	}
	for k, v := range public {
		for _, name := range names {
			if !strings.EqualFold(k, name) {
				continue
			}
			text, ok := v.(string)
			if !encrypted || k != name || !ok || !sealedValue(text) {
				return ErrInput
			}
		}
	}
	return nil
}

// 只向网关交付签验前确定的公开字段和规定位置上的密文。
// 签名服务属于受信任的密钥边界。网络层不解开密文，也不替它验证私钥归属。
func checkSealedData(params map[string]string, biz map[string]any, sensitive map[string]string) error {
	for k := range params {
		switch k {
		case "method", "version", "rand_str", "mch_no", "sign_type", "data", "sign", "sec_key":
		default:
			return ErrIdentity
		}
	}
	if len(params["rand_str"]) != 32 || strings.Trim(params["rand_str"], fastpayAlnum) != "" || !sealedValue(params["sign"]) {
		return ErrIdentity
	}
	if len(sensitive) > 0 && !sealedValue(params["sec_key"]) || len(sensitive) == 0 && params["sec_key"] != "" {
		return ErrIdentity
	}
	var sent, expected map[string]any
	raw, err := marshalNoEscape(biz)
	if err != nil || paywire.DecodeObject([]byte(raw), maxGatewayBody, &expected) != nil || paywire.DecodeObject([]byte(params["data"]), maxGatewayBody, &sent) != nil {
		return ErrIdentity
	}
	for k, want := range sensitive {
		if want == "" {
			continue
		}
		encrypted, ok := sent[k].(string)
		if !ok || encrypted == want || !sealedValue(encrypted) {
			return ErrIdentity
		}
		delete(sent, k)
	}
	if !reflect.DeepEqual(sent, expected) {
		return ErrIdentity
	}
	return nil
}
