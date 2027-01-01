package yeepay

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/go-pay/gopay"
)

const (
	rechargePath      = "/rest/v1.0/account/recharge"
	rechargeQueryPath = "/rest/v1.0/account/recharge/query"

	RechargeBankTransfer = "BANK_TRANSFER"
	RechargeB2B          = "B2B"
	RechargeB2C          = "B2C"
	RechargeBankPay      = "BANK_PAY"
	RechargeQuickPublic  = "QUICK_PUBLIC"
)

func rechargeAccount(account string) bool {
	return account == "FUND_ACCOUNT" || account == "FEE_ACCOUNT" || account == "MARKET_ACCOUNT"
}

func rechargePayType(value string) bool {
	switch value {
	case RechargeBankTransfer, RechargeB2B, RechargeB2C, RechargeBankPay, RechargeQuickPublic:
		return true
	}
	return false
}

func rechargeText(value string, limit int) bool {
	return utf8.ValidString(value) && strings.TrimSpace(value) == value && utf8.RuneCountInString(value) <= limit && !strings.ContainsFunc(value, unicode.IsControl)
}

// Validate 按充值方式校验扩展字段。个人和企业网银使用 redirectUrl，银行扣款按银行选取参数。
func (r RechargeRequest) Validate() error {
	_, err := r.payload("", "")
	return err
}

func (r RechargeRequest) extension() (string, error) {
	if !validPayoutID(r.RequestNo) || !validAmount(r.Amount) ||
		r.AccountType != "" && !rechargeAccount(r.AccountType) || r.FeeType != "" && r.FeeType != "OUTER" && r.FeeType != "INTER" ||
		r.NotifyURL != "" && !callbackURL(r.NotifyURL) || !rechargeText(r.Remark, 128) || !rechargeText(r.MacAddress, 64) {
		return "", ErrInput
	}
	extra := r.Extra
	check := func(allowed string) bool {
		for k, v := range extra {
			if k == "" || !tokenID.MatchString(k) || !strings.Contains(" "+allowed+" ", " "+k+" ") || v == "" || !rechargeText(v, 4096) {
				return false
			}
		}
		return true
	}
	bank := extra["bankCode"]
	switch r.PayType {
	case RechargeBankTransfer:
		if len(extra) == 0 {
			return "", nil
		}
	case RechargeB2B, RechargeB2C:
		if check("bankCode redirectUrl") && validPayoutID(bank) && callbackURL(extra["redirectUrl"]) {
			return "requestExtParams4NetPay", nil
		}
	case RechargeBankPay:
		switch bank {
		case "BOL":
			usage := extra["bankUsage"]
			if check("bankCode bankPayCertificate userRequestIP bankUsage") && extra["bankPayCertificate"] != "" && net.ParseIP(extra["userRequestIP"]) != nil &&
				(usage == "" || usage == "TRANSFER" || usage == "REFUND" || usage == "WITHDRAW") {
				return "requestExtParams4BankPay", nil
			}
		case "XIB", "FJHTB", "WHZBB", "XWB", "HXBXB", "SUNINGBANK", "WHLHB", "WEBANK":
			if check("bankCode bankAccountNo") && validPayoutID(extra["bankAccountNo"]) {
				return "requestExtParams4BankPay", nil
			}
		}
	case RechargeQuickPublic:
		if extra == nil || !check("bankCode bankCardNo") || len(extra["bankCardNo"]) > 64 {
			return "", ErrInput
		}
		switch bank {
		case "", "BOL", "XIB", "XWB", "HXBXB", "SUNINGBANK", "WHLHB":
			return "quickPublicRequestDTO", nil
		}
	}
	return "", ErrInput
}

// BuildRechargeRequest 构造并签署充值 JSON 请求，不发起网络调用。
func (c *Client) BuildRechargeRequest(ctx context.Context, r RechargeRequest) (*http.Request, error) {
	if !c.accountConfigured() {
		return nil, ErrConfig
	}
	b, err := r.payload(c.MerchantNo, c.ParentMerchantNo)
	if err != nil {
		return nil, err
	}
	return c.BuildJSONRequest(ctx, rechargePath, b)
}

// Validate and BuildRechargeRequest use the same JSON number and extension encoding.
func (r RechargeRequest) payload(merchant, parent string) ([]byte, error) {
	key, err := r.extension()
	if err != nil {
		return nil, err
	}
	fields := gopay.BodyMap{"merchantNo": merchant, "parentMerchantNo": parent, "requestNo": r.RequestNo,
		"amount": json.Number(r.Amount), "payType": r.PayType}
	for k, v := range map[string]string{"accountType": r.AccountType, "feeType": r.FeeType, "remark": r.Remark, "notifyUrl": r.NotifyURL, "macAddress": r.MacAddress} {
		if v != "" {
			fields[k] = v
		}
	}
	if key != "" {
		fields[key] = r.Extra
	}
	b, err := json.Marshal(fields)
	if err != nil {
		return nil, ErrInput
	}
	return b, nil
}

// Recharge 使用多种支付方式的 JSON 接口下单一次。PAY_SUCCESS 仍需查证充值入账结果。
func (c *Client) Recharge(ctx context.Context, r RechargeRequest) (*RechargeResult, error) {
	req, err := c.BuildRechargeRequest(ctx, r)
	if err != nil {
		return nil, err
	}
	result, err := c.sendRequest(req, rechargePath, map[string]string{"requestNo": r.RequestNo})
	if err != nil {
		return nil, err
	}
	return c.rechargeResult(result, r.original(), false)
}

// VerifyRechargeResponse 只用于独立发送充值 JSON 请求后取得的 HTTP 200 原始应答。
// 核对原订单不需要再次加载银行卡号或银行凭证。
func (c *Client) VerifyRechargeResponse(ctx context.Context, h http.Header, body []byte, original RechargeOrder) (*RechargeResult, error) {
	if !c.accountConfigured() {
		return nil, ErrConfig
	}
	if original.Validate() != nil || original.RequestNo == "" || !rechargePayType(original.PayType) {
		return nil, ErrInput
	}
	if original.AccountType == "" {
		original.AccountType = "FUND_ACCOUNT"
	}
	raw, err := c.VerifyResponse(ctx, h, body)
	if err != nil {
		return nil, err
	}
	result, err := c.checkResult(rechargePath, map[string]string{"requestNo": original.RequestNo}, raw)
	if err != nil {
		return nil, err
	}
	return c.rechargeResult(result, original, false)
}

func (c *Client) accountConfigured() bool {
	return c != nil && c.security != nil && validPayoutID(c.MerchantNo) && validPayoutID(c.ParentMerchantNo)
}

func (r RechargeRequest) original() RechargeOrder {
	account := r.AccountType
	if account == "" {
		account = "FUND_ACCOUNT"
	}
	return RechargeOrder{RequestNo: r.RequestNo, Amount: r.Amount, PayType: r.PayType, AccountType: account}
}
