package yeepay

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/go-pay/gopay/internal/paywire"
)

const cardBINPath = "/rest/v1.0/frontcashier/getcardbin"
const cardBINTimeout = 5 * time.Second

// CardBINResult contains only the bank information returned by YeePay.
type CardBINResult struct {
	BankCode     string `json:"bankCode"`
	BankName     string `json:"bankName"`
	BankCardType string `json:"bankCardType"`
	CardOrg      string `json:"cardOrg,omitempty"`
}

// QueryCardBIN identifies a card without creating an order or changing funds.
func (c *Client) QueryCardBIN(ctx context.Context, cardNo string) (*CardBINResult, error) {
	if !validCardBINNumber(cardNo) {
		return nil, errors.New("bankCardNo must contain 6 to 32 digits")
	}
	if ctx == nil {
		return nil, errors.New("card BIN query context is required")
	}
	queryCtx, cancel := context.WithTimeout(ctx, cardBINTimeout)
	defer cancel()
	if err := queryCtx.Err(); err != nil {
		return nil, err
	}
	raw, err := c.PostFormContext(queryCtx, cardBINPath, map[string]string{"bankCardNo": cardNo})
	if err != nil {
		return nil, err
	}
	return ParseCardBINResult(raw)
}

// ParseCardBINResult accepts only a successful BIN result and never returns the card number.
func ParseCardBINResult(raw json.RawMessage) (*CardBINResult, error) {
	var result struct {
		Code string `json:"code"`
		CardBINResult
	}
	if err := paywire.DecodeObject(raw, paywire.Limit, &result); err != nil {
		return nil, err
	}
	if result.Code != "NOP00000" || result.BankCode == "" || result.BankName == "" ||
		(result.BankCardType != "DEBIT" && result.BankCardType != "CREDIT") {
		return nil, errors.New("易宝银行卡识别未返回有效银行及卡种")
	}
	return &result.CardBINResult, nil
}

func validCardBINNumber(cardNo string) bool {
	if len(cardNo) < 6 || len(cardNo) > 32 {
		return false
	}
	for _, ch := range cardNo {
		if ch < '0' || ch > '9' {
			return false
		}
	}
	return true
}
