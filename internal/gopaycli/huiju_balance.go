package gopaycli

import (
	"context"
	"net/http"
	"strconv"

	"github.com/go-pay/gopay/huiju"
)

func (c *call) legacyMerchant() error {
	a := c.args
	c.host, c.merchant = "www.joinpay.com", a["merchant-no"]
	if !validID(c.merchant, 15) || a["sign-type"] != "" && a["sign-type"] != "MD5" {
		return invalid("expected a JoinPay merchant and the MD5 profile")
	}
	return nil
}

func (c *call) legacyClient(h *http.Client) (*huiju.JoinClient, error) {
	key, err := readKey(c.args["api-key-file"], "GOPAY_HUIJU_API_KEY")
	if err != nil {
		return nil, err
	}
	client, err := huiju.NewClient(c.merchant, key, true)
	if err != nil {
		return nil, err
	}
	client.SetHTTPClient(h)
	return client, nil
}

func prepareHuijuBalance(c *call) error {
	if err := c.legacyMerchant(); err != nil {
		return err
	}
	switch c.name {
	case "huiju account-balance-query":
		c.Product = "settlement"
	case "huiju advance-balance-query":
		c.Product = "advance"
	default:
		return invalid("unsupported JoinPay balance query")
	}
	c.execute = func(ctx context.Context, h *http.Client) (evidence, error) {
		client, err := c.legacyClient(h)
		if err != nil {
			return evidence{}, err
		}
		balance := &balanceEvidence{Currency: "CNY"}
		var code int
		if c.Product == "settlement" {
			v, err := client.QueryAccountBalance(ctx)
			if err != nil {
				return evidence{}, err
			}
			code = v.StatusCode
			balance.Available, balance.Frozen = v.UseAbleSettAmount, v.AvailableSettAmountFrozen
		} else {
			v, err := client.QueryAdvanceBalance(ctx)
			if err != nil {
				return evidence{}, err
			}
			code = v.StatusCode
			balance.Available, balance.Frozen = v.UseAbleAdvanceAmount, v.AdvanceFrozenAmount
			balance.Current, balance.Used = v.CurrentAdvanceAmount, v.UsedAdvanceAmount
		}
		return evidence{Outcome: "observed", ReturnCode: strconv.Itoa(code), Balance: balance}, nil
	}
	return nil
}
