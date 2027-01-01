package huiju

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-pay/gopay"
	"github.com/go-pay/gopay/internal/paywire"
)

// FastpaySecurity is bound to one merchant/algorithm pair. Implementations
// wrap the session key inside the trusted process, never returning it to IO.
// OpenFields must reverify the envelope and restrict allowed field names.
type FastpaySecurity interface {
	SealFastpay(ctx context.Context, method, version string, data map[string]any, sensitive map[string]string) (map[string]string, error)
	VerifyFastpay(ctx context.Context, envelope map[string]string) error
	OpenFields(ctx context.Context, envelope map[string]string, fields []string) (map[string]string, error)
}

type localSecurity struct{ client *FastpayClient }

func NewFastpayRSA(merchant, privateKey, platformKey, algorithm string) (FastpaySecurity, error) {
	c, err := NewFastpayClient(merchant, privateKey, platformKey, "")
	if err != nil {
		return nil, err
	}
	c, err = c.WithSignType(algorithm)
	if err != nil {
		return nil, err
	}
	return localSecurity{c}, nil
}

func NewFastpayWithSecurity(merchant, algorithm, base string, security FastpaySecurity, h *http.Client) (*FastpayClient, error) {
	if base == "" {
		base = FastpayBaseURL
	}
	if security == nil || strings.TrimSpace(merchant) == "" || strings.TrimSpace(merchant) != merchant || algorithm != "2" && algorithm != "3" || !paywire.BaseURL(base) {
		return nil, ErrInput
	}
	return &FastpayClient{MchNo: merchant, security: security, signType: algorithm, baseURL: strings.TrimRight(base, "/"), httpClient: paywire.Client(h)}, nil
}

func (c *FastpayClient) keyService() FastpaySecurity {
	if c.security != nil {
		return c.security
	}
	return localSecurity{c}
}

