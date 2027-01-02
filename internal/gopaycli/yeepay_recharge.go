package gopaycli

import (
	"context"
	"net/http"

	"github.com/go-pay/gopay/yeepay"
)

func prepareRecharge(c *call) error {
	a := c.args
	c.host, c.scope = "openapi.yeepay.com", "recharge"
	c.merchant, c.Reference, c.Product = a["merchant-no"], a["request-no"], a["pay-type"]
	c.Amount, c.Unit = a["amount"], "yuan"
	if !validID(c.merchant, 32) || a["parent-merchant-no"] != "" && !validID(a["parent-merchant-no"], 32) ||
		!validID(c.Reference, 32) || c.Product == "" || !validYuan(c.Amount) {
		return invalid("provide the recharge merchant, request number, payment type and amount in yuan")
	}
	if err := c.yeeAppKey(); err != nil {
		return err
	}
	if c.kind != query {
		c.AccountType = a["account-type"]
		if c.AccountType == "" {
			c.AccountType = "FUND_ACCOUNT"
		}
	}
	original := yeepay.RechargeOrder{RequestNo: c.Reference, OrderNo: a["transaction"], PayType: c.Product, Amount: c.Amount, AccountType: c.AccountType}
	if err := original.Validate(); err != nil {
		return err
	}
	var req yeepay.RechargeRequest
	switch c.kind {
	case submit:
		c.FeeType = a["fee-type"]
		if c.FeeType == "" {
			c.FeeType = "OUTER"
		}
		req = yeepay.RechargeRequest{RequestNo: c.Reference, Amount: c.Amount, PayType: c.Product, AccountType: c.AccountType, FeeType: c.FeeType, NotifyURL: a["notify-url"]}
		if len(c.body) > 0 {
			values, err := c.textFields("remark macAddress bankCode redirectUrl bankAccountNo bankPayCertificate userRequestIP bankUsage bankCardNo")
			if err != nil {
				return err
			}
			req.Remark, req.MacAddress = values["remark"], values["macAddress"]
			delete(values, "remark")
			delete(values, "macAddress")
			req.Extra = values
		}
		if err := req.Validate(); err != nil {
			return err
		}
		launch := c.Product == yeepay.RechargeBankTransfer || c.Product == yeepay.RechargeB2B || c.Product == yeepay.RechargeB2C
		if launch != (a["launch-file"] != "") {
			return invalid("provide --launch-file only for BANK_TRANSFER, B2B or B2C, where it is required")
		}
	case verify:
		if len(c.body) == 0 || c.Product == yeepay.RechargeBankPay || c.Product == yeepay.RechargeQuickPublic {
			return invalid("provide a supported YOP recharge notification, otherwise query the original request")
		}
	case query:
	default:
		return invalid("unsupported recharge operation")
	}
	c.execute = func(ctx context.Context, h *http.Client) (evidence, error) {
		client, err := c.yeeClient(h)
		if err != nil {
			return evidence{}, err
		}
		if c.kind == verify {
			n, err := client.VerifyRechargeNotify(ctx, c.body, original)
			if err != nil {
				return evidence{}, err
			}
			ev := rechargeStatus(n.Status, n.OrderNo)
			ev.Fee = n.Fee.String()
			return ev, nil
		}
		if c.kind == query {
			v, err := client.QueryRechargeDetail(ctx, original)
			if err != nil {
				return evidence{}, err
			}
			ev := rechargeStatus(v.Status, v.OrderNo)
			ev.ReturnCode, ev.CreditAmount, ev.Fee = v.ReturnCode, v.CreditAmount.String(), v.Fee.String()
			return ev, nil
		}
		v, err := client.Recharge(ctx, req)
		if err != nil {
			return evidence{}, err
		}
		ev := evidence{Status: v.Status, ReturnCode: v.ReturnCode, Transaction: v.OrderNo, Outcome: "accepted"}
		if v.Status == "FAIL" {
			ev.Outcome = "failed"
			return ev, nil
		}
		if v.RemitComment != "" {
			ev.launch = map[string]string{"remitComment": v.RemitComment}
		} else if v.PayURL != "" {
			ev.launch = map[string]string{"payUrl": v.PayURL}
		}
		return ev, nil
	}
	return nil
}

func rechargeStatus(state, tx string) evidence {
	ev := yeeStatus(state, tx)
	switch state {
	case "INIT", "ACCOUNTING":
		ev.Outcome = "pending"
	case "ACCOUNTING_EXCEPTION":
		ev.Outcome = "accounting_exception"
	}
	return ev
}
