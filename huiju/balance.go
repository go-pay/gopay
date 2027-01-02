package huiju

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
)

// QueryAccountBalance 查询 108 号接口的可取余额。金额保留汇聚返回的小数位。
func (c *JoinClient) QueryAccountBalance(ctx context.Context) (*AccountBalanceData, error) {
	r, err := c.balance(ctx, "account", joinURL_AccountBalanceQuery)
	if err != nil {
		return nil, err
	}
	return &AccountBalanceData{
		StatusCode: 2001, Message: r.message, UserNo: c.MerchantNo,
		UserName: r.stringValue("userName"), Currency: r.stringValue("currency"),
		UseAbleSettAmount:         r.stringValue("useAbleSettAmount"),
		AvailableSettAmountFrozen: r.stringValue("availableSettAmountFrozen"),
		Hmac:                      r.stringValue("hmac"),
	}, nil
}

// QueryAdvanceBalance 查询 108 号接口的收款余额，包括当日未清算、已使用和冻结金额。
func (c *JoinClient) QueryAdvanceBalance(ctx context.Context) (*AdvanceData, error) {
	r, err := c.balance(ctx, "advance", joinURL_AdvanceQuery)
	if err != nil {
		return nil, err
	}
	return &AdvanceData{
		StatusCode: 2001, Message: r.message, UserNo: c.MerchantNo,
		UserName: r.stringValue("userName"), Currency: r.stringValue("currency"),
		UseAbleAdvanceAmount: r.stringValue("useAbleAdvanceAmount"),
		CurrentAdvanceAmount: r.stringValue("currentAdvanceAmount"),
		UsedAdvanceAmount:    r.stringValue("usedAdvanceAmount"),
		AdvanceFrozenAmount:  r.stringValue("advanceFrozenAmount"),
		Hmac:                 r.stringValue("hmac"),
	}, nil
}

func (r *legacyPayment) stringValue(name string) string {
	switch v := r.data[name].(type) {
	case string:
		return v
	case json.Number:
		return v.String()
	}
	return ""
}

func (c *JoinClient) balance(ctx context.Context, kind, endpoint string) (*legacyPayment, error) {
	if ctx == nil || c == nil {
		return nil, ErrInput
	}
	client := c.WithContext(ctx)
	req, err := client.preparePayout(nil, "userNo")
	if err != nil {
		return nil, err
	}
	_, r, err := client.legacyPayment(kind, endpoint, req, c.MerchantNo)
	if err != nil {
		return nil, err
	}
	name, _ := r.data["userName"].(string)
	if r.status != "2001" || strings.TrimSpace(r.message) == "" || strings.TrimSpace(name) == "" ||
		r.stringValue("currency") != "201" || r.stringValue("errorCode") != "" || r.stringValue("errorDesc") != "" {
		return nil, ErrIdentity
	}
	// 只读取本产品签名表中的字段。两类余额都有独立的必填金额，不能混用或补零。
	fields := strings.Fields(paymentFields[kind])
	for k := range r.data {
		if k != "hmac" && !slices.Contains(fields, k) {
			return nil, ErrIdentity
		}
	}
	amounts := []string{"useAbleSettAmount", "availableSettAmountFrozen"}
	if kind == "advance" {
		amounts = []string{"useAbleAdvanceAmount", "currentAdvanceAmount", "usedAdvanceAmount", "advanceFrozenAmount"}
	}
	for _, k := range amounts {
		if !aggregateYuan.MatchString(r.stringValue(k)) {
			return nil, ErrIdentity
		}
	}
	return r, nil
}
