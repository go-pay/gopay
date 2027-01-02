package huifu

import (
	"context"
	"errors"
	"strings"

	"github.com/go-pay/gopay"
)

var errQuickbuckleRequest = errors.New("汇付快捷绑卡请求无效")

func quickbuckleIdentity(merchant, reqDate, reqSeqID string) error {
	if !tradeID(merchant, 32) || !validDate(reqDate) || !tradeID(reqSeqID, 128) {
		return errQuickbuckleRequest
	}
	return nil
}

func quickbuckleRequired(values ...string) bool {
	for _, value := range values {
		if !tradeID(value, 256) {
			return false
		}
	}
	return true
}

func quickbuckleURL(value string) bool {
	return value == "" || notifyURL(value, 512)
}

// ValidateOnekeyCardbindRequest validates a V2 one-key card binding request.
// It only checks request shape and identity. It does not expose or persist card
// data, and it does not prove that the merchant has enabled the product.
func ValidateOnekeyCardbindRequest(req OnekeyCardbindRequest) error {
	if err := quickbuckleIdentity(req.HuifuId, req.ReqDate, req.ReqSeqId); err != nil ||
		!quickbuckleRequired(req.OutCustId, req.BankId, req.CardName, req.CertId, req.CertType, req.CardMp, req.DcType) ||
		!quickbuckleURL(req.AsyncReturnUrl) {
		return errQuickbuckleRequest
	}
	return nil
}

// ValidateWithholdApplyRequest validates a V2 withholding card binding request.
func ValidateWithholdApplyRequest(req WithholdApplyRequest) error {
	if err := quickbuckleIdentity(req.HuifuId, req.ReqDate, req.ReqSeqId); err != nil ||
		!quickbuckleRequired(req.ReturnUrl, req.OutCustId, req.OrderId, req.OrderDate, req.CardId, req.CardName, req.CertType, req.CertId, req.CardMp, req.CertValidityType, req.CertBeginDate, req.DcType) ||
		!quickbuckleURL(req.ReturnUrl) || !validDate(req.OrderDate) || !validDate(req.CertBeginDate) {
		return errQuickbuckleRequest
	}
	return nil
}

// ValidateWithholdPageGetRequest validates a V2 withholding binding page request.
func ValidateWithholdPageGetRequest(req WithholdPageGetRequest) error {
	if err := quickbuckleIdentity(req.HuifuId, req.ReqDate, req.ReqSeqId); err != nil ||
		!quickbuckleRequired(req.OrderId) || !validDate(req.OrderDate) {
		return errQuickbuckleRequest
	}
	return nil
}

// ValidateWithholdQueryRequest validates a V2 withholding binding query.
func ValidateWithholdQueryRequest(req WithholdQueryRequest) error {
	if err := quickbuckleIdentity(req.HuifuId, req.ReqDate, req.ReqSeqId); err != nil ||
		!quickbuckleRequired(req.OutCustId, req.OrderId) || !validDate(req.OrderDate) {
		return errQuickbuckleRequest
	}
	return nil
}

// ValidateBindCardinfoQueryRequest validates the one-key card information query.
func ValidateBindCardinfoQueryRequest(req BindCardinfoQueryRequest) error {
	if err := quickbuckleIdentity(req.HuifuId, req.ReqDate, req.ReqSeqId); err != nil ||
		!quickbuckleRequired(req.ProductId, req.CardName, req.CertType, req.CertNo, req.CardMobile) ||
		!notifyURL(req.NotifyUrl, 512) {
		return errQuickbuckleRequest
	}
	return nil
}

// ValidateBankQueryRequest validates the V2 binding bank list query.
func ValidateBankQueryRequest(req BankQueryRequest) error {
	if err := quickbuckleIdentity(req.HuifuId, req.ReqDate, req.ReqSeqId); err != nil ||
		!quickbuckleRequired(req.BizType, req.DcType) {
		return errQuickbuckleRequest
	}
	return nil
}

// ValidateQuickbuckleUnbindRequest validates a V2 quickbuckle unbind request.
func ValidateQuickbuckleUnbindRequest(req QuickbuckleUnbindRequest) error {
	if err := quickbuckleIdentity(req.HuifuId, req.ReqDate, req.ReqSeqId); err != nil ||
		!quickbuckleRequired(req.OutCustId, req.TokenNo) {
		return errQuickbuckleRequest
	}
	return nil
}

// ValidateQuickbuckleQueryRequest validates a V2 quickbuckle binding query.
func ValidateQuickbuckleQueryRequest(req QuickbuckleQueryRequest) error {
	if err := quickbuckleIdentity(req.HuifuId, req.ReqDate, req.ReqSeqId); err != nil ||
		!quickbuckleRequired(req.OutCustId) {
		return errQuickbuckleRequest
	}
	return nil
}

