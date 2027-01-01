package gopaycli

import (
	"context"
	"encoding/base64"
	"net/http"

	"github.com/go-pay/gopay/huiju"
)

func smsCommands() []command {
	const auth = "merchant-no order-no trade-merchant-no sign-type request-file" + keyFlags
	const start = auth + " request-time face-file"
	const pay = start + " amount product-name notify-url callback-param ip-num ip-mode"
	const confirm = auth + " sms-file transaction"
	return []command{
		{"huiju agreement-sign-sms", submit, "申请签约短信，签约校验金额可不传", start + " amount receipt-file", prepareSMS},
		{"huiju agreement-sms-sign", submit, "复验签约短信回执后确认签约", confirm + " receipt-file", prepareSMSConfirmation},
		{"huiju agreement-pay", submit, "使用现有协议申请无短支付，随后查证原单", pay, prepareSMS},
		{"huiju agreement-pay-sms", submit, "按协议申请支付短信，保存原始签名回执", pay + " receipt-file", prepareSMS},
		{"huiju agreement-sms-pay", submit, "复验协议支付短信回执后确认扣款", confirm + " amount request-time", prepareSMSConfirmation},
		{"huiju direct-pay-sms", submit, "直接支付短信申请，仅支持签名类型 2", pay + " receipt-file", prepareSMS},
		{"huiju direct-sms-pay", submit, "复验直接支付短信回执后确认扣款", confirm + " amount request-time", prepareSMSConfirmation},
	}
}

func (c *call) smsIdentity() error {
	if err := c.fastpayIdentity(); err != nil {
		return err
	}
	a := c.args
	c.Reference = a["order-no"]
	if !validOrder(c.Reference, 32) {
		return invalid("invalid original order")
	}
	if (c.name == "huiju direct-pay-sms" || c.name == "huiju direct-sms-pay") && a["sign-type"] == "3" {
		return invalid("direct payment requires sign-type 2")
	}
	if c.name != "huiju agreement-sms-sign" && (c.name != "huiju agreement-sign-sms" || a["amount"] != "") {
		if !validYuan(a["amount"]) || len(a["amount"]) > 13 {
			return invalid("invalid amount in yuan")
		}
		c.Amount, c.Unit = a["amount"], "yuan"
	}
	return nil
}

func (c *call) faceCredential() (string, error) {
	raw := c.attachments["face-file"]
	if len(raw) == 0 {
		return "", nil
	}
	item := call{body: raw}
	v, err := item.textFields("mch_no mch_order_no face_trx_no")
	if err != nil || v["mch_no"] != c.merchant || !validOrder(v["mch_order_no"], 50) || !validID(v["face_trx_no"], 50) {
		return "", invalid("expected a verified face receipt for this merchant")
	}
	return v["face_trx_no"], nil
}

