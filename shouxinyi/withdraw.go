package shouxinyi

import (
	"context"
	"crypto/hmac"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"github.com/go-pay/gopay/internal/paywire"
)

const (
	Withdraw      = "/wallet/withdraw"
	WithdrawQuery = "/wallet/withdrawQuery"
)

var coordinate = regexp.MustCompile(`^-?(0|[1-9][0-9]{0,2})(\.[0-9]+)?$`)

func validCoordinate(s string, limit int) bool {
	if len(s) > 10 || !coordinate.MatchString(s) {
		return false
	}
	whole, frac, _ := strings.Cut(strings.TrimPrefix(s, "-"), ".")
	n, _ := strconv.Atoi(whole)
	return n < limit || n == limit && strings.Trim(frac, "0") == ""
}

func validReceived(withdraw, received string) bool {
	return received == "" || validFen(received) && (len(received) < len(withdraw) || len(received) == len(withdraw) && received <= withdraw)
}

// ValidateWithdraw 校验提现请求。近场交易须由接入方提供实际的经营位置。
func ValidateWithdraw(r WithdrawOrder) error {
	if !validRequestID(r.RequestId) || !validFen(r.WithdrawAmount) || !validURL(r.NotifyUrl) ||
		!validText(r.Remark, 32, false) || !option(r.DeputeMark, "DO_DEPUTE", "NOT_DO_DEPUTE") ||
		r.ReceivedAmount != "" && r.DeputeMark != "DO_DEPUTE" || !validReceived(r.WithdrawAmount, r.ReceivedAmount) {
		return ErrInput
	}
	if p := r.Location; p != nil && (!validCoordinate(p.Lng, 180) || !validCoordinate(p.Lat, 90)) {
		return ErrInput
	}
	return nil
}

// CheckFee 用已确定的手续费校验托管模式的到账金额下限。手续费只在本地使用，单位分。
func (r WithdrawOrder) CheckFee(fee string) error {
	if ValidateWithdraw(r) != nil || r.ReceivedAmount == "" || fee != "0" && !validFen(fee) {
		return ErrInput
	}
	amount, _ := strconv.ParseUint(r.WithdrawAmount, 10, 64)
	actual, _ := strconv.ParseUint(r.ReceivedAmount, 10, 64)
	cost, _ := strconv.ParseUint(fee, 10, 64)
	if cost > amount || actual < amount-cost {
		return ErrInput
	}
	return nil
}

// Withdraw 只提交一次提现申请，平台受理后保存返回的 OrderId。
func (c *Client) Withdraw(ctx context.Context, req *WithdrawOrder) (*WithdrawResponse, error) {
	if !c.configured() || req == nil || ValidateWithdraw(*req) != nil {
		return nil, ErrInput
	}
	if !c.matchesMerchant(req.MerchantId, req.PartnerId) {
		return nil, ErrIdentity
	}
	r := *req
	r.MerchantId, r.PartnerId = c.MerchantID, c.PartnerID
	var v WithdrawResponse
	if err := c.ExecuteRequestContext(ctx, Withdraw, &r, &v); err != nil {
		return nil, err
	}
	if v.Status != "SUCCESS" || !validHeaderIdentity(v.OrderId, true) {
		return nil, ErrIdentity
	}
	return &v, nil
}

// Validate 校验原始提现记录。未取得提现流水时仍可按商户请求号查单。
func (r WithdrawRecord) Validate() error {
	if !validRequestID(r.RequestId) || !validHeaderIdentity(r.OrderId, false) || !validFen(r.WithdrawAmount) ||
		!validReceived(r.WithdrawAmount, r.ReceivedAmount) || !option(r.DeputeMark, "DO_DEPUTE", "NOT_DO_DEPUTE") ||
		!option(r.AccountType, "PUBLIC", "PRIVATE") || !validHeaderIdentity(r.BankCode, false) ||
		!validText(r.AccountName, 256, false) || !validText(r.BankCardNumberDec, 128, false) {
		return ErrInput
	}
	return nil
}

// QueryWithdrawDetail 按原请求号查询，核对原提现金额和已知的收款资料。
func (c *Client) QueryWithdrawDetail(ctx context.Context, original WithdrawRecord) (*WithdrawResult, error) {
	if err := original.Validate(); err != nil {
		return nil, err
	}
	var r withdrawResponse
	if err := c.orderRequest(ctx, WithdrawQuery, original.RequestId, &r); err != nil {
		return nil, err
	}
	if r.Status != "SUCCESS" {
		return nil, ErrIdentity
	}
	return c.withdrawResult(&r, original, false)
}

// VerifyWithdrawCallback 验签并核对提现终态。通知使用 withdrawStatus，没有同步请求的 status。
func (c *Client) VerifyWithdrawCallback(body []byte, encryptKey string, original WithdrawRecord) (*WithdrawResult, error) {
	if err := original.Validate(); err != nil {
		return nil, err
	}
	raw, fields, err := c.authenticatedPayload(body, encryptKey)
	if err != nil {
		return nil, err
	}
	for _, name := range []string{"status", "reason", "serialNumber", "amount", "currency", "orderAmount", "orderCurrency"} {
		if fields[name] != nil {
			return nil, ErrIdentity
		}
	}
	var r withdrawResponse
	if json.Unmarshal(raw, &r) != nil {
		return nil, paywire.ErrMessage
	}
	return c.withdrawResult(&r, original, true)
}

func (c *Client) withdrawResult(r *withdrawResponse, x WithdrawRecord, notify bool) (*WithdrawResult, error) {
	if r.MerchantId != c.MerchantID || r.PartnerId != "" && r.PartnerId != c.PartnerID ||
		r.RequestId != x.RequestId || !validHeaderIdentity(r.OrderId, true) || x.OrderId != "" && r.OrderId != x.OrderId ||
		r.WithdrawAmount != x.WithdrawAmount || !validReceived(x.WithdrawAmount, r.ReceivedAmount) ||
		!option(r.DeputeMark, "DO_DEPUTE", "NOT_DO_DEPUTE") || x.DeputeMark != "" && (!notify || r.DeputeMark != "") && r.DeputeMark != x.DeputeMark ||
		!option(r.AccountType, "PUBLIC", "PRIVATE") || !validHeaderIdentity(r.BankCode, false) {
		return nil, ErrIdentity
	}
	if x.ReceivedAmount != "" && (r.ReceivedAmount != "" || r.WithdrawStatus == "SUCCESS") && r.ReceivedAmount != x.ReceivedAmount {
		return nil, ErrIdentity
	}
	if x.AccountType != "" && r.AccountType != x.AccountType || x.BankCode != "" && r.BankCode != x.BankCode ||
		x.AccountName != "" && !hmac.Equal([]byte(x.AccountName), []byte(r.AccountName)) ||
		x.BankCardNumberDec != "" && !hmac.Equal([]byte(x.BankCardNumberDec), []byte(r.BankCardNumberDec)) {
		return nil, ErrIdentity
	}
	switch r.WithdrawStatus {
	case "SUCCESS", "FAIL":
	case "INIT", "REMITING":
		if notify {
			return nil, ErrIdentity
		}
	default:
		return nil, ErrIdentity
	}
	result := r.WithdrawResult
	return &result, nil
}
