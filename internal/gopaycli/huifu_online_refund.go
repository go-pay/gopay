package gopaycli

import (
	"context"
	"net/http"

	"github.com/go-pay/gopay/huifu"
)

func prepareHuifuOnlineRefund(c *call) error {
	if err := c.huifuIdentity(); err != nil {
		return err
	}
	a := c.args
	refund := huifu.OnlineOrder{HuifuID: c.merchant, ReqDate: a["request-date"], ReqSeqID: a["request-no"], HFSeqID: a["transaction"], Amount: a["amount"]}
	if refund.Validate() != nil || !validID(refund.ReqSeqID, 128) || refund.HFSeqID != "" && !validID(refund.HFSeqID, 128) {
		return invalid("invalid refund reference or amount")
	}
	c.scope, c.Reference, c.Amount, c.Unit = "refund", refund.ReqSeqID, refund.Amount, "yuan"
	if c.kind == query {
		c.execute = func(ctx context.Context, h *http.Client) (evidence, error) {
			client, err := c.huifuClient(h)
			if err != nil {
				return evidence{}, err
			}
			r, err := client.V2OnlinePaymentRefundQueryDetail(ctx, refund)
			if err != nil {
				return evidence{}, err
			}
			return huifuOnlineRefundResult(r.DataString("trans_stat"), r.DataString("org_hf_seq_id")), nil
		}
		return nil
	}
	payment := huifu.OnlineOrder{HuifuID: c.merchant, ReqDate: a["payment-date"], ReqSeqID: a["order-no"], HFSeqID: a["payment-transaction"], Amount: a["original-amount"]}
	if payment.ValidateRefund(refund) != nil || !validID(payment.ReqSeqID, 128) || payment.HFSeqID != "" && !validID(payment.HFSeqID, 128) {
		return invalid("invalid original payment for refund")
	}
	if c.kind == verify {
		return c.huifuOnlineRefundNotice(payment, refund)
	}
	fields, err := c.textFields("terminal_device_data risk_check_data remark", "terminal_device_data", "risk_check_data")
	if err != nil {
		return err
	}
	req := huifu.OnlinePaymentRefundRequest{
		HuifuId: c.merchant, ReqDate: refund.ReqDate, ReqSeqId: refund.ReqSeqID, OrdAmt: refund.Amount,
		TerminalDeviceData: fields["terminal_device_data"], RiskCheckData: fields["risk_check_data"],
		ExtendInfos: map[string]any{"org_req_date": payment.ReqDate, "org_req_seq_id": payment.ReqSeqID},
	}
	for k, v := range map[string]string{"org_hf_seq_id": payment.HFSeqID, "notify_url": a["notify-url"], "remark": fields["remark"]} {
		if v != "" {
			req.ExtendInfos[k] = v
		}
	}
	if huifu.ValidateOnlinePaymentRefund(req) != nil {
		return invalid("invalid online refund request")
	}
	c.execute = func(ctx context.Context, h *http.Client) (evidence, error) {
		client, err := c.huifuClient(h)
		if err != nil {
			return evidence{}, err
		}
		r, err := client.OnlinePaymentRefund(ctx, req)
		if err != nil {
			return evidence{}, err
		}
		// 受理只记录本次退款。org_hf_seq_id 属于原支付。
		if r.Data["resp_code"] != "00000000" && r.Data["resp_code"] != "00000100" ||
			r.Data["trans_stat"] != nil && r.Data["trans_stat"] != "S" && r.Data["trans_stat"] != "P" {
			return evidence{}, huifu.ErrIdentity
		}
		return evidence{Outcome: "accepted", Status: r.DataString("trans_stat"), ReturnCode: r.DataString("resp_code")}, nil
	}
	return nil
}

func (c *call) huifuOnlineRefundNotice(payment, refund huifu.OnlineOrder) error {
	if len(c.body) == 0 || c.args["format"] != "" && c.args["format"] != "json" && c.args["format"] != "form" {
		return invalid("expected a JSON or form notification")
	}
	c.execute = func(_ context.Context, h *http.Client) (evidence, error) {
		cfg, err := c.huifuConfig(h)
		if err != nil {
			return evidence{}, err
		}
		verifier, err := huifu.NewVerifier(cfg)
		if err != nil {
			return evidence{}, err
		}
		parse := verifier.VerifyCallback
		if c.args["format"] == "form" {
			parse = verifier.VerifyFormCallback
		}
		n, err := parse(c.body)
		if err != nil {
			return evidence{}, err
		}
		if err := n.CheckOnlineRefund(payment, refund); err != nil {
			return evidence{}, err
		}
		return huifuOnlineRefundResult(n.DataString("trans_stat"), n.DataString("hf_seq_id")), nil
	}
	return nil
}

// 查询和通知均已在 GoPay 内完成签名及原单核对。
func huifuOnlineRefundResult(status, tx string) evidence {
	ev := evidence{Status: status, Transaction: tx, ReturnCode: "00000000"}
	switch status {
	case "S":
		ev.Outcome = "succeeded"
	case "P":
		ev.Outcome = "pending"
	case "F":
		ev.Outcome = "failed"
	}
	return ev
}
