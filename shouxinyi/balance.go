package shouxinyi

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"time"

	"github.com/go-pay/gopay/internal/paywire"
)

const (
	BalanceQuery         = "/member/balanceQuery"
	AccountSnapshotQuery = "/member/queryAccountSnapshot"
	TransferBalanceQuery = "/transferDomestic/account/availableTransferBalance"
)

var balanceAmount = regexp.MustCompile(`^-?(0|[1-9][0-9]{0,49})$`)

func balanceOnly(m map[string]json.RawMessage) bool {
	for _, key := range []string{"orderId", "serialNumber", "withdrawStatus", "withdrawAmount", "orderAmount", "amount", "availableTransferBalance"} {
		if m[key] != nil {
			return false
		}
	}
	return true
}

func balanceCurrency(code string) bool {
	switch code {
	case "CNY", "USD", "EUR", "JPY", "GBP", "HKD", "AUD", "CAD", "CHF", "DKK", "NOK", "SGD", "SEK", "MOP", "TWD", "THB", "KRW", "NZD":
		return true
	}
	return false
}

func accountType(v string) bool {
	return option(v, "allAccount", "fundAccount", "settlementAccount", "reserveAccount")
}

func balanceTime(s string) bool {
	t, err := time.Parse(time.DateTime, s)
	return err == nil && t.Year() > 0 && t.Format(time.DateTime) == s
}

func (r BalanceRequest) Validate() error {
	if r.RequestId != "" && !validRequestID(r.RequestId) || !balanceCurrency(r.Currency) || !accountType(r.AccountType) || !balanceTime(r.DateTime) {
		return ErrInput
	}
	return nil
}

func (r AccountSnapshotRequest) Validate() error {
	date, err := time.Parse(time.DateOnly, r.SnapshotDate)
	if err != nil || date.Year() == 0 || !balanceCurrency(r.Currency) || !accountType(r.QueryAccountType) || !balanceTime(r.RequestTime) || r.SnapshotDate >= r.RequestTime[:10] {
		return ErrInput
	}
	return nil
}

// BuildBalanceRequest 签名并加密商户余额请求，未填写请求号时请求头和正文都省略 requestId。
func (c *Client) BuildBalanceRequest(ctx context.Context, request BalanceRequest) (*http.Request, error) {
	if !c.configured() || request.Validate() != nil {
		return nil, ErrInput
	}
	data := struct {
		MerchantId string `json:"merchantId"`
		PartnerId  string `json:"partnerId,omitempty"`
		BalanceRequest
	}{c.MerchantID, c.PartnerID, request}
	return c.buildEnvelope(ctx, BalanceQuery, request.RequestId, data)
}

// QueryBalance 查询当前商户的一种账户和币种。账户类型留空时平台默认查询总账户。
func (c *Client) QueryBalance(ctx context.Context, request BalanceRequest) (*BalanceResult, error) {
	r, err := c.BuildBalanceRequest(ctx, request)
	if err != nil {
		return nil, err
	}
	body, key, err := c.sendEnvelope(r)
	if err != nil {
		return nil, err
	}
	return c.VerifyBalanceResponse(body, key, request)
}

// VerifyBalanceResponse 只校验实时余额的 HTTP 200 应答。此接口允许平台省略 requestId，
// 不应以余额快照确认任何交易。缺少回显时不使用本地值补齐。
func (c *Client) VerifyBalanceResponse(body []byte, key string, expected BalanceRequest) (*BalanceResult, error) {
	if err := expected.Validate(); err != nil {
		return nil, err
	}
	raw, m, err := c.authenticatedPayload(body, key)
	if err != nil {
		return nil, err
	}
	var r BalanceResult
	if json.Unmarshal(raw, &r) != nil {
		return nil, paywire.ErrMessage
	}
	kind := expected.AccountType
	if kind == "" {
		kind = "allAccount"
	}
	if r.MerchantId != c.MerchantID || r.PartnerId != "" && r.PartnerId != c.PartnerID || r.Status != "SUCCESS" ||
		m["requestId"] != nil && (r.RequestId == "" || r.RequestId != expected.RequestId) ||
		m["accountType"] != nil && r.AccountType != kind || m["queryStatus"] != nil || m["snapshotBalance"] != nil || !balanceOnly(m) ||
		!balanceTime(r.DateTime) || len(r.AccountList) != 1 {
		return nil, ErrIdentity
	}
	v := r.AccountList[0]
	if v.Currency != expected.Currency || !balanceAmount.MatchString(v.Balance.String()) || !balanceAmount.MatchString(v.AvailableBalance.String()) || !balanceAmount.MatchString(v.TransitFund.String()) {
		return nil, ErrIdentity
	}
	var rows []map[string]json.RawMessage
	if json.Unmarshal(m["accountList"], &rows) != nil || len(rows) != 1 || !validWireNames(rows[0]) {
		return nil, paywire.ErrMessage
	}
	return &r, nil
}

// QueryAccountSnapshot 查询早于请求日期的日终余额。固定传入账户类型，要求响应逐项回显。
func (c *Client) QueryAccountSnapshot(ctx context.Context, request AccountSnapshotRequest) (*AccountSnapshot, error) {
	if !c.configured() || request.Validate() != nil {
		return nil, ErrInput
	}
	if request.QueryAccountType == "" {
		request.QueryAccountType = "allAccount"
	}
	data := struct {
		MerchantId string `json:"merchantId"`
		PartnerId  string `json:"partnerId,omitempty"`
		AccountSnapshotRequest
	}{c.MerchantID, c.PartnerID, request}
	req, err := c.buildEnvelope(ctx, AccountSnapshotQuery, "", data)
	if err != nil {
		return nil, err
	}
	b, key, err := c.sendEnvelope(req)
	if err != nil {
		return nil, err
	}
	raw, m, err := c.authenticatedPayload(b, key)
	if err != nil {
		return nil, err
	}
	var r AccountSnapshot
	if json.Unmarshal(raw, &r) != nil {
		return nil, paywire.ErrMessage
	}
	if r.MerchantId != c.MerchantID || r.PartnerId != c.PartnerID || r.QueryStatus != "SUCCESS" || m["status"] != nil || m["requestId"] != nil ||
		m["accountList"] != nil || !balanceOnly(m) || r.SnapshotDate != request.SnapshotDate ||
		r.Currency != request.Currency || r.QueryAccountType != request.QueryAccountType || !balanceTime(r.ResponseTime) || !balanceAmount.MatchString(r.SnapshotBalance.String()) {
		return nil, ErrIdentity
	}
	return &r, nil
}

// QueryTransferBalance 查询原生可代付余额。字段表指定 availableTransferBalance，不能套用实时余额示例中的 accountList。
func (c *Client) QueryTransferBalance(ctx context.Context, requestID string) (*TransferBalance, error) {
	var r TransferBalance
	if err := c.orderRequest(ctx, TransferBalanceQuery, requestID, &r); err != nil {
		return nil, err
	}
	if r.Status != "SUCCESS" || !balanceTime(r.DateTime) || !balanceAmount.MatchString(r.AvailableTransferBalance.String()) {
		return nil, ErrIdentity
	}
	return &r, nil
}
