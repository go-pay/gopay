package huiju

import (
	"context"
	"encoding/json"
)

// QueryAgreementDetail 对照 V1.6 §4.4 核实签约或解约的申请号及操作类型。
// operation 取 01 代表签约，02 代表解约。status 使用另一套枚举。
func (c *FastpayClient) QueryAgreementDetail(ctx context.Context, orderNo, operation string) (*FastpayAgreement, error) {
	if ctx == nil || !validFastpayOrder(orderNo, 32) || operation != "01" && operation != "02" {
		return nil, ErrInput
	}
	r, err := c.WithContext(ctx).AgreementQuerySign(orderNo)
	if err != nil {
		return nil, err
	}
	var a FastpayAgreement
	if err := fastpayResult(r, "1.0", "status", &a); err != nil {
		return nil, err
	}
	if a.Operation != operation || a.OrderNo != orderNo || !a.valid(true) {
		return nil, ErrIdentity
	}
	return &a, nil
}

// VerifyAgreementNotifyDetail 校验网关签约通知，绑定发起签约时保存的两种订单号。
func (c *FastpayClient) VerifyAgreementNotifyDetail(ctx context.Context, raw []byte, orderNo, platformNo string) (*FastpayAgreement, error) {
	if !validFastpayOrder(orderNo, 32) || !validFastpayText(platformNo, 0, true) {
		return nil, ErrInput
	}
	a, err := c.VerifyAgreementNotify(ctx, raw)
	if err != nil {
		return nil, err
	}
	if a.OrderNo != orderNo || a.PlatformNo != platformNo {
		return nil, ErrIdentity
	}
	return a, nil
}

func (a *FastpayAgreement) valid(query bool) bool {
	if a == nil || !validFastpayOrder(a.OrderNo, 32) || !validFastpayText(a.PlatformNo, 0, true) ||
		!fastpayTime(a.CreatedAt) || a.FinishedAt != "" && (!fastpayTime(a.FinishedAt) || a.FinishedAt < a.CreatedAt) ||
		a.BankCardType != "" && a.BankCardType != "1" && a.BankCardType != "2" || !validFastpayText(a.BankCode, 10, false) ||
		!validFastpayText(a.SignNo, 0, false) {
		return false
	}
	if query {
		if a.Operation != "01" && a.Operation != "02" {
			return false
		}
	} else if a.Operation != "" && a.Operation != "01" {
		return false
	}
	switch a.Status {
	case "01":
		return query && a.FinishedAt == "" && a.SignNo == ""
	case "02":
		return true
	case "03":
		return a.SignNo == ""
	}
	return false
}

// 校验已受理的分步响应。短信、签约、支付确认及解约各自的成功不能互相代用。
func validateFastpayReceipt(method string, biz map[string]any, r *FastpayResp) error {
	switch method {
	case MethodAgreementGwSign, MethodAgreementQrySign, MethodAgreementSignSms, MethodAgreementSmsSign, MethodAgreementPay, MethodAgreementPaySms, MethodAgreementSmsPay, MethodAgreementUnSign, MethodDirectPaySms, MethodDirectSmsPay:
	default:
		return nil
	}
	order, _ := r.Data["mch_order_no"].(string)
	platform, _ := r.Data["jp_order_no"].(string)
	if !validFastpayOrder(order, 32) || order != biz["mch_order_no"] || !validFastpayText(platform, 0, true) {
		return ErrIdentity
	}
	if method == MethodAgreementGwSign {
		return checkGatewaySign(biz, r.Data)
	}
	if method == MethodAgreementQrySign {
		var a FastpayAgreement
		if err := decodeFastpayData(r, "status", &a); err != nil {
			return err
		}
		if !a.valid(true) {
			return ErrIdentity
		}
		return nil
	}
	var p FastpayPayment
	if err := decodeFastpayData(r, "order_status", &p); err != nil {
		return err
	}
	switch p.Status {
	case "P1000":
		if p.ErrorCode != "" && p.ErrorCode != "0" {
			return ErrIdentity
		}
	case "P2000", "P3000", "P4000", "P5000", "P6000":
	default:
		return ErrIdentity
	}
	if p.ProductType != "" {
		return ErrIdentity
	}
	if merchant, _ := biz["mch_no_trade"].(string); merchant != "" && p.TradeMerchant != merchant {
		return ErrIdentity
	}
	if method != MethodAgreementSmsSign && r.Data["sign_no"] != nil {
		return ErrIdentity
	}
	if method == MethodAgreementSmsSign && p.Status == "P1000" {
		id, _ := r.Data["sign_no"].(string)
		if !validFastpayText(id, 0, true) {
			return ErrIdentity
		}
	}
	switch method {
	case MethodDirectPaySms, MethodAgreementPaySms, MethodAgreementPay:
		desc, _ := biz["order_desc"].(string)
		callback, _ := biz["callback_param"].(string)
		if !validFastpayValue(p.Amount) || desc != p.OrderDesc || callback != p.CallbackParam {
			return ErrIdentity
		}
	}
	return nil
}

func checkGatewaySign(biz, data map[string]any) error {
	for _, k := range []string{"order_status", "refund_status", "status", "sign_no"} {
		if _, ok := data[k]; ok {
			return ErrIdentity
		}
	}
	redirect, _ := data["redirect_url"].(string)
	if biz["model"] == "POST" {
		params, ok := data["post_params"].(map[string]any)
		target, _ := params["url"].(string)
		message, _ := params["epccGwMsg"].(string)
		if !ok || redirect != "" || !validFaceURL(target, false) || !validFastpayText(message, 0, true) {
			return ErrIdentity
		}
	} else if !validFaceURL(redirect, false) || data["post_params"] != nil {
		return ErrIdentity
	}
	return nil
}

// MarshalJSON 仅序列化签约状态，不将签约号放入普通日志或输出。
func (a FastpayAgreement) MarshalJSON() ([]byte, error) {
	type receipt FastpayAgreement
	a.SignNo = ""
	return json.Marshal(receipt(a))
}
