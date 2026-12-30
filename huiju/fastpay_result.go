package huiju

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/go-pay/gopay/internal/paywire"
)

// FastpayError 保存通过平台验签的受理码与业务码。异常文本不含网关原文。
type FastpayError struct {
	ResponseCode string
	BusinessCode string
}

func (e *FastpayError) Error() string { return "joinpay: fastpay request not confirmed" }

// ValidateFastpayQuery 按 V1.6 §4.10 核对查询定位键与原支付时间。
func ValidateFastpayQuery(r FastpayQueryReq) error {
	if r.OrderNo == "" && r.JpOrderNo == "" || r.OrderNo != "" && !validFastpayOrder(r.OrderNo, 32) ||
		!validFastpayText(r.JpOrderNo, 0, false) || !fastpayTime(r.OrgReqTime) {
		return ErrInput
	}
	return nil
}

func validFastpayOrder(s string, limit int) bool {
	return len(s) <= limit && aggregateOrder.MatchString(s)
}

func fastpayTime(v string) bool {
	t, err := time.Parse(TimeLayout, v)
	return err == nil && t.Year() > 0 && t.Format(TimeLayout) == v
}

// ValidateFastpayRefund 原交易金额只用于本地校验，不能把退款金额当作支付金额。
func ValidateFastpayRefund(req FastpayRefundReq, originalAmount string) error {
	if !validFastpayAmount(originalAmount) || !validFastpayAmount(req.RefundAmount) ||
		!validFastpayOrder(req.RefundOrderNo, 30) || !validFastpayOrder(req.OrgOrderNo, 50) ||
		!fastpayTime(req.OrgReqTime) || !validOrderURL(req.CallbackURL) || !validFastpayText(req.RefundReason, 60, false) ||
		!fastpayFunds(req.FundsAccount) {
		return ErrInput
	}
	a, b := aggregateCents(req.RefundAmount), aggregateCents(originalAmount)
	if len(a) > len(b) || len(a) == len(b) && a > b {
		return ErrInput
	}
	return nil
}

func fastpayFunds(v string) bool { return v == "" || v == "SETTLED" || v == "ADVANCE" }

func fastpayResult(r *FastpayResp, version, field string, dst any) error {
	if r == nil {
		return ErrInput
	}
	if !r.AcceptOK() || r.BizCode != "JS000000" {
		return &FastpayError{r.RespCode, r.BizCode}
	}
	var envelope map[string]json.RawMessage
	if json.Unmarshal([]byte(r.Raw), &envelope) != nil {
		return paywire.ErrMessage
	}
	if v := envelope["version"]; v != nil && rawJSONToString(v) != version {
		return ErrIdentity
	}
	return decodeFastpayData(r, field, dst)
}

func decodeFastpayData(r *FastpayResp, field string, dst any) error {
	if r.Data[field] == nil {
		return ErrIdentity
	}
	for k := range r.Data {
		if k != strings.ToLower(k) {
			return ErrIdentity
		}
		switch k {
		case "order_status", "refund_status", "status", "batch_status":
			if k != field {
				return ErrIdentity
			}
		}
	}
	if json.Unmarshal([]byte(r.DataRaw), dst) != nil {
		return paywire.ErrMessage
	}
	return nil
}

// QueryFastpayDetail 主动查证快捷支付。金额单位元，商户订单与汇聚流水同时提供时都要匹配。
func (c *FastpayClient) QueryFastpayDetail(ctx context.Context, req FastpayQueryReq, amount string) (*FastpayPayment, error) {
	if ctx == nil || !validFastpayAmount(amount) {
		return nil, ErrInput
	}
	r, err := c.WithContext(ctx).Query(req)
	if err != nil {
		return nil, err
	}
	var p FastpayPayment
	if err := fastpayResult(r, "1.1", "order_status", &p); err != nil {
		return nil, err
	}
	if !p.valid(true) || p.ProductType != "" || p.OrgReqTime != req.OrgReqTime || !p.Matches(req.OrderNo, req.JpOrderNo, amount) {
		return nil, ErrIdentity
	}
	return &p, nil
}

