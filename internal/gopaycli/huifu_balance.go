package gopaycli

import (
	"context"
	"net/http"

	"github.com/go-pay/gopay/huifu"
)

func prepareHuifuBalance(c *call) error {
	if err := c.huifuIdentity(); err != nil {
		return err
	}
	a := c.args
	var account string
	req := huifu.BalanceRequest{HuifuID: c.merchant, ReqDate: a["request-date"], ReqSeqID: a["request-no"], AcctDate: a["account-date"]}
	switch c.name {
	case "huifu balance-query":
		if !validID(req.ReqSeqID, 128) || req.Validate() != nil {
			return invalid("invalid Huifu request ID, request date or account date")
		}
		c.Reference, c.SnapshotDate = req.ReqSeqID, req.AcctDate
	case "huifu dm-amount-query":
		if b := c.attachments["account-file"]; len(b) > 0 {
			in := call{body: b}
			fields, err := in.textFields("acct_id")
			if err != nil || !validID(fields["acct_id"], 32) {
				return invalid("expected one account ID in a private file")
			}
			account = fields["acct_id"]
		}
	default:
		return invalid("unsupported balance operation")
	}
	c.execute = func(ctx context.Context, h *http.Client) (evidence, error) {
		client, err := c.huifuClient(h)
		if err != nil {
			return evidence{}, err
		}
		ev := evidence{Outcome: "observed", ReturnCode: "00000000"}
		if c.name == "huifu dm-amount-query" {
			r, err := client.V2DMAmountQuery(ctx, c.merchant, account)
			if err != nil {
				return evidence{}, err
			}
			ev.Balance = &balanceEvidence{Unit: "yuan", Type: "DM", Amount: r.Amount, AccountFingerprint: c.accountFingerprint(r.AcctID)}
			return ev, nil
		}
		v, err := client.V2AccountBalanceQuery(ctx, req)
		if err != nil {
			return evidence{}, err
		}
		for _, item := range v.Accounts {
			b := balanceEvidence{Unit: "yuan", Type: item.AcctType, Status: item.AcctStat, Controlled: item.ControlBalance, AccountFingerprint: c.accountFingerprint(item.AcctID)}
			if x := item.Current; x != nil {
				b.Amount, b.Frozen, b.Available = x.Balance, x.Frozen, x.Available
			}
			if x := item.Last; x != nil {
				b.PreviousAmount, b.PreviousAvailable, b.PreviousFrozen = x.Balance, x.Available, x.Frozen
			}
			ev.Accounts = append(ev.Accounts, b)
		}
		return ev, nil
	}
	return nil
}

func (c *call) accountFingerprint(id string) string {
	if id == "" {
		return ""
	}
	return hash([]byte(c.Provider + "\x00" + c.Environment + "\x00" + c.merchant + "\x00" + id))[:12]
}
