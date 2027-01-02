package gopaycli

import (
	"context"
	"net/http"

	"github.com/go-pay/gopay/huiju"
)

func huijuCommands() []command {
	const balance = "merchant-no api-key-file sign-type"
	const legacyPayout = balance + " order-no amount transaction request-file"
	const batch = "merchant-no batch-no amount request-file sign-type product first-product" + keyFlags
	const auth = "merchant-no api-key-file sign-type" + keyFlags
	const order = auth + " order-no amount"
	const refund = auth + " refund-no amount version"
	const remit = "merchant-no order-no amount request-file sign-type product first-product" + keyFlags
	return []command{
		{"huiju legacy-payout-query", query, "按原收款资料核对汇聚旧单笔代付，105 号接口", legacyPayout, prepareLegacyPayout},
		{"huiju legacy-payout-notify", verify, "验证旧单笔代付 104 号通知与原账户和金额", legacyPayout + " notify-file", prepareLegacyPayout},
		{"huiju aggregate-prepay", submit, "聚合预支付，按产品保存调起参数", order + " product product-name product-desc trade-merchant-no notify-url request-file launch-file", prepareAggregate},
		{"huiju alipay-h5-form", issue, "本地签发支付宝 H5 MODEL2 直接跳转表单，不发送请求", order + " product-name product-desc trade-merchant-no notify-url request-file launch-file", prepareAggregate},
		{"huiju aggregate-query", query, "查原支付订单并核对金额及可选产品", order + " product transaction", prepareAggregate},
		{"huiju aggregate-notify", verify, "按 2.6 验签聚合支付原始通知", order + " product transaction request-file", prepareAggregate},
		{"huiju legacy-close", submit, "按旧 V1.2 协议关闭微信或支付宝订单，原单仍需查证", auth + " order-no product transaction", prepareAggregate},
		{"huiju aggregate-close", submit, "提交未付款订单关单请求，随后查原单", auth + " order-no product", prepareAggregate},
		{"huiju refund-submit", submit, "按独立退款号申请聚合退款", refund + " order-no reason notify-url funds-account original-amount refunded-amount", prepareAggregate},
		{"huiju refund-query", query, "按退款号核对单笔退款结果", refund + " transaction funds-account", prepareAggregate},
		{"huiju refund-notify", verify, "按原退款版本验签并匹配原支付号", refund + " order-no transaction request-file funds-account", prepareAggregate},
		{"huiju funds-query", query, "查询发货管理的资金冻结或解冻状态", order + " transaction", prepareAggregate},
		{"huiju account-balance-query", query, "查询汇聚结算账户的可取余额", balance, prepareHuijuBalance},
		{"huiju advance-balance-query", query, "查询汇聚收款账户余额及当日未清算金额", balance, prepareHuijuBalance},
		{"huiju unfreeze-notify", verify, "核对资金解冻通知、原支付号和平台流水", order + " transaction request-file", prepareAggregate},
		{"huiju platform-refund-notify", verify, "校验平台退款通知并独立报告发货资金状态", order + " original-amount refund-no request-file", prepareAggregate},
		{"huiju refund-info", query, "按原支付号查询退款汇总和明细数量", order + " version", prepareAggregate},
		{"huiju batch-remit-submit", submit, "批量委托付款，逐笔要求商户复核，最多 200 笔", batch + " notify-url", prepareBatchRemit},
		{"huiju batch-remit-query", query, "按原批次查证每笔收款人、金额和汇总", batch + " transaction", prepareBatchRemit},
		{"huiju batch-remit-notify", verify, "验签批量付款通知并核对原始明细", batch + " transaction notify-file", prepareBatchRemit},
		{"huiju remit-submit", submit, "单笔委托付款，固定要求商户复核", remit, prepareRemit},
		{"huiju remit-query", query, "按原代付单及冻结的收款资料查证", remit + " transaction", prepareRemit},
		{"huiju remit-notify", verify, "按原代付指令验签并核对收款人", remit + " notify-file transaction", prepareRemit},
	}
}