// ValidateQuickbuckleApplyRequest validates the V3 quick binding application.
func ValidateQuickbuckleApplyRequest(req QuickbuckleApplyRequest) error {
	if err := quickbuckleIdentity(req.HuifuId, req.ReqDate, req.ReqSeqId); err != nil ||
		!quickbuckleRequired(req.OutCustId, req.CardNo, req.CardName, req.CertNo, req.CertValidityType, req.CertBeginDate, req.MobileNo) {
		return errQuickbuckleRequest
	}
	return nil
}

// ValidateQuickbuckleConfirmRequest validates the V3 quick binding confirmation.
func ValidateQuickbuckleConfirmRequest(req QuickbuckleConfirmRequest) error {
	if err := quickbuckleIdentity(req.HuifuId, req.ReqDate, req.ReqSeqId); err != nil ||
		!quickbuckleRequired(req.OrgReqSeqId, req.VerifyCode) || !validDate(req.OrgReqDate) {
		return errQuickbuckleRequest
	}
	return nil
}

// OnekeyCardbind starts the V2 one-key card binding flow.
func (c *Client) OnekeyCardbind(ctx context.Context, req OnekeyCardbindRequest) (*Response, error) {
	if err := ValidateOnekeyCardbindRequest(req); err != nil {
		return nil, err
	}
	return c.Execute(ctx, OnekeyCardbindPath, req)
}

// WithholdApply starts the V2 withholding card binding flow.
func (c *Client) WithholdApply(ctx context.Context, req WithholdApplyRequest) (*Response, error) {
	if err := ValidateWithholdApplyRequest(req); err != nil {
		return nil, err
	}
	return c.Execute(ctx, WithholdApplyPath, req)
}

// WithholdPageGet returns the signed V2 withholding binding page request.
func (c *Client) WithholdPageGet(ctx context.Context, req WithholdPageGetRequest) (*Response, error) {
	if err := ValidateWithholdPageGetRequest(req); err != nil {
		return nil, err
	}
	return c.Execute(ctx, WithholdPageGetPath, req)
}

// WithholdQuery queries a V2 withholding card binding order.
func (c *Client) WithholdQuery(ctx context.Context, req WithholdQueryRequest) (*Response, error) {
	if err := ValidateWithholdQueryRequest(req); err != nil {
		return nil, err
	}
	return c.Execute(ctx, WithholdQueryPath, req)
}

// BindCardinfoQuery queries a one-key card number by the documented identity fields.
func (c *Client) BindCardinfoQuery(ctx context.Context, req BindCardinfoQueryRequest) (*Response, error) {
	if err := ValidateBindCardinfoQueryRequest(req); err != nil {
		return nil, err
	}
	return c.Execute(ctx, BindCardinfoQueryPath, req)
}

// BankQuery queries the available binding banks for a business and card type.
func (c *Client) BankQuery(ctx context.Context, req BankQueryRequest) (*Response, error) {
	if err := ValidateBankQueryRequest(req); err != nil {
		return nil, err
	}
	return c.Execute(ctx, BankQueryPath, req)
}

// QuickbuckleUnbind removes a previously bound quick payment token.
func (c *Client) QuickbuckleUnbind(ctx context.Context, req QuickbuckleUnbindRequest) (*Response, error) {
	if err := ValidateQuickbuckleUnbindRequest(req); err != nil {
		return nil, err
	}
	return c.Execute(ctx, QuickbuckleUnbindPath, req)
}

// QuickbuckleQuery queries the binding records of a user.
func (c *Client) QuickbuckleQuery(ctx context.Context, req QuickbuckleQueryRequest) (*Response, error) {
	if err := ValidateQuickbuckleQueryRequest(req); err != nil {
		return nil, err
	}
	return c.Execute(ctx, QuickbuckleQueryPath, req)
}

// QuickbuckleApply starts the V3 quick binding flow.
func (c *Client) QuickbuckleApply(ctx context.Context, req QuickbuckleApplyRequest) (*Response, error) {
	if err := ValidateQuickbuckleApplyRequest(req); err != nil {
		return nil, err
	}
	return c.Execute(ctx, QuickbuckleApplyPath, req)
}

// QuickbuckleConfirm confirms the V3 quick binding flow with the user-provided code.
func (c *Client) QuickbuckleConfirm(ctx context.Context, req QuickbuckleConfirmRequest) (*Response, error) {
	if err := ValidateQuickbuckleConfirmRequest(req); err != nil {
		return nil, err
	}
	return c.Execute(ctx, QuickbuckleConfirmPath, req)
}

func quickbucklePath(path string) bool {
	switch path {
	case OnekeyCardbindPath, WithholdApplyPath, WithholdPageGetPath, WithholdQueryPath,
		BindCardinfoQueryPath, BankQueryPath, QuickbuckleUnbindPath, QuickbuckleQueryPath,
		QuickbuckleApplyPath, QuickbuckleConfirmPath:
		return true
	default:
		return false
	}
}

