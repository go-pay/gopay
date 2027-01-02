package yeepay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-pay/gopay"
	"github.com/go-pay/gopay/internal/paywire"
)

const (
	aggregatePath = "/rest/v1.0/aggpay/pre-pay"
	orderPath     = "/rest/v1.0/trade/order"
	yjzfRoot      = "/rest/v1.0/frontcashier/yjzf/"
)

var orderIDPattern = regexp.MustCompile(`^[a-zA-Z0-9_]{1,64}$`)
var ErrInput = errors.New("yeepay: invalid product parameters")

// Order is shared by cashier, aggregate and direct orders. Additional product
// parameters cannot replace identity, callback or original amount.
type Order struct {
	OrderID, Amount, GoodsName, NotifyURL string
	Extra                                 map[string]string
}

func callbackURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.Fragment == "" && len(raw) <= 256
}

// ValidateCashierOrder 离线校验收银台统一下单参数。
func ValidateCashierOrder(r Order) error { return r.validate(cashierPath) }

// ValidateAggregatePrepay 离线校验聚合预支付参数。
func ValidateAggregatePrepay(r Order) error { return r.validate(aggregatePath) }

// ValidateTradeOrder 离线校验单笔交易下单，不会发起支付。
func ValidateTradeOrder(r Order) error { return r.validate(orderPath) }

func (r Order) validate(path string) error {
	if !orderIDPattern.MatchString(r.OrderID) || !validAmount(r.Amount) || !utf8.ValidString(r.GoodsName) || strings.TrimSpace(r.GoodsName) == "" || utf8.RuneCountInString(r.GoodsName) > 85 || path != orderPath && r.NotifyURL == "" || r.NotifyURL != "" && !callbackURL(r.NotifyURL) {
		return ErrInput
	}
	seen := make(map[string]bool, len(r.Extra))
	for k, v := range r.Extra {
		switch strings.ToLower(k) {
		case "orderid", "orderamount", "goodsname", "notifyurl", "merchantno", "parentmerchantno":
			return ErrInput
		}
		key := strings.ToLower(k)
		if seen[key] || !tokenID.MatchString(k) || !utf8.ValidString(v) {
			return ErrInput
		}
		seen[key] = true
	}
	if err := validateOrderExtra(path, r.Extra); err != nil {
		return err
	}
	if err := validateOrderFunds(r); err != nil {
		return err
	}
	if path == orderPath && (len(r.Amount) < 4 || len(r.Amount) > 12 || r.Amount[len(r.Amount)-3] != '.') {
		return ErrInput
	}
	if path == aggregatePath {
		return validateAggregateOrder(r)
	}
	return nil
}

func (c *Client) order(ctx context.Context, path string, r Order) (json.RawMessage, error) {
	data, err := c.orderParams(path, r)
	if err != nil {
		return nil, err
	}
	return c.PostFormContext(ctx, path, data)
}

func (c *Client) orderParams(path string, r Order) (map[string]string, error) {
	if c == nil {
		return nil, ErrConfig
	}
	if err := r.validate(path); err != nil {
		return nil, err
	}
	if len(c.MerchantNo) > 11 || len(c.ParentMerchantNo) > 11 {
		return nil, ErrInput
	}
	data := map[string]string{"orderId": r.OrderID, "orderAmount": r.Amount, "goodsName": r.GoodsName, "notifyUrl": r.NotifyURL, "merchantNo": c.MerchantNo, "parentMerchantNo": c.ParentMerchantNo}
	maps.Copy(data, r.Extra)
	if path == aggregatePath && data["openId"] != "" {
		data["userId"] = data["openId"]
		delete(data, "openId")
	}
	return data, nil
}

// CashierOrder creates a hosted payment. A cashier URL alone does not prove payment.
// The cashier endpoint may return a valid HTTPS acknowledgement without
// X-Yop-Sign. Use QueryOrderVerifiedContext for the payment result.
func (c *Client) CashierOrder(ctx context.Context, r Order) (json.RawMessage, error) {
	evidence, err := c.CashierOrderContext(ctx, r)
	if err != nil {
		return nil, err
	}
	return evidence.Result, nil
}

// CashierOrderContext creates a hosted payment and returns the response trust
// boundary. A missing response signature is accepted only when the request was
// sent through the official authenticated YOP HTTPS endpoint. Any signature
// that is present is still verified strictly. The returned result is an
// acknowledgement and launch material, never proof of payment.
func (c *Client) CashierOrderContext(ctx context.Context, r Order) (RequestEvidence, error) {
	data, err := c.orderParams(cashierPath, r)
	if err != nil {
		return RequestEvidence{}, err
	}
	evidence, err := c.RequestContext(ctx, http.MethodPost, cashierPath, data, false)
	if err != nil {
		return RequestEvidence{}, err
	}
	if err := validateCashierEvidence(evidence); err != nil {
		return RequestEvidence{}, err
	}
	if _, err := c.checkResult(cashierPath, data, evidence.Result); err != nil {
		return RequestEvidence{}, err
	}
	return evidence, nil
}

func validateCashierEvidence(evidence RequestEvidence) error {
	if !evidence.ResponseSigned && !evidence.RequestAuthenticated {
		return fmt.Errorf("%w: cashier response requires authenticated HTTPS", paywire.ErrEndpoint)
	}
	return nil
}