func prepareAggregate(c *call) error {
	a := c.args
	c.merchant = a["merchant-no"]
	c.host = "trade.joinpay.com"
	if !validID(c.merchant, 15) {
		return invalid("invalid --merchant-no")
	}
	alg := a["sign-type"]
	if alg == "" {
		alg = "MD5"
	}
	if alg != "MD5" && alg != "RSA" || alg == "RSA" && a["api-key-file"] != "" || alg == "MD5" && (a["merchant-private-key-file"] != "" || a["platform-public-key-file"] != "") {
		return invalid("choose one JoinPay signing profile: MD5 or RSA")
	}
	c.scope, c.Reference, c.Product = "payment", a["order-no"], a["product"]
	if c.name != "huiju aggregate-close" && c.name != "huiju legacy-close" {
		c.Amount, c.Unit = a["amount"], "yuan"
		if !validYuan(c.Amount) {
			return invalid("amount must be positive yuan with two decimal places")
		}
	}
	if c.name != "huiju refund-query" && !validOrder(c.Reference, 50) {
		return invalid("invalid --order-no")
	}
	if c.Product != "" && !validOrder(c.Product, 50) || a["transaction"] != "" && !validID(a["transaction"], 64) {
		return invalid("invalid product or transaction")
	}
	if c.kind == verify && len(c.body) == 0 {
		return invalid("provide the original notification via --request-file")
	}
	version := a["version"]
	var order huiju.BodyMap
	var original huiju.AggregateOrder
	var refund huiju.RefundRequest
	var record huiju.AggregateRefundOrder
	switch c.name {
	case "huiju aggregate-query", "huiju aggregate-notify":
		original = huiju.AggregateOrder{OrderNo: c.Reference, Amount: c.Amount, FrpCode: c.Product, TrxNo: a["transaction"]}
		if err := original.Validate(); err != nil {
			return err
		}
	case "huiju funds-query", "huiju unfreeze-notify", "huiju platform-refund-notify":
		return c.prepareFunds(alg)
	case "huiju aggregate-prepay", "huiju alipay-h5-form":
		if c.kind == issue {
			c.Product = huiju.TradeType_Ali_H5
		} else if c.Product == "" {
			c.Product = huiju.TradeType_Wx_Native
		}
		if !validID(a["trade-merchant-no"], 50) {
			return invalid("missing or invalid --trade-merchant-no")
		}
		order = huiju.BodyMap{
			"p2_OrderNo": c.Reference, "p3_Amount": c.Amount, "p4_Cur": "1", "p5_ProductName": a["product-name"],
			"p6_ProductDesc": a["product-desc"], "p9_NotifyUrl": a["notify-url"], "q1_FrpCode": c.Product, "qa_TradeMerchantNo": a["trade-merchant-no"],
		}
		if len(c.body) > 0 {
			extra, err := c.textFields("p7_Mp p8_ReturnUrl q2_MerchantBankCode q4_IsShowPic q5_OpenId q6_AuthCode q7_AppId q8_TerminalNo q9_TransactionModel qb_buyerId qh_HbFqNum qi_FqSellerPercen qj_DJPlan qk_DisablePayModel ql_TerminalIp qm_ContractId qn_SpecialInfo", "qj_DJPlan", "qn_SpecialInfo")
			if err != nil {
				return err
			}
			for key, v := range extra {
				order[key] = v
			}
		}
		if c.kind == issue {
			if a["launch-file"] == "" || order["q9_TransactionModel"] != nil {
				return invalid("use a fresh launch file and omit the fixed transaction model")
			}
			order.Set("q9_TransactionModel", "MODEL2")
			if err := huiju.ValidateAlipayH5Form(c.merchant, order); err != nil {
				return err
			}
			c.issueFile = func(ctx context.Context, h *http.Client) (any, error) {
				client, err := c.aggregateClient(alg, h)
				if err != nil {
					return nil, err
				}
				return client.AlipayH5Form(ctx, order)
			}
			return nil
		}
		if err := huiju.ValidateAggregatePrepay(c.merchant, order); err != nil {
			return err
		}
	case "huiju legacy-close":
		c.host, c.scope = "www.joinpay.com", "close"
		if err := huiju.ValidateLegacyClose(c.Reference, c.Product, a["transaction"]); err != nil {
			return err
		}
	case "huiju aggregate-close":
		c.scope = "close"
		if c.Product == "" {
			return invalid("original --product required")
		}
	case "huiju refund-submit", "huiju refund-query", "huiju refund-notify":
		if version == "" {
			version = "2.4"
		}
		c.scope, c.Reference = "refund", a["refund-no"]
		if !validOrder(c.Reference, 30) || version != "2.3" && version != "2.4" {
			return invalid("invalid --refund-no or --version")
		}
		c.OriginalReference = a["order-no"]
		if c.kind == submit {
			refund = huiju.RefundRequest{OrderNo: a["order-no"], RefundNo: c.Reference, Amount: c.Amount, Reason: a["reason"], NotifyURL: a["notify-url"], FundsAccount: a["funds-account"]}
			if err := refund.Validate(version); err != nil {
				return err
			}
			c.OriginalAmount, c.RefundedAmount = a["original-amount"], a["refunded-amount"]
			if c.OriginalAmount != "" || c.RefundedAmount != "" {
				if !validYuan(c.OriginalAmount) || c.RefundedAmount != "" && !amountPattern.MatchString(c.RefundedAmount) ||
					refund.ValidateAmount(c.OriginalAmount, c.RefundedAmount) != nil {
					return invalid("invalid prior, original or current refund amount")
				}
			}
		} else {
			record = huiju.AggregateRefundOrder{Version: version, OrderNo: c.OriginalReference, RefundNo: c.Reference, Amount: c.Amount, TrxNo: a["transaction"], FundsAccount: a["funds-account"]}
			if record.Validate() != nil || c.kind == verify && version == "2.3" && record.FundsAccount != "" {
				return invalid("invalid original refund record or unsupported account check")
			}
		}
	case "huiju refund-info":
		if version != "" && version != "2.3" && version != "none" {
			return invalid("refund-info version must be 2.3 or none")
		}
	}
	c.execute = func(ctx context.Context, h *http.Client) (evidence, error) {
		client, err := c.aggregateClient(alg, h)
		if err != nil {
			return evidence{}, err
		}
		switch c.name {
		case "huiju aggregate-prepay":
			v, err := client.AggregatePrepay(ctx, order)
			if err != nil {
				return evidence{}, err
			}
			ev := evidence{Outcome: "accepted", ReturnCode: v["ra_Code"], Transaction: v["r7_TrxNo"]}
			if v["rc_Result"] != "" || v["rd_Pic"] != "" {
				ev.launch = map[string]string{"rc_Result": v["rc_Result"], "rd_Pic": v["rd_Pic"]}
			}
			return ev, nil
		case "huiju legacy-close":
			v, err := client.LegacyClose(ctx, c.Reference, c.Product, a["transaction"])
			if err != nil {
				return evidence{}, err
			}
			return evidence{Outcome: "accepted", ReturnCode: v["rb_Code"], Status: v["ra_Status"]}, nil
		case "huiju aggregate-close":
			if err := client.AggregateClose(ctx, c.Reference, c.Product); err != nil {
				return evidence{}, err
			}
			return evidence{Outcome: "accepted", ReturnCode: "100"}, nil
		case "huiju aggregate-query":
			v, err := client.AggregateQueryDetail(ctx, original)
			if err != nil {
				return evidence{}, err
			}
			return aggregateStatus(v["ra_Status"], v["r5_TrxNo"], v["rb_Code"]), nil
		case "huiju aggregate-notify":
			v, err := client.VerifyPaymentNotifyDetail(ctx, c.body, original)
			if err != nil {
				return evidence{}, err
			}
			return aggregateStatus(v["r6_Status"], v["r7_TrxNo"], ""), nil
		case "huiju refund-submit":
			var v huiju.OrderQueryEvidence
			if version == "2.3" {
				v, err = client.SubmitRefundV23(ctx, refund)
			} else {
				v, err = client.SubmitRefund(ctx, refund)
			}
			if err != nil {
				return evidence{}, err
			}
			if v["ra_Status"] == huiju.RefundQueryStatusFailed {
				return evidence{Outcome: "failed", Status: v["ra_Status"], Transaction: v["r5_RefundTrxNo"], ReturnCode: v["rb_Code"]}, nil
			}
			if v["rb_Code"] != "100" {
				return evidence{}, huiju.ErrIdentity
			}
			return evidence{Outcome: "accepted", Status: v["ra_Status"], Transaction: v["r5_RefundTrxNo"], ReturnCode: v["rb_Code"], FundsAccount: v["re_FundsAccount"]}, nil
		case "huiju refund-query", "huiju refund-notify":
			var v *huiju.AggregateRefundResult
			if c.kind == query {
				v, err = client.AggregateRefundQueryDetail(ctx, record)
			} else {
				v, err = client.VerifyRefundNotifyDetail(ctx, c.body, record)
			}
			if err != nil {
				return evidence{}, err
			}
			ev := aggregateStatus(v.Status, v.TrxNo, v.Code)
			ev.RefundWay, ev.FundsAccount, ev.RefundDiscount = v.RefundWay, v.FundsAccount, v.DiscountAmount
			return ev, nil
		case "huiju refund-info":
			var v *huiju.RefundInfoResponse
			if version == "none" {
				v, err = client.QueryRefundInfoWithoutVersion(ctx, c.Reference)
			} else {
				v, err = client.QueryRefundInfo(ctx, c.Reference)
			}
			if err != nil {
				return evidence{}, err
			}
			if !v.MatchesOrderAmount(c.Amount) {
				return evidence{}, huiju.ErrIdentity
			}
			count := len(v.Records)
			return evidence{Outcome: "observed", ReturnCode: v.Code, RecordCount: &count, Remaining: v.RemainOrderAmount}, nil
		}
		return evidence{}, huiju.ErrInput
	}
	return nil
}