func prepareSMS(c *call) error {
	if err := c.smsIdentity(); err != nil {
		return err
	}
	a := c.args
	face, err := c.faceCredential()
	if err != nil {
		return err
	}
	if c.name != "huiju agreement-pay" && a["receipt-file"] == "" {
		return invalid("provide a new file for the original SMS receipt")
	}
	var sign huiju.AgreementSignSmsReq
	var direct huiju.DirectPaySmsReq
	var agreement huiju.AgreementPayReq
	c.scope = "fastpay-sms"
	switch c.name {
	case "huiju agreement-sign-sms", "huiju direct-pay-sms":
		keys := "payer_name id_type id_no mobile_no bank_card_no expire_date cvv"
		if c.name == "huiju agreement-sign-sms" {
			keys += " sign_way"
		}
		fields, err := c.textFields(keys)
		if err != nil {
			return err
		}
		sign = huiju.AgreementSignSmsReq{
			MchNoTrade: a["trade-merchant-no"], OrderNo: c.Reference, ReqTime: a["request-time"], Amount: c.Amount,
			PayerName: fields["payer_name"], IDType: fields["id_type"], IDNo: fields["id_no"], BankCardNo: fields["bank_card_no"],
			MobileNo: fields["mobile_no"], ExpireDate: fields["expire_date"], CVV: fields["cvv"], SignWay: fields["sign_way"], FaceTrxNo: face,
		}
		if c.name == "huiju agreement-sign-sms" {
			c.scope, c.Product = "agreement", huiju.MethodAgreementSignSms
			if err := huiju.ValidateAgreementSignSms(sign); err != nil {
				return err
			}
		} else {
			c.Product = huiju.MethodDirectPaySms
			direct = huiju.DirectPaySmsReq{
				MchNoTrade: sign.MchNoTrade, OrderNo: sign.OrderNo, ReqTime: sign.ReqTime, Amount: sign.Amount, FaceTrxNo: face,
				PayerName: sign.PayerName, IDType: sign.IDType, IDNo: sign.IDNo, BankCardNo: sign.BankCardNo, MobileNo: sign.MobileNo,
				ExpireDate: sign.ExpireDate, CVV: sign.CVV, OrderDesc: a["product-name"], CallbackURL: a["notify-url"],
				CallbackParam: a["callback-param"], IPNum: a["ip-num"], IPMode: a["ip-mode"],
			}
			if err := huiju.ValidateDirectPaySms(direct); err != nil {
				return err
			}
		}
	case "huiju agreement-pay", "huiju agreement-pay-sms":
		fields, err := c.agreementCredential()
		if err != nil {
			return err
		}
		agreement = huiju.AgreementPayReq{
			MchNoTrade: a["trade-merchant-no"], OrderNo: c.Reference, Amount: c.Amount, ReqTime: a["request-time"],
			OrderDesc: a["product-name"], CallbackURL: a["notify-url"], CallbackParam: a["callback-param"],
			SignNo: fields["sign_no"], BankCardNo: fields["bank_card_no"], FaceTrxNo: face, IPNum: a["ip-num"], IPMode: a["ip-mode"],
		}
		if err := huiju.ValidateAgreementPay(agreement); err != nil {
			return err
		}
		c.Product = huiju.MethodAgreementPaySms
		if c.name == "huiju agreement-pay" {
			c.scope, c.Product = "payment", huiju.MethodAgreementPay
		}
	default:
		return invalid("unsupported SMS operation")
	}
	c.execute = func(ctx context.Context, h *http.Client) (evidence, error) {
		client, err := c.fastpayClient(h)
		if err != nil {
			return evidence{}, err
		}
		client = client.WithContext(ctx)
		var r *huiju.FastpayResp
		switch c.Product {
		case huiju.MethodAgreementSignSms:
			r, err = client.AgreementSignSms(sign)
		case huiju.MethodDirectPaySms:
			r, err = client.DirectPaySms(direct)
		case huiju.MethodAgreementPaySms:
			r, err = client.AgreementPaySms(agreement)
		case huiju.MethodAgreementPay:
			r, err = client.AgreementPay(agreement)
		}
		if err != nil {
			return evidence{}, err
		}
		if c.Product == huiju.MethodAgreementPay {
			return fastpayReceipt(r)
		}
		if r.BizCode == huiju.FaceRequiredCode && r.RespCode != "UNKNOWN" {
			return evidence{Outcome: "verification_required", ReturnCode: r.BizCode, FaceContinuation: c.paymentSMS() && a["face-file"] == "" && r.Data["mch_order_no"] == c.Reference}, nil
		}
		ev, err := fastpayReceipt(r)
		if err != nil || ev.Status != "P1000" {
			return ev, err
		}
		exp := huiju.FastpaySMSReceipt{Method: c.Product, OrderNo: c.Reference, TradeMerchant: a["trade-merchant-no"], PlatformNo: ev.Transaction}
		if c.Product != huiju.MethodAgreementSignSms {
			exp.Amount = c.Amount
		}
		if err := client.VerifySMSReceipt(ctx, []byte(r.Raw), exp); err != nil {
			return evidence{}, err
		}
		ev.receipt = map[string]string{"method": c.Product, "mch_no": c.merchant, "mch_order_no": c.Reference, "mch_req_time": a["request-time"], "jp_order_no": ev.Transaction, "response_base64": base64.StdEncoding.EncodeToString([]byte(r.Raw))}
		if exp.TradeMerchant != "" {
			ev.receipt["mch_no_trade"] = exp.TradeMerchant
		}
		if exp.Amount != "" {
			ev.receipt["order_amount"] = exp.Amount
		}
		return ev, nil
	}
	return nil
}

