package gopaycli

import (
	"context"
	"net/http"
)

func prepareYeeBalance(c *call) error {
	c.host, c.merchant = "openapi.yeepay.com", c.args["merchant-no"]
	parent := c.args["parent-merchant-no"]
	if !validID(c.merchant, 32) || parent != "" && !validID(parent, 32) {
		return invalid("invalid account merchant")
	}
	if err := c.yeeAppKey(); err != nil {
		return err
	}
	var book string
	switch c.name {
	case "yeepay account-balance-query":
		c.Product = "FUND_ACCOUNT"
	case "yeepay all-balances-query":
		c.Product = "accounts"
	case "yeepay account-book-query":
		fields, err := c.textFields("ypAccountBookNo")
		if err != nil || !validID(fields["ypAccountBookNo"], 32) {
			return invalid("provide one YOP account book number")
		}
		c.Product, book = "account-book", fields["ypAccountBookNo"]
	default:
		return invalid("unsupported YOP balance query")
	}
	c.execute = func(ctx context.Context, h *http.Client) (evidence, error) {
		client, err := c.yeeClient(h)
		if err != nil {
			return evidence{}, err
		}
		ev := evidence{Outcome: "observed", ReturnCode: "UA00000"}
		switch c.name {
		case "yeepay account-balance-query":
			r, err := client.QueryAccountBalance(ctx)
			if err != nil {
				return evidence{}, err
			}
			ev.Balance = &balanceEvidence{Type: c.Product, Amount: r.Balance.String(), Status: r.AccountStatus}
		case "yeepay all-balances-query":
			r, err := client.QueryAccountBalances(ctx)
			if err != nil {
				return evidence{}, err
			}
			if r.TotalAccountBalance != "" {
				ev.Balance = &balanceEvidence{Total: r.TotalAccountBalance.String()}
			}
			for _, row := range r.AccountInfoList {
				ev.Accounts = append(ev.Accounts, balanceEvidence{Type: row.AccountType, Status: row.AccountStatus, Amount: row.Balance.String()})
			}
		case "yeepay account-book-query":
			r, err := client.QueryAccountBookBalance(ctx, book)
			if err != nil {
				return evidence{}, err
			}
			ev.ReturnCode = "AM00000"
			ev.Balance = &balanceEvidence{Type: r.AccountBookType, Available: r.Balance.String(), Frozen: r.FreezeBalance.String(), Unit: "yuan"}
		}
		return ev, nil
	}
	return nil
}
