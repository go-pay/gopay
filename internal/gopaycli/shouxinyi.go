package gopaycli

import (
	"context"
	"net/http"

	"github.com/go-pay/gopay/internal/paywire"
	"github.com/go-pay/gopay/shouxinyi"
)

func shouxinyiCommands() []command {
	const identity = "merchant-id partner-id request-id" + keyFlags
	const auth = identity + " amount-fen"
	const notify = auth + " transaction request-file encrypt-key-file"
	const balance = "merchant-id partner-id currency account-type" + keyFlags
	return []command{
		{"shouxinyi balance-query", query, "查询商户总额、可用与冻结金额，按币种保留最小单位", balance + " request-id", prepareShouxinyiBalance},
		{"shouxinyi balance-snapshot", query, "按此前日期、币种和账户类型查询日终余额", balance + " snapshot-date", prepareShouxinyiBalance},
		{"shouxinyi transfer-balance-query", query, "按查询请求号获取会员可代付余额，单位分", identity, prepareShouxinyiBalance},
		{"shouxinyi payment-submit", submit, "统一收单，商品、回调地址和付款信息从订单 JSON 读取", auth + " request-file launch-file product-total-fen", prepareShouxinyi},
		{"shouxinyi payment-query", query, "按支付请求号和原订单金额查证支付", auth + " transaction", prepareShouxinyi},
		{"shouxinyi payment-notify", verify, "解密并核对统一收单通知", notify, prepareShouxinyi},
		{"shouxinyi payment-cancel", submit, "申请取消未付款订单，需另查原单状态", identity, prepareShouxinyi},
		{"shouxinyi refund-submit", submit, "按原支付平台流水和独立退款号申请退款", auth + " order-id notify-url request-file", prepareShouxinyi},
		{"shouxinyi refund-query", query, "按退款请求号和申请金额查询原路退款", auth + " transaction", prepareShouxinyi},
		{"shouxinyi refund-notify", verify, "解密退款通知并绑定原退款请求号和金额", notify, prepareShouxinyi},
		{"shouxinyi transfer-submit", submit, "单笔代付，金额为整数分", auth + " request-file notify-url", prepareShouxinyi},
		{"shouxinyi transfer-query", query, "按原请求号和金额核对单笔代付", auth + " transaction", prepareShouxinyi},
		{"shouxinyi transfer-notify", verify, "解密并核对单笔代付通知", notify, prepareShouxinyi},
		{"shouxinyi withdraw-submit", submit, "从商户账户提现至已绑定结算卡，金额为分", auth + " notify-url depute-mark received-fen fee-fen request-file", prepareShouxinyi},
		{"shouxinyi withdraw-query", query, "按原始商户提现请求号查询，分别核对提现与到账金额", auth + " transaction received-fen depute-mark account-file", prepareShouxinyi},
		{"shouxinyi withdraw-notify", verify, "解密并核对商户提现的终态通知", notify + " received-fen account-file", prepareShouxinyi},
		{"shouxinyi transfer-return-notify", verify, "校验银行退票并绑定原代付流水，退票成功返回 reversed", notify, prepareShouxinyi},
		{"shouxinyi withdraw-return-notify", verify, "校验银行退票并绑定原提现流水，退票成功返回 reversed", notify, prepareShouxinyi},
	}
}

