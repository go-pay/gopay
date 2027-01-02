package gopaycli

import (
	"context"
	"net/http"
	"time"

	"github.com/go-pay/gopay/shouxinyi"
)

func prepareShouxinyiBalance(c *call) error {
	a := c.args
	c.host, c.merchant, c.Reference = "apis.5upay.com", a["merchant-id"], a["request-id"]
	if !validID(c.merchant, 9) || a["partner-id"] != "" && !validID(a["partner-id"], 9) {
		return invalid("invalid merchant or partner ID")
	}
	c.AccountType, c.Currency, c.SnapshotDate = a["account-type"], a["currency"], a["snapshot-date"]
	if c.Currency == "" {
		c.Currency = "CNY"
	}
	if c.AccountType == "" && c.name != "shouxinyi transfer-balance-query" {
		c.AccountType = "allAccount"
	}
	now := time.Now().In(time.FixedZone("CST", 8*3600)).Format(time.DateTime)
	current := shouxinyi.BalanceRequest{RequestId: c.Reference, Currency: c.Currency, AccountType: c.AccountType, DateTime: now}
	snapshot := shouxinyi.AccountSnapshotRequest{SnapshotDate: c.SnapshotDate, Currency: c.Currency, QueryAccountType: c.AccountType, RequestTime: now}
	switch c.name {
	case "shouxinyi balance-query":
		if err := current.Validate(); err != nil {
			return err
		}
	case "shouxinyi balance-snapshot":
		if err := snapshot.Validate(); err != nil {
			return err
		}
	case "shouxinyi transfer-balance-query":
		if !validID(c.Reference, 50) {
			return invalid("provide the transfer balance request ID")
		}
	default:
		return invalid("unsupported balance operation")
	}
	c.execute = func(ctx context.Context, h *http.Client) (evidence, error) {
		client, err := c.shouxinyiClient(h)
		if err != nil {
			return evidence{}, err
		}
		b := &balanceEvidence{Currency: c.Currency, Unit: "fen"}
		if c.Currency == "JPY" {
			b.Unit = "yen"
		}
		switch c.name {
		case "shouxinyi balance-query":
			r, err := client.QueryBalance(ctx, current)
			if err != nil {
				return evidence{}, err
			}
			row := r.AccountList[0]
			b.Time, b.Type = r.DateTime, r.AccountType
			b.Amount, b.Available, b.Frozen = row.Balance.String(), row.AvailableBalance.String(), row.TransitFund.String()
		case "shouxinyi balance-snapshot":
			r, err := client.QueryAccountSnapshot(ctx, snapshot)
			if err != nil {
				return evidence{}, err
			}
			b.Type, b.Time, b.Amount = r.QueryAccountType, r.ResponseTime, r.SnapshotBalance.String()
		case "shouxinyi transfer-balance-query":
			r, err := client.QueryTransferBalance(ctx, c.Reference)
			if err != nil {
				return evidence{}, err
			}
			b.Time, b.Available = r.DateTime, r.AvailableTransferBalance.String()
		}
		return evidence{Outcome: "observed", Balance: b}, nil
	}
	return nil
}