func (s localSecurity) SealFastpay(ctx context.Context, method, version string, data map[string]any, sensitive map[string]string) (map[string]string, error) {
	if ctx == nil || s.client == nil {
		return nil, ErrInput
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := validateProduct(method, data, sensitive); err != nil {
		return nil, err
	}
	v := maps.Clone(data)
	var key string
	if len(sensitive) > 0 {
		if v == nil {
			return nil, ErrInput
		}
		var err error
		key, err = s.client.randAlnum(16)
		if err != nil {
			return nil, err
		}
		for k, value := range sensitive {
			if _, overlap := v[k]; overlap {
				return nil, ErrInput
			}
			if value == "" {
				continue
			}
			v[k], err = sealFastpayText(value, key)
			if err != nil {
				return nil, err
			}
		}
	}
	return s.client.buildSignedParams(method, version, v, key)
}

func sealFastpayText(value, key string) (string, error) {
	if !utf8.ValidString(value) || len(value) > maxGatewayBody {
		return "", ErrInput
	}
	return AesECBEncrypt(value, key)
}

func (s localSecurity) VerifyFastpay(ctx context.Context, m map[string]string) error {
	if ctx == nil || s.client == nil || ctx.Err() != nil || m["mch_no"] != s.client.MchNo || m["sign_type"] != s.client.signatureType() || !s.client.verifyMessage(FastpaySignString(m), m["sign"]) {
		return gopay.VerifySignatureErr
	}
	return nil
}

func (s localSecurity) OpenFields(ctx context.Context, m map[string]string, fields []string) (map[string]string, error) {
	if err := s.VerifyFastpay(ctx, m); err != nil {
		return nil, err
	}
	var data map[string]json.RawMessage
	if paywire.DecodeObject([]byte(m["data"]), maxGatewayBody, &data) != nil || m["sec_key"] == "" {
		return nil, paywire.ErrMessage
	}
	key, err := RsaDecryptPKCS1(m["sec_key"], s.client.priv)
	if err != nil || len(key) != 16 {
		return nil, gopay.VerifySignatureErr
	}
	out := map[string]string{}
	for _, field := range fields {
		switch field {
		case "sign_no", "bank_card_no", "mobile_no", "payer_name", "id_no", "receive_account_no", "receiver_account_no", "receiver_name":
		default:
			return nil, ErrInput
		}
		var ciphertext string
		if json.Unmarshal(data[field], &ciphertext) != nil || ciphertext == "" {
			return nil, paywire.ErrMessage
		}
		plain, err := AesECBDecrypt(ciphertext, key)
		if err != nil || plain == "" || !utf8.ValidString(plain) {
			return nil, gopay.VerifySignatureErr
		}
		out[field] = plain
	}
	return out, nil
}

// DecryptFields verifies the raw original response or callback before
// opening explicitly selected encrypted fields. Do not log the output.
func (c *FastpayClient) DecryptFields(ctx context.Context, wire []byte, fields ...string) (map[string]string, error) {
	if len(fields) == 0 {
		return nil, ErrInput
	}
	m, err := c.verifiedFields(ctx, wire)
	if err != nil {
		return nil, err
	}
	if err := paywire.Object([]byte(m["data"]), maxGatewayBody); err != nil {
		return nil, err
	}
	values, err := c.keyService().OpenFields(ctx, m, fields)
	if err != nil {
		return nil, gopay.VerifySignatureErr
	}
	return values, nil
}

func validateProduct(method string, data map[string]any, private map[string]string) error {
	// 顶层加密接口不能安全处理批量付款的嵌套收款字段。
	if method == MethodBatchRemit || checkPrivateFields(method, data, false) != nil {
		return ErrInput
	}
	text := func(k string) string { v, _ := data[k].(string); return v }
	require := func(keys string) bool {
		for _, key := range strings.Fields(keys) {
			if strings.TrimSpace(text(key)) == "" && strings.TrimSpace(private[key]) == "" {
				return false
			}
		}
		return true
	}
	for _, k := range []string{"mch_order_no", "refund_order_no", "org_mch_order_no", "merchant_order_no"} {
		if v := text(k); v != "" && !aggregateOrder.MatchString(v) {
			return ErrInput
		}
	}
	for _, k := range []string{"mch_req_time", "org_mch_req_time"} {
		if v := text(k); v != "" {
			if _, err := time.Parse(TimeLayout, v); err != nil {
				return ErrInput
			}
		}
	}
	for _, k := range []string{"order_amount", "refund_amount", "paid_amount"} {
		if v := text(k); v != "" && (!requestAmount.MatchString(v) || aggregateCents(v) == "" || len(v) > 13) {
			return ErrInput
		}
	}
	for _, k := range []string{"callback_url", "page_url", "return_url"} {
		if v := text(k); v != "" && !validOrderURL(v) {
			return ErrInput
		}
	}
	if utf8.RuneCountInString(text("order_desc")) > 60 || utf8.RuneCountInString(text("refund_reason")) > 60 || (private["expire_date"] == "") != (private["cvv"] == "") || text("ip_num") != "" && text("ip_mode") == "" {
		return ErrInput
	}
	refundLimit := 30
	if method == MethodFastpayRefundQuery {
		refundLimit = 32
	}
	if method != MethodFaceApply && method != MethodFaceQuery && len(text("mch_order_no")) > 32 || len(text("refund_order_no")) > refundLimit {
		return ErrInput
	}
	if fund := text("funds_account"); fund != "" && fund != "SETTLED" && fund != "ADVANCE" {
		return ErrInput
	}
	if method == MethodAgreementPay || method == MethodAgreementPaySms || method == MethodAgreementUnSign {
		if (private["sign_no"] == "") == (private["bank_card_no"] == "") {
			return ErrInput
		}
	}
	var keys string
	switch method {
	case MethodRemitQuery:
		keys = "merchant_order_no"
	case MethodRemit:
		keys = "merchant_order_no product_code receiver_account_type paid_amount paid_desc paid_use is_checked receiver_account_no receiver_name"
	case MethodFaceApply:
		keys = "mch_order_no name id_no return_url"
	case MethodFaceQuery:
		keys = "mch_order_no"
	case MethodDirectPaySms:
		keys = "mch_order_no order_amount mch_req_time order_desc callback_url payer_name id_type id_no bank_card_no mobile_no"
	case MethodDirectSmsPay, MethodAgreementSmsPay:
		keys = "mch_order_no mch_req_time sms_code"
	case MethodAgreementSignSms:
		keys = "mch_order_no mch_req_time payer_name id_type id_no mobile_no bank_card_no"
	case MethodAgreementSmsSign:
		keys = "mch_order_no sms_code"
	case MethodAgreementGwSign:
		keys = "mch_order_no payer_name id_type id_no bank_card_type bank_code return_url"
	case MethodAgreementQrySign:
		keys = "mch_order_no"
	case MethodAgreementPay, MethodAgreementPaySms:
		keys = "mch_order_no mch_req_time order_amount order_desc callback_url"
	case MethodAgreementUnSign:
		keys = "mch_order_no mch_req_time"
	case MethodFastpayRefund, MethodNetbankRefund:
		keys = "refund_order_no refund_amount org_mch_order_no org_mch_req_time callback_url"
	case MethodFastpayRefundQuery:
		keys = "refund_order_no"
	case MethodNetbankPrePay:
		keys = "mch_order_no mch_req_time order_amount pay_way_code callback_url order_desc page_url"
	}
	if !require(keys) {
		return ErrInput
	}
	return nil
}