func (p *FastpayPayment) valid(query bool) bool {
	if !validFastpayOrder(p.OrderNo, 32) || !validFastpayText(p.PlatformNo, 0, true) ||
		!validFastpayText(p.TradeMerchant, 15, false) || !validFastpayValue(p.Amount) ||
		(p.PaidAt != "" && !fastpayTime(p.PaidAt)) {
		return false
	}
	switch p.Status {
	case "P1000":
		return p.PaidAt != "" && (p.ErrorCode == "" || p.ErrorCode == "0") && validFastpayText(p.BankNo, 0, true)
	case "P2000", "P4000", "P5000", "P6000":
		return p.PaidAt == ""
	case "P3000":
		return query && p.PaidAt == ""
	}
	return false
}

// Matches 比对保存的原支付定位键和原金额，至少需要一个定位键。
func (p *FastpayPayment) Matches(orderNo, platformNo, amount string) bool {
	return p != nil && (orderNo != "" || platformNo != "") && (orderNo == "" || p.OrderNo == orderNo) &&
		(platformNo == "" || p.PlatformNo == platformNo) && validFastpayAmount(amount) && aggregateCents(p.Amount.String()) == aggregateCents(amount)
}

// SubmitFastpayRefund 提交退款并核对本次退款号与金额，不自动重试。
func (c *FastpayClient) SubmitFastpayRefund(ctx context.Context, req FastpayRefundReq, originalAmount string) (*FastpayRefund, error) {
	return c.submitRefund(ctx, MethodFastpayRefund, req, originalAmount)
}

func (c *FastpayClient) submitRefund(ctx context.Context, method string, req FastpayRefundReq, originalAmount string) (*FastpayRefund, error) {
	if ctx == nil {
		return nil, ErrInput
	}
	if err := ValidateFastpayRefund(req, originalAmount); err != nil {
		return nil, err
	}
	r, err := c.WithContext(ctx).refund(method, req)
	if err != nil {
		return nil, err
	}
	var out FastpayRefund
	if err := fastpayResult(r, "1.0", "refund_status", &out); err != nil {
		return nil, err
	}
	if !out.valid(true) || !out.Matches(req.RefundOrderNo, "", req.RefundAmount) || out.FundsAccount != "" && req.FundsAccount != "" && out.FundsAccount != req.FundsAccount {
		return nil, ErrIdentity
	}
	return &out, nil
}

// QueryFastpayRefundDetail 用原商户退款号查证退款，核对已保存金额。
func (c *FastpayClient) QueryFastpayRefundDetail(ctx context.Context, refundNo, amount string) (*FastpayRefund, error) {
	if ctx == nil || !validFastpayOrder(refundNo, 32) || !validFastpayAmount(amount) {
		return nil, ErrInput
	}
	r, err := c.WithContext(ctx).QueryFastpayRefund(refundNo)
	if err != nil {
		return nil, err
	}
	var out FastpayRefund
	if err := fastpayResult(r, "1.0", "refund_status", &out); err != nil {
		return nil, err
	}
	if !out.valid(true) || !out.Matches(refundNo, "", amount) {
		return nil, ErrIdentity
	}
	if out.Status != "102" && (out.CompleteTime == "" || !validFastpayText(out.RefundWay, 0, true)) {
		return nil, ErrIdentity
	}
	return &out, nil
}

func (r *FastpayRefund) valid(allowCreated bool) bool {
	if !validFastpayOrder(r.RefundNo, 32) || !validFastpayText(r.Serial, 0, true) || !validFastpayValue(r.Amount) ||
		!fastpayFunds(r.FundsAccount) || r.CompleteTime != "" && !fastpayTime(r.CompleteTime) {
		return false
	}
	switch r.Status {
	case "100":
		return r.ErrorCode == "" || r.ErrorCode == "0"
	case "101":
		return true
	case "102":
		return allowCreated && r.CompleteTime == ""
	}
	return false
}

// Matches 比对原退款号、退款金额和可选的平台退款流水号。
func (r *FastpayRefund) Matches(refundNo, serial, amount string) bool {
	return r != nil && r.RefundNo == refundNo && validFastpayOrder(refundNo, 32) && (serial == "" || r.Serial == serial) &&
		validFastpayAmount(amount) && aggregateCents(r.Amount.String()) == aggregateCents(amount)
}