// 确认接口只发送原始标识和用户验证码。回执的原始响应在本机复验，不作为确认表单字段。
func prepareSMSConfirmation(c *call) error {
	if err := c.smsIdentity(); err != nil {
		return err
	}
	a := c.args
	c.scope = "payment"
	switch c.name {
	case "huiju agreement-sms-sign":
		c.Product, c.scope = huiju.MethodAgreementSignSms, "agreement-confirm"
	case "huiju agreement-sms-pay":
		c.Product = huiju.MethodAgreementPaySms
	case "huiju direct-sms-pay":
		c.Product = huiju.MethodDirectPaySms
	default:
		return invalid("unsupported SMS confirmation")
	}
	fields, err := c.textFields("sms_code")
	if err != nil {
		return err
	}
	proof := call{body: c.attachments["sms-file"]}
	receipt, err := proof.textFields("method mch_no mch_order_no mch_no_trade order_amount mch_req_time jp_order_no response_base64")
	if err != nil || receipt["method"] != c.Product || receipt["mch_no"] != c.merchant || receipt["mch_order_no"] != c.Reference ||
		receipt["mch_no_trade"] != a["trade-merchant-no"] || receipt["order_amount"] != c.Amount ||
		!validID(receipt["jp_order_no"], 128) || !matches(a["transaction"], receipt["jp_order_no"]) {
		return invalid("original SMS receipt does not match this instruction")
	}
	if c.Product != huiju.MethodAgreementSignSms && receipt["mch_req_time"] != a["request-time"] {
		return invalid("original SMS request time mismatch")
	}
	raw, err := base64.StdEncoding.Strict().DecodeString(receipt["response_base64"])
	if err != nil || len(raw) == 0 {
		return invalid("invalid SMS response")
	}
	check := huiju.FastpaySMSReceipt{Method: c.Product, OrderNo: c.Reference, TradeMerchant: a["trade-merchant-no"], PlatformNo: receipt["jp_order_no"], Amount: c.Amount}
	confirm := huiju.DirectSmsPayReq{MchNoTrade: check.TradeMerchant, OrderNo: c.Reference, ReqTime: receipt["mch_req_time"], SmsCode: fields["sms_code"]}
	if err := huiju.ValidateSmsPay(confirm); err != nil {
		return err
	}
	c.execute = func(ctx context.Context, h *http.Client) (evidence, error) {
		client, err := c.fastpayClient(h)
		if err != nil {
			return evidence{}, err
		}
		if err := client.VerifySMSReceipt(ctx, raw, check); err != nil {
			return evidence{}, err
		}
		client = client.WithContext(ctx)
		var r *huiju.FastpayResp
		switch c.Product {
		case huiju.MethodAgreementSignSms:
			r, err = client.AgreementSmsSignFor(ctx, c.Reference, confirm.SmsCode, confirm.MchNoTrade)
		case huiju.MethodDirectPaySms:
			r, err = client.DirectSmsPay(confirm)
		case huiju.MethodAgreementPaySms:
			r, err = client.AgreementSmsPay(confirm.MchNoTrade, c.Reference, confirm.ReqTime, confirm.SmsCode)
		}
		if err != nil {
			return evidence{}, err
		}
		return c.confirmationReceipt(r, check.PlatformNo)
	}
	return nil
}

// Only a successful agreement confirmation can issue a reusable agreement.
func (c *call) confirmationReceipt(r *huiju.FastpayResp, platform string) (evidence, error) {
	ev, err := fastpayReceipt(r)
	if err != nil || ev.Transaction != platform || platform == "" {
		return evidence{}, huiju.ErrIdentity
	}
	if c.Product == huiju.MethodAgreementSignSms && ev.Status == "P1000" {
		sign, _ := r.Data["sign_no"].(string)
		if sign == "" {
			return evidence{}, huiju.ErrIdentity
		}
		ev.receipt = c.agreementReceipt(ev.Transaction, sign)
	}
	return ev, nil
}
