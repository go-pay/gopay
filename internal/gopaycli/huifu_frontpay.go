package gopaycli

import (
	"context"
	"net/http"

	"github.com/go-pay/gopay/huifu"
)

func prepareHuifuFrontpay(c *call) error {
	if err := c.huifuIdentity(); err != nil {
		return err
	}
	if len(c.body) == 0 || c.args["launch-file"] == "" {
		return invalid("quickpay frontpay requires a private request file and --launch-file")
	}
	fields, err := c.textFields("huifu_id req_date req_seq_id trans_amt order_type request_type notify_url time_expire front_url goods_desc extend_pay_data terminal_device_data risk_check_data", "extend_pay_data", "terminal_device_data", "risk_check_data")
	if err != nil {
		return err
	}
	req := huifu.QuickpayFrontpayRequest{
		HuifuId: fields["huifu_id"], ReqDate: fields["req_date"], ReqSeqId: fields["req_seq_id"], TransAmt: fields["trans_amt"],
		NotifyUrl: fields["notify_url"], ExtendPayData: fields["extend_pay_data"],
		TerminalDeviceData: fields["terminal_device_data"], RiskCheckData: fields["risk_check_data"],
		ExtendInfos: map[string]any{"order_type": fields["order_type"]},
	}
	for _, key := range []string{"request_type", "time_expire", "goods_desc", "front_url"} {
		if value, ok := fields[key]; ok {
			req.ExtendInfos[key] = value
		}
	}
	if req.HuifuId != c.merchant || !validID(req.ReqSeqId, 64) || !sameYuan(req.TransAmt, c.args["amount"]) || huifu.ValidateQuickpayFrontpay(req) != nil {
		return invalid("invalid Huifu quickpay frontpay request")
	}
	c.scope, c.Reference, c.Amount, c.Unit = "payment", fields["req_seq_id"], c.args["amount"], "yuan"
	c.execute = func(ctx context.Context, h *http.Client) (evidence, error) {
		cfg, err := c.huifuConfig(h)
		if err != nil {
			return evidence{}, err
		}
		client, err := huifu.NewClient(cfg)
		if err != nil {
			return evidence{}, err
		}
		response, err := client.QuickpayFrontpay(ctx, req)
		if err != nil {
			return evidence{}, err
		}
		link, err := response.QuickpayFormURL(req)
		if err != nil {
			return evidence{}, err
		}
		return evidence{Transaction: response.DataString("hf_seq_id"), Status: response.DataString("trans_stat"),
			ReturnCode: response.DataString("resp_code"), Outcome: "accepted", launch: map[string]string{"form_url": link}}, nil
	}
	return nil
}
