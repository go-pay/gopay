package yeepay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

const (
	accountPayoutPath      = "/rest/v1.0/account/pay/order"
	accountPayoutQueryPath = "/rest/v1.0/account/pay/system/query"
)

// CreatePayout 调用官方企业付款接口，不重试、不切换渠道。
// RSA 也可以对应 CFCA 国际证书；证书与应用的绑定由易宝校验，不能仅凭私钥 PEM 形态断言无资格。
// 此方法仅提供通道能力，调用方必须先持久化请求号、金额及操作者，再显式发起付款。
func (c *Client) CreatePayout(params map[string]string) (json.RawMessage, error) {
	return c.CreatePayoutContext(context.Background(), params)
}
func (c *Client) CreatePayoutContext(ctx context.Context, params map[string]string) (json.RawMessage, error) {
	if c == nil {
		return nil, errors.New("易宝客户端未初始化")
	}
	var body, err = buildPayoutParams(c.MerchantNo, c.ParentMerchantNo, params)
	if err != nil {
		return nil, err
	}
	var data, callErr = c.PostFormContext(ctx, accountPayoutPath, body)
	return parsePayoutResponse(data, callErr)
}

// QueryPayout 按原请求号查询企业付款结果，不触发重新付款。
func (c *Client) QueryPayout(requestNo string) (json.RawMessage, error) {
	return c.QueryPayoutContext(context.Background(), requestNo)
}

// QueryPayoutContext queries one original payout request with caller cancellation.
func (c *Client) QueryPayoutContext(ctx context.Context, requestNo string) (json.RawMessage, error) {
	if c == nil {
		return nil, errors.New("易宝客户端未初始化")
	}
	if !validPayoutID(requestNo) {
		return nil, ErrInput
	}
	return c.QueryPayoutVerifiedContext(ctx, requestNo)
}

func validPayoutID(value string) bool { return len(value) <= 32 && tokenID.MatchString(value) }

// ValidatePayoutParams validates a payout request without creating a client or
// performing network I/O. It is intended for offline tools and CI checks.
func ValidatePayoutParams(merchantNo, parentMerchantNo string, input map[string]string) error {
	_, err := buildPayoutParams(merchantNo, parentMerchantNo, input)
	return err
}

func buildPayoutParams(merchantNo, parentMerchantNo string, input map[string]string) (map[string]string, error) {
	if !validPayoutID(merchantNo) || parentMerchantNo != "" && !validPayoutID(parentMerchantNo) {
		return nil, ErrInput
	}
	var params = make(map[string]string, len(input)+2)
	const allowed = " requestNo orderAmount receiveType receiverAccountNo receiverAccountName bankAccountType branchBankCode receiverBankCode feeChargeSide comments terminalType notifyUrl remark receiptComments "
	for key, value := range input {
		if key == "" || strings.ContainsAny(key, " \t\r\n") || !strings.Contains(allowed, " "+key+" ") {
			return nil, ErrInput
		}
		if value != strings.TrimSpace(value) || !utf8.ValidString(value) || strings.ContainsAny(value, "\x00\r\n") {
			return nil, ErrInput
		}
		if value != "" {
			params[key] = value
		}
	}
	for _, key := range []string{"requestNo", "orderAmount", "receiveType", "receiverAccountNo", "receiverAccountName", "bankAccountType"} {
		if params[key] == "" {
			return nil, fmt.Errorf("企业付款缺少参数 %s", key)
		}
	}
	if !validAmount(params["orderAmount"]) || !validPayoutID(params["requestNo"]) || params["notifyUrl"] != "" && !callbackURL(params["notifyUrl"]) {
		return nil, ErrInput
	}
	for field, limit := range map[string]int{
		"receiverAccountNo": 32, "receiverAccountName": 64, "receiverBankCode": 32, "branchBankCode": 32,
		"notifyUrl": 128, "remark": 256, "receiptComments": 64, "comments": 64,
	} {
		if utf8.RuneCountInString(params[field]) > limit {
			return nil, ErrInput
		}
	}
	switch params["receiveType"] {
	case "REAL_TIME", "TWO_HOUR", "NEXT_DAY":
	default:
		return nil, ErrInput
	}
	switch params["bankAccountType"] {
	case "DEBIT_CARD", "CREDIT_CARD", "QUASI_CREDIT_CARD", "PASSBOOK", "UNIT_SETTLE_CARD", "PUBLIC_CARD":
	default:
		return nil, ErrInput
	}
	switch params["feeChargeSide"] {
	case "", "PAYER", "PAYEE":
	default:
		return nil, ErrInput
	}
	switch params["terminalType"] {
	case "", "PC", "PHONE", "PAD", "NFC", "DTV", "MPOS", "OTHER":
	default:
		return nil, ErrInput
	}
	if params["branchBankCode"] == "" && params["receiverBankCode"] == "" {
		return nil, errors.New("易宝付款必须填写总行编码或支行编码")
	}
	if parentMerchantNo == "" {
		parentMerchantNo = merchantNo
	}
	params["merchantNo"], params["parentMerchantNo"] = merchantNo, parentMerchantNo
	return params, nil
}

// UA00000 仅代表接口受理，不等于到账；SUCCESS/FAIL 等终态由调用方按原请求核实。
func parsePayoutResponse(data json.RawMessage, callErr error) (json.RawMessage, error) {
	if callErr != nil {
		return data, callErr
	}
	var result struct {
		ReturnCode string `json:"returnCode"`
		ReturnMsg  string `json:"returnMsg"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return data, errors.New("易宝企业付款响应格式错误")
	}
	if result.ReturnCode != "UA00000" {
		return data, &BusinessError{Code: result.ReturnCode, Message: result.ReturnMsg}
	}
	return data, nil
}