func (c *call) aggregateClient(algorithm string, h *http.Client) (*huiju.JoinClient, error) {
	var security huiju.AggregateSecurity
	var err error
	if algorithm == "MD5" {
		key, e := readKey(c.args["api-key-file"], "GOPAY_HUIJU_API_KEY")
		if e != nil {
			return nil, e
		}
		security, err = huiju.NewAggregateMD5(key)
	} else {
		private, public, e := c.keys("HUIJU")
		if e != nil {
			return nil, e
		}
		security, err = huiju.NewAggregateRSA(private, public)
	}
	if err != nil {
		return nil, err
	}
	return huiju.NewAggregateClient(c.merchant, security, h)
}

func aggregateStatus(status, tx, code string) evidence {
	var ev = evidence{Status: status, Transaction: tx, ReturnCode: code}
	switch status {
	case "100":
		ev.Outcome = "succeeded"
	case "101":
		ev.Outcome = "failed"
	case "102":
		ev.Outcome = "pending"
	case "105":
		ev.Outcome = "closed"
	}
	return ev
}

func (c *call) fastpayClient(h *http.Client) (*huiju.FastpayClient, error) {
	priv, pub, err := c.keys("HUIJU")
	if err != nil {
		return nil, err
	}
	alg := c.args["sign-type"]
	if alg == "" {
		alg = "2"
	}
	security, err := huiju.NewFastpayRSA(c.merchant, priv, pub, alg)
	if err != nil {
		return nil, err
	}
	return huiju.NewFastpayWithSecurity(c.merchant, alg, "", security, h)
}

