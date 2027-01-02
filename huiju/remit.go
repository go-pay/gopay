package huiju

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
)

const (
	MethodRemit      = "pay.singlePay"
	MethodRemitQuery = "pay.singlePayQuery"
	remitPath        = "/remit"
)

// RemitRequest uses the net amount in yuan. The account and name are sealed
// by the configured key service. Review is explicitly required.
type RemitRequest struct {
	ProductCode, FirstProductCode                                     string
	OrderNo, Amount                                                   string
	AccountNo                                                         string `json:"-"`
	Name                                                              string `json:"-"`
	AccountType, Branch, Description, Use, CallbackURL, TradeMerchant string
}

type RemitResult struct {
	OrderNo       string     `json:"merchant_order_no"`
	Status        FlexString `json:"status"`
	PlatformNo    string     `json:"platform_serial_no"`
	Amount        FlexString `json:"paid_amount"`
	Fee           FlexString `json:"fee"`
	CompletedAt   string     `json:"complete_time"`
	TradeMerchant string     `json:"trade_merchant_no"`
	ErrorCode     string     `json:"err_code"`
	// ResponseSHA256 is the digest of the authenticated wire response, not a payment status.
	ResponseSHA256 string `json:"-"`
}

// RemitError preserves the signed acceptance codes without exposing a bank message.
type RemitError struct {
	ResponseCode, BusinessCode string
	ResponseSHA256             string `json:"-"`
	// HasData distinguishes a rejection with no transaction details from an
	// error carrying an order or other evidence that requires reconciliation.
	HasData bool `json:"-"`
}

