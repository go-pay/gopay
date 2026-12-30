package gopaycli

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/go-pay/gopay/internal/paywire"
	"github.com/go-pay/gopay/yeepay"
)

func prepareYeeYJZF(c *call) error {
	a := c.args
	c.host = "openapi.yeepay.com"
	c.merchant = a["merchant-no"]
	if !validID(c.merchant, 32) || a["parent-merchant-no"] != "" && !validID(a["parent-merchant-no"], 32) || !validID(a["request-no"], 64) {
		return invalid("invalid merchant, parent merchant or request number")
	}
	if err := c.yeeAppKey(); err != nil {
		return err
	}
	fields, err := c.textFields("token version userIp userNo userType cardNo owner idNo phoneNo bindId recordId verifyCode")
	if err != nil {
		return err
	}
	path := ""
	switch c.name {
	case "yeepay yjzf-firstpay":
		path = "/rest/v1.0/frontcashier/yjzf/firstpayrequest"
		for _, key := range []string{"token", "version", "userIp", "userNo", "userType", "cardNo", "owner", "idNo", "phoneNo"} {
			if fields[key] == "" {
				return invalid("firstpay request is missing required card fields")
			}
		}
	case "yeepay yjzf-bindpay":
		path = "/rest/v1.0/frontcashier/yjzf/bindpayrequest"
		for _, key := range []string{"token", "version", "userIp", "userNo", "userType", "bindId"} {
			if fields[key] == "" {
				return invalid("bindpay request is missing required binding fields")
			}
		}
	case "yeepay yjzf-sendsms":
		path = "/rest/v1.0/frontcashier/yjzf/sendsms"
		for _, key := range []string{"token", "version", "recordId"} {
			if fields[key] == "" {
				return invalid("sendsms request is missing required fields")
			}
		}
		if fields["recordId"] != a["request-no"] {
			return invalid("request number must match the YJZF recordId")
		}
	case "yeepay yjzf-confirm":
		path = "/rest/v1.0/frontcashier/yjzf/paymentconfirm"
		for _, key := range []string{"token", "version", "recordId", "verifyCode"} {
			if fields[key] == "" {
				return invalid("paymentconfirm request is missing required fields")
			}
		}
		if fields["recordId"] != a["request-no"] {
			return invalid("request number must match the YJZF recordId")
		}
	default:
		return invalid("unsupported YJZF command")
	}
	c.scope, c.Reference, c.Product = "yjzf", a["request-no"], path
	c.execute = func(ctx context.Context, h *http.Client) (evidence, error) {
		client, err := c.yeeClient(h)
		if err != nil {
			return evidence{}, err
		}
		var raw json.RawMessage
		switch c.name {
		case "yeepay yjzf-firstpay":
			raw, err = client.FirstPay(ctx, fields)
		case "yeepay yjzf-bindpay":
			raw, err = client.BindPay(ctx, fields)
		case "yeepay yjzf-sendsms":
			raw, err = client.SendSMS(ctx, fields)
		case "yeepay yjzf-confirm":
			raw, err = client.ConfirmPayment(ctx, fields)
		}
		if err != nil {
			return evidence{}, err
		}
		return yeeYJZFEvidence(raw, fields["recordId"])
	}
	return nil
}

func yeeYJZFEvidence(raw []byte, expectedRecord string) (evidence, error) {
	var response struct {
		Code     string `json:"code"`
		Status   string `json:"status"`
		RecordID string `json:"recordId"`
	}
	if paywire.DecodeObject(raw, requestLimit, &response) != nil || response.Code != "CAS00000" {
		return evidence{}, yeepay.ErrGateway
	}
	if expectedRecord != "" && response.RecordID != "" && response.RecordID != expectedRecord {
		return evidence{}, yeepay.ErrIdentity
	}
	return evidence{Outcome: "accepted", ReturnCode: response.Code, Status: response.Status, Transaction: response.RecordID}, nil
}