// AggregatePrepay 以当前商户的渠道、支付方式和终端信息预下单。按产品检查场景与用户标识。
func (c *Client) AggregatePrepay(ctx context.Context, r Order) (json.RawMessage, error) {
	return c.order(ctx, aggregatePath, r)
}

// TradeOrder creates a direct order for subsequent YJZF operations.
func (c *Client) TradeOrder(ctx context.Context, r Order) (json.RawMessage, error) {
	return c.order(ctx, orderPath, r)
}

func (c *Client) yjzf(ctx context.Context, action string, p map[string]string, required ...string) (json.RawMessage, error) {
	if strings.TrimSpace(p["token"]) == "" || strings.TrimSpace(p["version"]) == "" {
		return nil, gopay.MissParamErr
	}
	for _, name := range required {
		if strings.TrimSpace(p[name]) == "" {
			return nil, gopay.MissParamErr
		}
	}
	if action == "firstpayrequest" || action == "bindpayrequest" {
		if net.ParseIP(p["userIp"]) == nil {
			return nil, ErrInput
		}
	}
	return c.PostFormContext(ctx, yjzfRoot+action, maps.Clone(p))
}

// FirstPay and BindPay are alternative instructions for the same trade token.
func (c *Client) FirstPay(ctx context.Context, p map[string]string) (json.RawMessage, error) {
	return c.yjzf(ctx, "firstpayrequest", p, "cardNo", "owner", "idNo", "phoneNo", "userNo", "userType")
}
func (c *Client) BindPay(ctx context.Context, p map[string]string) (json.RawMessage, error) {
	return c.yjzf(ctx, "bindpayrequest", p, "bindId", "userNo", "userType")
}
func (c *Client) SendSMS(ctx context.Context, p map[string]string) (json.RawMessage, error) {
	return c.yjzf(ctx, "sendsms", p, "recordId")
}
func (c *Client) ConfirmPayment(ctx context.Context, p map[string]string) (json.RawMessage, error) {
	return c.yjzf(ctx, "paymentconfirm", p, "recordId")
}

// validateOrderExtra 对已使用的可选参数执行产品级检查，不替商户重新计算到期时间。
func validateOrderExtra(path string, params map[string]string) error {
	if v := params["expiredTime"]; v != "" {
		parsed, err := time.Parse(time.DateTime, v)
		if err != nil || parsed.Format(time.DateTime) != v {
			return ErrInput
		}
	}
	if path != cashierPath && path != orderPath {
		return nil
	}
	if utf8.RuneCountInString(params["memo"]) > 85 || utf8.RuneCountInString(params["limitPayType"]) > 256 {
		return ErrInput
	}
	if v := params["payerInfo"]; v != "" && (utf8.RuneCountInString(v) > 1024 || paywire.Object([]byte(v), 4096) != nil) {
		return ErrInput
	}
	if v := params["csNotifyUrl"]; v != "" && !callbackURL(v) {
		return ErrInput
	}
	return nil
}

// checkOrderResult 校验各产品的调起凭证。跨产品成功码或不完整的响应不能用于调起。
func checkOrderResult(route string, input map[string]string, raw json.RawMessage) error {
	var r struct {
		OrderID, UniqueOrderNo, Token, CashierURL, PrePayTn, RecordID string
		OrderAmount                                                   json.RawMessage
	}
	if json.Unmarshal(raw, &r) != nil {
		return paywire.ErrMessage
	}
	if input["orderAmount"] != "" && !matchesAmountEcho(r.OrderAmount, input["orderAmount"]) {
		return ErrIdentity
	}
	switch route {
	case cashierPath:
		u, err := url.Parse(r.CashierURL)
		base, baseErr := url.Parse(CashierSiteBaseURL)
		if err != nil || baseErr != nil || !cashierOrigin(base, u) || u.Path == "" || strings.TrimSpace(r.UniqueOrderNo) == "" {
			return paywire.ErrMessage
		}
	case aggregatePath:
		if strings.TrimSpace(r.UniqueOrderNo) == "" || strings.TrimSpace(r.PrePayTn) == "" {
			return paywire.ErrMessage
		}
	case orderPath:
		if r.OrderID == "" || r.OrderID != input["orderId"] || strings.TrimSpace(r.UniqueOrderNo) == "" || strings.TrimSpace(r.Token) == "" || len(r.OrderAmount) == 0 {
			return ErrIdentity
		}
	case yjzfRoot + "firstpayrequest", yjzfRoot + "bindpayrequest":
		if strings.TrimSpace(r.RecordID) == "" {
			return paywire.ErrMessage
		}
	case yjzfRoot + "sendsms", yjzfRoot + "paymentconfirm":
		if r.RecordID != "" && r.RecordID != input["recordId"] {
			return ErrIdentity
		}
	}
	return nil
}

// matchesAmountEcho 区分没有金额字段的受理应答和显式回传的空值。
func matchesAmountEcho(raw json.RawMessage, expected string) bool {
	if len(raw) == 0 {
		return true
	}
	var amount json.Number
	return json.Unmarshal(raw, &amount) == nil && sameAmount(amount.String(), expected)
}

// sameAmount 只比较正的十进制元金额，不改变签名原文或使用浮点数。
func sameAmount(a, b string) bool {
	if !validAmount(a) || !validAmount(b) {
		return false
	}
	return yuanCents(a) == yuanCents(b)
}