// ValidateQuickbuckleRequest validates the shared identity fields for a fixed
// quickbuckle route. Typed methods above provide stricter product checks.
// This helper is intended for JSON-driven tools that cannot import generated
// request structs. It never accepts a user-supplied path outside the known set.
func ValidateQuickbuckleRequest(path string, request gopay.BodyMap) error {
	if !quickbucklePath(path) || request == nil {
		return errQuickbuckleRequest
	}
	allowed := quickbuckleAllowedFields(path)
	for key, value := range request {
		if value == nil || !validField(key) || !allowed[key] || strings.EqualFold(key, "sign") || strings.EqualFold(key, "sys_id") ||
			strings.EqualFold(key, "extend_infos") {
			return errQuickbuckleRequest
		}
		if _, ok := value.(string); !ok {
			return errQuickbuckleRequest
		}
	}
	if !tradeID(request.GetString("huifu_id"), 32) || !validDate(request.GetString("req_date")) || !tradeID(request.GetString("req_seq_id"), 128) {
		return errQuickbuckleRequest
	}
	for _, key := range quickbuckleRequiredFields(path) {
		if !tradeID(request.GetString(key), 256) {
			return errQuickbuckleRequest
		}
	}
	for _, key := range []string{"order_date", "org_req_date", "cert_begin_date"} {
		if value := request.GetString(key); value != "" && !validDate(value) {
			return errQuickbuckleRequest
		}
	}
	for _, key := range []string{"return_url", "notify_url", "async_return_url"} {
		if value := request.GetString(key); value != "" && !quickbuckleURL(value) {
			return errQuickbuckleRequest
		}
	}
	return nil
}

func quickbuckleAllowedFields(path string) map[string]bool {
	fields := map[string]bool{"huifu_id": true, "req_date": true, "req_seq_id": true}
	for _, key := range quickbucklePathFields(path) {
		fields[key] = true
	}
	return fields
}

func quickbucklePathFields(path string) []string {
	switch path {
	case OnekeyCardbindPath:
		return []string{"out_cust_id", "bank_id", "card_name", "cert_id", "cert_type", "cert_end_date", "card_mp", "dc_type", "async_return_url", "trx_device_inf"}
	case WithholdApplyPath:
		return []string{"return_url", "out_cust_id", "order_id", "order_date", "card_id", "card_name", "cert_type", "cert_id", "card_mp", "cert_validity_type", "cert_begin_date", "dc_type"}
	case WithholdPageGetPath:
		return []string{"order_id", "order_date"}
	case WithholdQueryPath:
		return []string{"out_cust_id", "order_id", "order_date"}
	case BindCardinfoQueryPath:
		return []string{"product_id", "card_name", "cert_type", "cert_no", "card_mobile", "notify_url"}
	case BankQueryPath:
		return []string{"biz_type", "dc_type"}
	case QuickbuckleUnbindPath:
		return []string{"out_cust_id", "token_no"}
	case QuickbuckleQueryPath:
		return []string{"out_cust_id"}
	case QuickbuckleApplyPath:
		return []string{"out_cust_id", "card_no", "card_name", "cert_no", "cert_validity_type", "cert_begin_date", "cert_end_date", "mobile_no", "protocol_no"}
	case QuickbuckleConfirmPath:
		return []string{"org_req_seq_id", "org_req_date", "verify_code"}
	default:
		return nil
	}
}

func quickbuckleRequiredFields(path string) []string {
	switch path {
	case OnekeyCardbindPath:
		return []string{"out_cust_id", "bank_id", "card_name", "cert_id", "cert_type", "card_mp", "dc_type"}
	case WithholdApplyPath:
		return []string{"return_url", "out_cust_id", "order_id", "order_date", "card_id", "card_name", "cert_type", "cert_id", "card_mp", "cert_validity_type", "cert_begin_date", "dc_type"}
	case WithholdPageGetPath:
		return []string{"order_id", "order_date"}
	case WithholdQueryPath:
		return []string{"out_cust_id", "order_id", "order_date"}
	case BindCardinfoQueryPath:
		return []string{"product_id", "card_name", "cert_type", "cert_no", "card_mobile", "notify_url"}
	case BankQueryPath:
		return []string{"biz_type", "dc_type"}
	case QuickbuckleUnbindPath:
		return []string{"out_cust_id", "token_no"}
	case QuickbuckleQueryPath:
		return []string{"out_cust_id"}
	case QuickbuckleApplyPath:
		return []string{"out_cust_id", "card_no", "card_name", "cert_no", "cert_validity_type", "cert_begin_date", "mobile_no"}
	case QuickbuckleConfirmPath:
		return []string{"org_req_seq_id", "org_req_date", "verify_code"}
	default:
		return nil
	}
}