func remitDigest(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func newRemitError(r *FastpayResp) *RemitError {
	return &RemitError{
		ResponseCode: r.RespCode, BusinessCode: r.BizCode,
		ResponseSHA256: remitDigest(r.Raw), HasData: len(r.Data) != 0,
	}
}

func (e *RemitError) Error() string { return "joinpay: remit request not confirmed" }

// ValidateRemit validates one V2 remit instruction without signing or sending
// a request. It is intended for offline tools and CI checks.
func ValidateRemit(request RemitRequest) error { return request.validate() }

func (r RemitRequest) validate() error {
	if !aggregateOrder.MatchString(r.OrderNo) || len(r.OrderNo) > 30 || !validFastpayAmount(r.Amount) ||
		!validRemitProduct(r.ProductCode, r.FirstProductCode) || !validFastpayText(r.TradeMerchant, 15, false) {
		return ErrInput
	}
	if r.AccountType != "201" && r.AccountType != "204" || !validFastpayText(r.Branch, 15, r.AccountType == "204") ||
		!validFastpayText(r.AccountNo, 0, true) || !validFastpayText(r.Name, 0, true) || !validFastpayText(r.Description, 30, true) || !validRemitUse(r.Use) {
		return ErrInput
	}
	if r.CallbackURL != "" {
		u, err := url.Parse(r.CallbackURL)
		if err != nil || !validOrderURL(r.CallbackURL) || len(r.CallbackURL) > 140 || u.RawQuery != "" {
			return ErrInput
		}
	}
	return nil
}

// SubmitRemit sends one V2 instruction. Status 201 acknowledges receipt only.
func (c *FastpayClient) SubmitRemit(ctx context.Context, x RemitRequest) (*RemitResult, error) {
	if err := x.validate(); err != nil {
		return nil, err
	}
	data := map[string]any{"merchant_order_no": x.OrderNo, "product_code": remitProduct(x.ProductCode), "receiver_account_type": x.AccountType,
		"paid_amount": x.Amount, "is_checked": "201", "paid_desc": x.Description, "paid_use": x.Use}
	putIf(data, "trade_merchant_no", x.TradeMerchant)
	putIf(data, "callback_url", x.CallbackURL)
	putIf(data, "first_product_code", x.FirstProductCode)
	putIf(data, "receiver_bank_channel_no", x.Branch)
	r, err := c.protected(ctx, remitPath, MethodRemit, "2.0", data, map[string]string{"receiver_name": x.Name, "receiver_account_no": x.AccountNo})
	if err != nil {
		return nil, err
	}
	return c.remitResult(ctx, r, MethodRemit, x)
}

// QueryRemit compares terminal receipts against the frozen instruction. It
// sends only the original merchant order number to the provider.
func (c *FastpayClient) QueryRemit(ctx context.Context, x RemitRequest) (*RemitResult, error) {
	if err := x.validate(); err != nil {
		return nil, err
	}
	data := map[string]any{"merchant_order_no": x.OrderNo}
	r, err := c.DoRequestContext(ctx, remitPath, MethodRemitQuery, "2.0", data, "")
	if err != nil {
		return nil, err
	}
	return c.remitResult(ctx, r, MethodRemitQuery, x)
}

// VerifyRemitNotify checks the notification against a stored instruction.
// An incoming ID may only be used as a lookup hint until this check succeeds.
func (c *FastpayClient) VerifyRemitNotify(ctx context.Context, raw []byte, x RemitRequest) (*RemitResult, error) {
	if err := x.validate(); err != nil {
		return nil, err
	}
	r, err := c.verified(ctx, raw)
	if err != nil {
		return nil, err
	}
	return c.remitResult(ctx, r, "", x)
}

func (c *FastpayClient) remitResult(ctx context.Context, r *FastpayResp, op string, x RemitRequest) (*RemitResult, error) {
	if ctx == nil || r == nil {
		return nil, ErrInput
	}
	var envelope map[string]json.RawMessage
	if json.Unmarshal([]byte(r.Raw), &envelope) != nil || envelope["version"] != nil && rawJSONToString(envelope["version"]) != "2.0" {
		return nil, ErrIdentity
	}
	if op == "" {
		if envelope["resp_code"] != nil || r.Method != "" && r.Method != MethodRemit {
			return nil, ErrIdentity
		}
	} else if r.Method != "" && r.Method != op {
		return nil, ErrIdentity
	}
	if r.BizCode != "JS000000" || op != "" && !r.AcceptOK() {
		return nil, newRemitError(r)
	}
	for k := range r.Data {
		if k != strings.ToLower(k) {
			return nil, ErrIdentity
		}
	}
	var out RemitResult
	if json.Unmarshal([]byte(r.DataRaw), &out) != nil || out.OrderNo != x.OrderNo || r.Data["merchant_order_no"] != x.OrderNo {
		return nil, ErrIdentity
	}
	if out.TradeMerchant != "" && out.TradeMerchant != x.TradeMerchant {
		return nil, ErrIdentity
	}
	if unresolvedRemit(out.ErrorCode) {
		return nil, errors.New("joinpay: unresolved remit result")
	}
	out.ResponseSHA256 = remitDigest(r.Raw)
	if op == MethodRemit || out.Status == "214" {
		if op == MethodRemit {
			if out.Status != "201" && out.Status != "204" || out.Status == "201" && out.ErrorCode != "" {
				return nil, ErrIdentity
			}
		} else if op != MethodRemitQuery {
			return nil, ErrIdentity
		}
		// 受理和未受理结果不应携带交易终态、金额或收款信息。
		for _, field := range []string{"platform_serial_no", "paid_amount", "receiver_account_no", "receiver_name", "fee", "complete_time"} {
			if _, ok := r.Data[field]; ok {
				return nil, ErrIdentity
			}
		}
		return &out, nil
	}

	terminal := false
	switch out.Status {
	case "204", "205", "208":
		terminal = true
	case "201", "202", "203", "210", "211", "212", "213":
		if op != MethodRemitQuery {
			return nil, ErrIdentity
		}
	default:
		return nil, ErrIdentity
	}
	if out.TradeMerchant != x.TradeMerchant || !validFastpayText(out.PlatformNo, 30, true) || out.Status == "205" && out.ErrorCode != "" ||
		!validCompleteTime(out.CompletedAt, terminal) {
		return nil, ErrIdentity
	}
	actual, err := batchAmount(out.Amount, 10)
	if err != nil || actual <= 0 || aggregateCents(out.Amount.String()) != aggregateCents(x.Amount) {
		return nil, ErrIdentity
	}
	if _, err := batchAmount(out.Fee, 10); err != nil {
		return nil, ErrIdentity
	}
	sensitive, err := c.DecryptFields(ctx, []byte(r.Raw), "receiver_account_no", "receiver_name")
	if err != nil || !hmac.Equal([]byte(x.AccountNo), []byte(sensitive["receiver_account_no"])) || !hmac.Equal([]byte(x.Name), []byte(sensitive["receiver_name"])) {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, ErrIdentity
	}
	return &out, nil
}
