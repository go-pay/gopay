package gopaycli

import (
	"context"
	"net/http"

	"github.com/go-pay/gopay/huiju"
)

func prepareNetbankForm(c *call) error {
	if err := c.fastpayIdentity(); err != nil {
		return err
	}
	a := c.args
	if a["sign-type"] == "3" || a["launch-file"] == "" {
		return invalid("netbank needs sign-type 2 and a new launch file")
	}
	c.scope, c.Reference, c.Amount, c.Unit, c.Product = "payment", a["order-no"], a["amount"], "yuan", a["pay-way-code"]
	req := huiju.NetbankPrePayReq{OrderNo: c.Reference, ReqTime: a["request-time"], Amount: c.Amount, PayWayCode: c.Product,
		CallbackURL: a["notify-url"], OrderDesc: a["product-name"], PageURL: a["page-url"], CallbackParam: a["callback-param"]}
	if err := huiju.ValidateNetbankPrePay(req); err != nil {
		return err
	}
	c.issueFile = func(ctx context.Context, h *http.Client) (any, error) {
		client, err := c.fastpayClient(h)
		if err != nil {
			return nil, err
		}
		v, err := client.WithContext(ctx).NetbankPrePayParams(req)
		if err != nil {
			return nil, err
		}
		return struct {
			GatewayURL string            `json:"gatewayUrl"`
			Params     map[string]string `json:"params"`
		}{v.GatewayURL, v.Params}, nil
	}
	return nil
}