func prepareShouxinyi(c *call) error {
	a := c.args
	c.host = "apis.5upay.com"
	c.merchant, c.Reference = a["merchant-id"], a["request-id"]
	if !validID(c.merchant, 9) || a["partner-id"] != "" && !validID(a["partner-id"], 9) || !validID(c.Reference, 50) {
		return invalid("invalid merchant, partner or request ID")
	}
	if c.name != "shouxinyi payment-cancel" {
		c.Amount, c.Unit = a["amount-fen"], "fen"
		if !fenPattern.MatchString(c.Amount) {
			return invalid("use --amount-fen with a positive integer in fen")
		}
	}
	if v := a["transaction"]; v != "" && !validID(v, 128) {
		return invalid("invalid transaction")
	}
	if (c.name == "shouxinyi transfer-return-notify" || c.name == "shouxinyi withdraw-return-notify") && a["transaction"] == "" {
		return invalid("original platform transaction required for a bank return")
	}
	if c.kind == verify && len(c.body) == 0 {
		return invalid("provide the original callback via --request-file")
	}
	var transfer shouxinyi.TransferOrder
	var payment shouxinyi.PayOrder
	var refund shouxinyi.RefundOrder
	switch c.name {
	case "shouxinyi withdraw-submit", "shouxinyi withdraw-query", "shouxinyi withdraw-notify":
		return c.prepareWithdraw()
	case "shouxinyi transfer-submit":
		c.scope = "transfer"
		fields, err := c.textFields("name bankCardNum bankName branchBankName remark")
		if err != nil {
			return err
		}
		transfer = shouxinyi.TransferOrder{RequestId: c.Reference, Amount: c.Amount, Currency: "CNY", NotifyUrl: a["notify-url"], Remark: fields["remark"], Payee: shouxinyi.TransferPayee{Name: fields["name"], BankCardNum: fields["bankCardNum"], BankName: fields["bankName"], BranchBankName: fields["branchBankName"]}}
		if err := shouxinyi.ValidateTransfer(transfer); err != nil {
			return err
		}
	case "shouxinyi payment-submit":
		c.scope = "payment"
		if err := c.shouxinyiPayment(&payment); err != nil {
			return err
		}
	case "shouxinyi refund-submit":
		c.scope = "refund"
		if err := c.shouxinyiRefund(&refund); err != nil {
			return err
		}
	case "shouxinyi payment-cancel":
		c.scope = "cancel"
	}
	c.execute = func(ctx context.Context, h *http.Client) (evidence, error) {
		client, err := c.shouxinyiClient(h)
		if err != nil {
			return evidence{}, err
		}
		var ev evidence
		switch c.name {
		case "shouxinyi payment-submit":
			v, err := client.Pay(ctx, &payment)
			if err != nil {
				return ev, err
			}
			ev.Status, ev.ReturnCode = v.Status, v.Code
			ev.launch = paymentLaunch(v)
		case "shouxinyi payment-query":
			v, err := client.QueryOrderDetail(ctx, c.Reference, c.Amount)
			if err != nil {
				return ev, err
			}
			ev.Status, ev.ReturnCode, ev.Transaction = v.Status, v.Code, v.SerialNumber
		case "shouxinyi payment-cancel":
			v, err := client.CancelOrder(ctx, c.Reference)
			if err != nil {
				return ev, err
			}
			ev.Status, ev.ReturnCode = v.Status, v.Code
		case "shouxinyi refund-submit":
			v, err := client.Refund(ctx, &refund)
			if err != nil {
				return ev, err
			}
			ev.Status, ev.ReturnCode, ev.Transaction = v.Status, v.Code, v.SerialNumber
		case "shouxinyi refund-query":
			v, err := client.QueryRefundDetail(ctx, c.Reference, c.Amount)
			if err != nil {
				return ev, err
			}
			ev.Status, ev.ReturnCode, ev.Transaction = v.Status, v.Code, v.SerialNumber
		case "shouxinyi transfer-submit":
			v, err := client.SingleTransferContext(ctx, &transfer)
			if err != nil {
				return ev, err
			}
			ev.Status, ev.ReturnCode = v.Status, v.Code
		case "shouxinyi transfer-query":
			v, err := client.QueryTransferDetail(ctx, c.Reference, c.Amount)
			if err != nil {
				return ev, err
			}
			ev.Status, ev.ReturnCode, ev.Transaction = v.Status, v.Code, v.SerialNumber
		case "shouxinyi transfer-return-notify", "shouxinyi withdraw-return-notify":
			return c.shouxinyiNotice(client)
		case "shouxinyi transfer-notify", "shouxinyi payment-notify", "shouxinyi refund-notify":
			ev, err = c.shouxinyiNotice(client)
			if err != nil {
				return evidence{}, err
			}
		default:
			return ev, invalid("unsupported payment operation")
		}
		if !matches(a["transaction"], ev.Transaction) {
			return evidence{}, shouxinyi.ErrIdentity
		}
		switch ev.Status {
		case "SUCCESS":
			if c.kind == submit {
				ev.Outcome = "accepted"
			} else {
				ev.Outcome = "succeeded"
			}
		case "REDIRECT":
			if c.name == "shouxinyi payment-submit" {
				ev.Outcome = "accepted"
			}
		case "CANCEL":
			ev.Outcome = "cancelled"
		case "FAILED":
			ev.Outcome = "failed"
		case "INIT", "REMITING":
			ev.Outcome = "pending"
		}
		return ev, nil
	}
	return nil
}

func (c *call) shouxinyiClient(h *http.Client) (*shouxinyi.Client, error) {
	private, public, err := c.keys("SHOUXINYI")
	if err != nil {
		return nil, err
	}
	priv, err := paywire.RSAPrivateKey([]byte(private))
	if err != nil {
		return nil, err
	}
	pub, err := paywire.RSAPublicKey([]byte(public))
	if err != nil {
		return nil, err
	}
	client, err := shouxinyi.NewClient(c.merchant, c.args["partner-id"], priv, pub, "")
	if err != nil {
		return nil, err
	}
	client.SetHTTPClient(h)
	return client, nil
}

func (c *call) shouxinyiNotice(client *shouxinyi.Client) (evidence, error) {
	key, err := readKey(c.args["encrypt-key-file"], "GOPAY_SHOUXINYI_ENCRYPT_KEY")
	if err != nil {
		return evidence{}, err
	}
	switch c.name {
	case "shouxinyi transfer-return-notify", "shouxinyi withdraw-return-notify":
		check := client.VerifyTransferReturnCallback
		if c.name == "shouxinyi withdraw-return-notify" {
			check = client.VerifyWithdrawReturnCallback
		}
		tx := c.args["transaction"]
		n, err := check(c.body, key, c.Reference, tx, c.Amount)
		if err != nil {
			return evidence{}, err
		}
		return evidence{Transaction: tx, Status: n.Status, Outcome: "reversed", IsReversed: true}, nil
	case "shouxinyi transfer-notify":
		v, err := client.VerifyTransferCallback(c.body, key)
		if err != nil || v.RequestId != c.Reference || v.Amount != c.Amount {
			return evidence{}, shouxinyi.ErrIdentity
		}
		return evidence{Status: v.Status, Transaction: v.SerialNumber}, nil
	case "shouxinyi refund-notify":
		v, err := client.VerifyRefundCallback(c.body, key, c.Reference, c.Amount)
		if err != nil {
			return evidence{}, err
		}
		return evidence{Status: v.Status, Transaction: v.SerialNumber}, nil
	case "shouxinyi payment-notify":
		v, err := client.VerifyCallback(c.body, key)
		if err != nil || v.RequestId != c.Reference || v.OrderAmount != c.Amount {
			return evidence{}, shouxinyi.ErrIdentity
		}
		return evidence{Status: v.Status, Transaction: v.SerialNumber}, nil
	}
	return evidence{}, invalid("unsupported notification")
}
