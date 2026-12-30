package yeepay

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"

	"github.com/go-pay/gopay/internal/paywire"
)

const (
	accountBalancePath   = "/rest/v1.0/account/balance/query"
	allBalancesPath      = "/rest/v1.0/account/accountinfos/query"
	accountBookQueryPath = "/rest/v1.0/account/account-manage/account/query"
)

// 账户余额可以为零，不复用要求正数的交易金额规则。
var accountAmount = regexp.MustCompile(`^-?(0|[1-9][0-9]{0,29})(\.[0-9]{1,2})?$`)

// AccountBalance 是资金账户余额及账户状态。
type AccountBalance struct {
	MerchantNo        string      `json:"merchantNo"`
	AccountNo         string      `json:"accountNo"`
	AccountCreateTime string      `json:"accountCreateTime"`
	AccountStatus     string      `json:"accountStatus"`
	Balance           json.Number `json:"balance"`
}

// AccountInfo 是全部账户查询中的一行。未回显账户状态时不推断可用性。
type AccountInfo struct {
	AccountType   string      `json:"accountType"`
	AccountStatus string      `json:"accountStatus"`
	CreateTime    string      `json:"createTime"`
	Balance       json.Number `json:"balance"`
}

// AccountBalances 保留平台返回顺序及独立的可选总余额。
type AccountBalances struct {
	MerchantNo          string        `json:"merchantNo"`
	InitiateMerchantNo  string        `json:"initiateMerchantNo"`
	TotalAccountBalance json.Number   `json:"totalAccountBalance"`
	AccountInfoList     []AccountInfo `json:"accountInfoList"`
}

// AccountBookBalance 只保留账簿标识和余额，不展开证件或绑卡信息。
type AccountBookBalance struct {
	MerchantNo            string      `json:"merchantNo"`
	YPAccountBookNo       string      `json:"ypAccountBookNo"`
	MerchantAccountBookNo string      `json:"merchantAccountBookNo"`
	AccountBookType       string      `json:"accountBookType"`
	Balance               json.Number `json:"balance"`
	FreezeBalance         json.Number `json:"freezeBalance"`
}

func (c *Client) checkAccountIdentity(raw []byte, input map[string]string) error {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || !canonicalResultFields(fields) || !accountFields(fields) {
		return paywire.ErrMessage
	}
	for k, want := range map[string]string{"merchantNo": c.MerchantNo, "parentMerchantNo": c.ParentMerchantNo, "initiateMerchantNo": c.ParentMerchantNo, "ypAccountBookNo": input["ypAccountBookNo"]} {
		v, ok := fields[k]
		if !ok && (k == "parentMerchantNo" || k == "initiateMerchantNo" || k == "ypAccountBookNo" && want == "") {
			continue
		}
		var id string
		if json.Unmarshal(v, &id) != nil || want == "" || id != want {
			return ErrIdentity
		}
	}
	return nil
}

func accountFields(fields map[string]json.RawMessage) bool {
	for k, v := range fields {
		for _, name := range []string{"accountStatus", "accountType", "accountNo", "accountInfoList", "initiateMerchantNo", "ypAccountBookNo", "merchantAccountBookNo", "accountBookType", "balance", "freezeBalance", "totalAccountBalance"} {
			if strings.EqualFold(k, name) && (k != name || string(v) == "null") {
				return false
			}
		}
	}
	return true
}

func validAccountStatus(value string) bool {
	switch value {
	case "AVAILABLE", "FROZEN", "FROZEN_CREDIT", "FROZEN_DEBIT", "CANCELLATION":
		return true
	}
	return false
}

func validAccountType(value string) bool {
	switch value {
	case "SETTLE_ACCOUNT", "FUND_ACCOUNT", "MARKET_ACCOUNT", "DIVIDE_ACCOUNT", "FEE_ACCOUNT", "SPECIAL_FUND_ACCOUNT", "DIVIDE_FUND_ACCOUNT", "DIVIDE_PENDING_ACCOUNT":
		return true
	}
	return false
}

// QueryAccountBalance 查询当前商户的资金账户。冻结状态与余额分开返回。
func (c *Client) QueryAccountBalance(ctx context.Context) (*AccountBalance, error) {
	if !c.accountConfigured() {
		return nil, ErrConfig
	}
	raw, err := c.AccountPreparationContext(ctx, "accountBalance", nil)
	if err != nil {
		return nil, err
	}
	var r AccountBalance
	if json.Unmarshal(raw, &r) != nil || !accountAmount.MatchString(r.Balance.String()) || !validAccountStatus(r.AccountStatus) ||
		r.AccountNo != "" && !tokenID.MatchString(r.AccountNo) {
		return nil, ErrIdentity
	}
	return &r, nil
}

// QueryAccountBalances 获取商户全部账户，不合并受限余额或自动推算总额。
func (c *Client) QueryAccountBalances(ctx context.Context) (*AccountBalances, error) {
	if !c.accountConfigured() {
		return nil, ErrConfig
	}
	raw, err := c.AccountPreparationContext(ctx, "allBalances", nil)
	if err != nil {
		return nil, err
	}
	var r AccountBalances
	if json.Unmarshal(raw, &r) != nil || len(r.AccountInfoList) == 0 || r.TotalAccountBalance != "" && !accountAmount.MatchString(r.TotalAccountBalance.String()) {
		return nil, ErrIdentity
	}
	var view struct {
		Accounts []map[string]json.RawMessage `json:"accountInfoList"`
	}
	if json.Unmarshal(raw, &view) != nil || len(view.Accounts) != len(r.AccountInfoList) {
		return nil, paywire.ErrMessage
	}
	seen := make(map[string]bool)
	for i, v := range r.AccountInfoList {
		row := view.Accounts[i]
		if !accountFields(row) || !validAccountType(v.AccountType) || seen[v.AccountType] || !accountAmount.MatchString(v.Balance.String()) ||
			row["accountStatus"] != nil && !validAccountStatus(v.AccountStatus) {
			return nil, ErrIdentity
		}
		seen[v.AccountType] = true
	}
	return &r, nil
}

// QueryAccountBookBalance 按易宝记账簿编号查询可用余额和冻结金额。金额单位元。
func (c *Client) QueryAccountBookBalance(ctx context.Context, bookNo string) (*AccountBookBalance, error) {
	if !c.accountConfigured() {
		return nil, ErrConfig
	}
	if !validPayoutID(bookNo) {
		return nil, ErrInput
	}
	raw, err := c.AccountPreparationContext(ctx, "accountBook", map[string]string{"ypAccountBookNo": bookNo})
	if err != nil {
		return nil, err
	}
	var r AccountBookBalance
	if json.Unmarshal(raw, &r) != nil || !accountAmount.MatchString(r.Balance.String()) || !accountAmount.MatchString(r.FreezeBalance.String()) ||
		r.AccountBookType != "" && r.AccountBookType != "BUSINESS" && r.AccountBookType != "PERSON" ||
		r.MerchantAccountBookNo != "" && !validPayoutID(r.MerchantAccountBookNo) {
		return nil, ErrIdentity
	}
	return &r, nil
}