func prepareRemit(c *call) error {
	a := c.args
	c.host = "api.joinpay.com"
	c.merchant, c.scope, c.Reference, c.Amount, c.Unit = a["merchant-no"], "remit", a["order-no"], a["amount"], "yuan"
	if !validID(c.merchant, 15) || !validOrder(c.Reference, 30) || !validYuan(c.Amount) || !validFastpaySign(a["sign-type"]) {
		return invalid("invalid merchant, order, amount or sign-type")
	}
	fields, err := c.textFields("receiver_account_no receiver_name receiver_account_type receiver_bank_channel_no trade_merchant_no paid_desc paid_use callback_url")
	if err != nil {
		return err
	}
	var req = huiju.RemitRequest{OrderNo: c.Reference, Amount: c.Amount, AccountNo: fields["receiver_account_no"], Name: fields["receiver_name"], AccountType: fields["receiver_account_type"], Branch: fields["receiver_bank_channel_no"], TradeMerchant: fields["trade_merchant_no"], Description: fields["paid_desc"], Use: fields["paid_use"], CallbackURL: fields["callback_url"]}
	req.ProductCode, req.FirstProductCode = a["product"], a["first-product"]
	if v := a["transaction"]; v != "" && !validID(v, 30) {
		return invalid("invalid transaction")
	}
	if err := huiju.ValidateRemit(req); err != nil {
		return err
	}
	c.Product = req.ProductCode
	if c.Product == "" {
		c.Product = huiju.ProductCodeDailyOrder
	}
	c.execute = func(ctx context.Context, h *http.Client) (evidence, error) {
		client, err := c.fastpayClient(h)
		if err != nil {
			return evidence{}, err
		}
		var v *huiju.RemitResult
		switch c.kind {
		case submit:
			v, err = client.SubmitRemit(ctx, req)
		case query:
			v, err = client.QueryRemit(ctx, req)
		case verify:
			v, err = client.VerifyRemitNotify(ctx, c.notice, req)
		}
		if err != nil {
			return evidence{}, err
		}
		if !matches(a["transaction"], v.PlatformNo) {
			return evidence{}, huiju.ErrIdentity
		}
		ev := evidence{Status: v.Status.String(), ReturnCode: v.ErrorCode, Transaction: v.PlatformNo}
		if c.kind == submit {
			if ev.Status == "201" {
				ev.Outcome = "accepted"
			} else if ev.Status == "204" {
				ev.Outcome = "rejected"
			}
			return ev, nil
		}
		switch ev.Status {
		case "205":
			ev.Outcome = "succeeded"
		case "204":
			ev.Outcome = "failed"
		case "208":
			ev.Outcome = "cancelled"
		case "214":
			ev.Outcome = "rejected"
		case "201", "202", "203", "210", "211", "212", "213":
			ev.Outcome = "pending"
		}
		return ev, nil
	}
	return nil
}

func validFastpaySign(alg string) bool { return alg == "" || alg == "2" || alg == "3" }
