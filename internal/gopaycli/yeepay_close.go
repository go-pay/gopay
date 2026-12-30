package gopaycli

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/go-pay/gopay/yeepay"
)

// 商户订单号是本地防重复和响应比对的依据。指定 transaction 后只把平台单号作为网关定位键。
func prepareYeeClose(c *call) error {
	a := c.args
	c.host = "openapi.yeepay.com"
	c.merchant, c.Reference, c.scope = a["merchant-no"], a["order-no"], "close"
	parent := a["parent-merchant-no"]
	if c.name == "yeepay combined-close" {
		c.merchant = parent
	}
	if !validID(c.merchant, 11) || parent != "" && !validID(parent, 11) || !validOrder(c.Reference, 64) {
		return invalid("invalid YOP closing merchant or order")
	}
	if err := c.yeeAppKey(); err != nil {
		return err
	}
	id, tx := c.Reference, a["transaction"]
	if tx != "" {
		id = ""
		c.related = append(c.related, reference{"close-transaction", tx})
	}
	switch c.name {
	case "yeepay aggregate-close":
		c.Product = a["channel"]
		if c.Product != "WECHAT" && c.Product != "ALIPAY" {
			return invalid("aggregate close requires WECHAT or ALIPAY, excluding direct B2B")
		}
		if err := yeepay.ValidateAggregateClose(id, tx); err != nil {
			return err
		}
	case "yeepay combined-close", "yeepay trade-close":
		if err := yeepay.ValidateTradeClose(id, tx); err != nil {
			return invalid("trade close needs a locator of at most 32 characters, use a verified transaction for long order IDs")
		}
	default:
		return invalid("unknown close operation")
	}
	c.execute = func(ctx context.Context, h *http.Client) (evidence, error) {
		client, err := c.yeeClient(h)
		if err != nil {
			return evidence{}, err
		}
		var raw json.RawMessage
		switch c.name {
		case "yeepay trade-close":
			raw, err = client.CloseTrade(ctx, id, tx)
		case "yeepay combined-close":
			raw, err = client.CloseCombinedTrade(ctx, id, tx)
		case "yeepay aggregate-close":
			if tx != "" {
				raw, err = client.CloseAggregateByUniqueOrderNo(ctx, tx)
			} else {
				raw, err = client.CloseAggregate(ctx, id)
			}
		}
		if err != nil {
			return evidence{}, err
		}
		var receipt struct{ Code, OrderID, UniqueOrderNo string }
		// 官方返回表未强制订单号。CLI 不将缺少可核对订单号的回包标记为已确认。
		if json.Unmarshal(raw, &receipt) != nil || receipt.OrderID != c.Reference {
			return evidence{}, yeepay.ErrIdentity
		}
		return evidence{Outcome: "accepted", ReturnCode: receipt.Code, Transaction: receipt.UniqueOrderNo}, nil
	}
	return nil
}
