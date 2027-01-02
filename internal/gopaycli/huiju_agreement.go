package gopaycli

import (
	"context"
	"net/http"

	"github.com/go-pay/gopay/huiju"
)

func agreementCommands() []command {
	const auth = "merchant-no order-no sign-type" + keyFlags
	return []command{
		{"huiju agreement-gw-sign", submit, "申请银行网关签约，敏感跳转资料只写入私有文件", auth + " request-file model return-url notify-url launch-file", prepareAgreement},
		{"huiju agreement-query", query, "按原订单和操作类型查询签约或解约", auth + " operation transaction receipt-file", prepareAgreement},
		{"huiju agreement-notify", verify, "核对网关签约通知和申请流水", auth + " transaction request-file receipt-file", prepareAgreement},
		{"huiju agreement-unsign", submit, "按签约号或银行卡号申请解约", auth + " request-time request-file", prepareAgreement},
	}
}

func prepareAgreement(c *call) error {
	if err := c.fastpayIdentity(); err != nil {
		return err
	}
	a := c.args
	c.Reference, c.Product, c.scope = a["order-no"], "sign", "agreement"
	if !validOrder(c.Reference, 32) {
		return invalid("invalid agreement order")
	}
	var gateway huiju.AgreementGwSignReq
	var unbind huiju.AgreementUnSignReq
	op := "01"
	switch c.name {
	case "huiju agreement-gw-sign":
		fields, err := c.textFields("payer_name id_type id_no bank_card_type bank_code")
		if err != nil {
			return err
		}
		if a["launch-file"] == "" {
			return invalid("private launch file required")
		}
		gateway = huiju.AgreementGwSignReq{OrderNo: c.Reference, PayerName: fields["payer_name"], IDType: fields["id_type"], IDNo: fields["id_no"], BankCardType: fields["bank_card_type"], BankCode: fields["bank_code"], Model: a["model"], ReturnURL: a["return-url"], CallbackURL: a["notify-url"]}
		if err := huiju.ValidateAgreementGwSign(gateway); err != nil {
			return err
		}
	case "huiju agreement-query":
		switch a["operation"] {
		case "sign":
		case "unsign":
			if a["receipt-file"] != "" {
				return invalid("an unbind operation cannot issue an agreement credential")
			}
			op, c.Product = "02", "unsign"
		default:
			return invalid("choose operation sign or unsign")
		}
	case "huiju agreement-notify":
		if a["transaction"] == "" || len(c.body) == 0 {
			return invalid("original platform transaction and raw notification required")
		}
	case "huiju agreement-unsign":
		fields, err := c.agreementCredential()
		if err != nil {
			return err
		}
		c.Product = "unsign"
		unbind = huiju.AgreementUnSignReq{OrderNo: c.Reference, ReqTime: a["request-time"], SignNo: fields["sign_no"], BankCardNo: fields["bank_card_no"]}
		if err := huiju.ValidateAgreementUnSign(unbind); err != nil {
			return err
		}
	default:
		return invalid("unknown agreement action")
	}
	c.execute = func(ctx context.Context, h *http.Client) (evidence, error) {
		client, err := c.fastpayClient(h)
		if err != nil {
			return evidence{}, err
		}
		client = client.WithContext(ctx)
		var result *huiju.FastpayAgreement
		switch c.name {
		case "huiju agreement-gw-sign":
			r, err := client.AgreementGwSign(gateway)
			if err != nil {
				return evidence{}, err
			}
			if !r.AcceptOK() || r.BizCode != "JS000000" {
				return evidence{}, huiju.ErrIdentity
			}
			launch := map[string]string{}
			if gateway.Model == "POST" {
				params, _ := r.Data["post_params"].(map[string]any)
				launch["url"], _ = params["url"].(string)
				launch["epccGwMsg"], _ = params["epccGwMsg"].(string)
			} else {
				launch["redirect_url"], _ = r.Data["redirect_url"].(string)
			}
			platform, _ := r.Data["jp_order_no"].(string)
			return evidence{Outcome: "accepted", Transaction: platform, ReturnCode: r.BizCode, launch: launch}, nil
		case "huiju agreement-unsign":
			r, err := client.AgreementUnSign(unbind)
			if err != nil {
				return evidence{}, err
			}
			return fastpayReceipt(r)
		case "huiju agreement-notify":
			result, err = client.VerifyAgreementNotifyDetail(ctx, c.body, c.Reference, a["transaction"])
		case "huiju agreement-query":
			result, err = client.QueryAgreementDetail(ctx, c.Reference, op)
		}
		if err != nil {
			return evidence{}, err
		}
		if result == nil || !matches(a["transaction"], result.PlatformNo) {
			return evidence{}, huiju.ErrIdentity
		}
		ev := evidence{Status: result.Status, Transaction: result.PlatformNo}
		switch result.Status {
		case "01":
			ev.Outcome = "pending"
		case "02":
			ev.Outcome = "succeeded"
			if op == "01" && result.SignNo != "" {
				ev.receipt = c.agreementReceipt(result.PlatformNo, result.SignNo)
			}
		case "03":
			ev.Outcome = "failed"
		}
		return ev, nil
	}
	return nil
}

func (c *call) agreementReceipt(platform, sign string) map[string]string {
	return map[string]string{"mch_no": c.merchant, "mch_order_no": c.Reference, "jp_order_no": platform, "sign_no": sign}
}

// 从同商户的独立凭据，或受控输入中读取签约号或卡号。不得覆盖本次交易身份。
func (c *call) agreementCredential() (map[string]string, error) {
	fields, err := c.textFields("mch_no mch_order_no jp_order_no sign_no bank_card_no")
	if err != nil {
		return nil, err
	}
	if fields["mch_no"] != "" || fields["mch_order_no"] != "" || fields["jp_order_no"] != "" {
		if fields["mch_no"] != c.merchant || !validOrder(fields["mch_order_no"], 32) || !validID(fields["jp_order_no"], 128) || fields["sign_no"] == "" || fields["bank_card_no"] != "" {
			return nil, invalid("invalid stored agreement")
		}
	}
	return fields, nil
}

func fastpayReceipt(r *huiju.FastpayResp) (evidence, error) {
	if !r.AcceptOK() || r.BizCode != "JS000000" {
		return evidence{}, huiju.ErrIdentity
	}
	status, _ := r.Data["order_status"].(string)
	tx, _ := r.Data["jp_order_no"].(string)
	ev := fastpayStatus(status, tx, r.BizCode)
	if ev.Outcome == "succeeded" || ev.Outcome == "pending" {
		ev.Outcome = "accepted"
	} else if ev.Outcome == "closed" {
		ev.Outcome = "cancelled"
	}
	return ev, nil
}
