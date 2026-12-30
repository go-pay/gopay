package gopaycli

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/go-pay/gopay"
	"github.com/go-pay/gopay/huifu"
)

func prepareHuifuFrontpay(c *call) error {
	if err := c.huifuIdentity(); err != nil {
		return err
	}
	if len(c.body) == 0 || c.args["launch-file"] == "" {
		return invalid("quickpay frontpay requires a private request file and --launch-file")
	}
	fields, err := c.textFields("huifu_id req_date req_seq_id trans_amt order_type notify_url extend_pay_data terminal_device_data risk_check_data", "extend_pay_data", "terminal_device_data", "risk_check_data")
	if err != nil {
		return err
	}
	if fields["huifu_id"] != c.merchant || !date(fields["req_date"]) || !validID(fields["req_seq_id"], 128) || !validYuan(fields["trans_amt"]) ||
		!sameYuan(fields["trans_amt"], c.args["amount"]) ||
		fields["order_type"] != "P" && fields["order_type"] != "R" || !httpsURL(fields["notify_url"]) {
		return invalid("invalid Huifu quickpay frontpay identity or amount")
	}
	for _, key := range []string{"extend_pay_data", "terminal_device_data", "risk_check_data"} {
		if fields[key] == "" {
			return invalid("missing Huifu quickpay frontpay extension")
		}
	}
	bm := make(gopay.BodyMap, len(fields))
	for key, value := range fields {
		if key == "extend_pay_data" || key == "terminal_device_data" || key == "risk_check_data" {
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
		response, err := client.Execute(ctx, huifu.QuickpayFrontpayPath, bm)
		if err != nil {
			return evidence{}, err
		}
		return c.huifuEvidence(huifu.QuickpayFrontpayPath, response.Data)
	}
	return nil
}
