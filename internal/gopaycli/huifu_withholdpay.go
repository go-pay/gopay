package gopaycli

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/go-pay/gopay"
	"github.com/go-pay/gopay/huifu"
)

func prepareHuifuWithholdPay(c *call) error {
	if err := c.huifuIdentity(); err != nil {
		return err
	}
	if len(c.body) == 0 {
		return invalid("a private JSON request file is required")
	}
	fields, err := c.textFields("huifu_id req_date req_seq_id user_huifu_id card_bind_id trans_amt goods_desc withhold_type notify_url extend_pay_data risk_check_data terminal_device_data", "extend_pay_data", "risk_check_data", "terminal_device_data")
	if err != nil {
		return err
	}
	if fields["huifu_id"] != c.merchant || !date(fields["req_date"]) || !validID(fields["req_seq_id"], 128) ||
		!validYuan(fields["trans_amt"]) || !sameYuan(fields["trans_amt"], c.args["amount"]) || !httpsURL(fields["notify_url"]) ||
		fields["user_huifu_id"] == "" || fields["card_bind_id"] == "" || fields["goods_desc"] == "" || fields["withhold_type"] == "" {
		return invalid("invalid Huifu withholding payment identity or amount")
	}
	bm := make(gopay.BodyMap, len(fields))
	for key, value := range fields {
		if key == "extend_pay_data" || key == "risk_check_data" || key == "terminal_device_data" {
			bm[key] = json.RawMessage(value)
		} else {
			bm[key] = value
		}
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
		response, err := client.Execute(ctx, huifu.WithholdPayPath, bm)
		if err != nil {
			return evidence{}, err
		}
		return c.huifuEvidence(huifu.WithholdPayPath, response.Data)
	}
	return nil
}
