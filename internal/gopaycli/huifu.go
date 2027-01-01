package gopaycli

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"github.com/go-pay/gopay/huifu"
)

const huifuFlags = "sys-id product-id merchant-no environment sign-type response-sign-mode" + keyFlags

func huifuCommands() []command {
	const settlement = huifuFlags + " request-date request-no amount"
	const outgoing = settlement + " into-acct-date-type request-file notify-url"
	const quick = huifuFlags + " request-date request-no amount order-type"
	const notice = quick + " request-file sms-file format transaction"
	const onlineRefund = huifuFlags + " request-date request-no amount"
	const onlineOriginal = onlineRefund + " order-no payment-date payment-transaction original-amount request-file"
	return []command{
		{"huifu encashment-submit", submit, "从已配置的汇付账户取现到已绑定卡", outgoing, prepareSettlement},
		{"huifu surrogate-submit", submit, "银行卡代发，账号与证件号交给 SDK 加密", outgoing + " encryption-key-file", prepareSettlement},
		{"huifu settlement-query", query, "查原取现或代发交易，退汇状态优先", settlement + " product transaction", prepareSettlement},
		{"huifu settlement-notify", verify, "验签出金通知，核对原取现或代发和账务状态", settlement + " product transaction request-file format", prepareSettlement},
		{"huifu balance-query", query, "按日期查询汇付子账户余额，核对逐行商户和合计", huifuFlags + " request-no request-date account-date", prepareHuifuBalance},
		{"huifu dm-amount-query", query, "查询基本户或现金户的剩余 DM 取现额度", huifuFlags + " account-file", prepareHuifuBalance},
		{"huifu quickpay-sms", submit, "发送卡基快捷短信，保存已验签的原申请回执", quick + " request-file receipt-file notify-url", prepareHuifuQuickpay},
		{"huifu quickpay-confirm", submit, "复验快捷短信回执并使用原日期和流水确认支付", quick + " request-file sms-file notify-url", prepareHuifuQuickpay},
		{"huifu quickpay-query", query, "按原日期、金额及支付或充值类型查证快捷交易", quick + " transaction", prepareHuifuQuickpay},
		{"huifu quickpay-notify", verify, "验签快捷支付或充值通知并匹配原交易", notice, prepareHuifuQuickpay},
		{"huifu quickpay-sms-notify", verify, "核验快捷短信结果，不确认扣款", notice, prepareHuifuQuickpay},
		{"huifu quickpay-frontpay", submit, "汇付托管快捷支付页面下单", huifuFlags + " request-file launch-file amount", prepareHuifuFrontpay},
		{"huifu online-refund-submit", submit, "申请普通线上交易退款，核对原支付和本次退款", onlineOriginal + " notify-url", prepareHuifuOnlineRefund},
		{"huifu online-refund-query", query, "按原退款申请日期、请求号与金额查询线上退款", onlineRefund + " transaction", prepareHuifuOnlineRefund},
		{"huifu online-refund-notify", verify, "验签线上退款通知并核对原支付和退款两份凭证", onlineOriginal + " format transaction", prepareHuifuOnlineRefund},
		{"huifu withhold-pay", submit, "汇付 V2 代扣支付", huifuFlags + " request-file amount", prepareHuifuWithholdPay},
		{"huifu card-bind", submit, "发起 V3 快捷绑卡申请", huifuFlags + " request-file", prepareHuifuQuickbuckle},
		{"huifu card-confirm", submit, "使用用户验证码确认 V3 快捷绑卡", huifuFlags + " request-file", prepareHuifuQuickbuckle},
		{"huifu card-query", query, "查询用户的快捷绑卡关系", huifuFlags + " request-file", prepareHuifuQuickbuckle},
		{"huifu card-unbind", submit, "解除用户的一张快捷绑卡关系", huifuFlags + " request-file", prepareHuifuQuickbuckle},
		{"huifu withhold-bind", submit, "发起 V2 代扣绑卡申请", huifuFlags + " request-file", prepareHuifuQuickbuckle},
		{"huifu withhold-page", submit, "签发 V2 代扣绑卡页面请求", huifuFlags + " request-file launch-file", prepareHuifuQuickbuckle},
		{"huifu withhold-query", query, "查询 V2 代扣绑卡订单", huifuFlags + " request-file", prepareHuifuQuickbuckle},
		{"huifu bind-cardinfo-query", query, "查询一键绑卡的银行卡信息", huifuFlags + " request-file", prepareHuifuQuickbuckle},
		{"huifu bank-query", query, "查询快捷绑卡可用银行列表", huifuFlags + " request-file", prepareHuifuQuickbuckle},
		{"huifu v4-create", submit, "汇付 V4 聚合下单，输入当前渠道的订单对象", huifuFlags + " request-file amount launch-file", prepareHuifuTrade},
		{"huifu v4-query", query, "汇付 V4 支付查询，按原支付日期、请求号和金额查证", huifuFlags + " request-date request-no amount transaction", prepareHuifuTrade},
		{"huifu v4-refund", submit, "汇付 V4 退款申请，使用独立退款请求号和原支付定位键", huifuFlags + " request-file amount", prepareHuifuTrade},
		{"huifu v4-refund-query", query, "汇付 V4 退款查询，按退款日期、请求号和退款金额查证", huifuFlags + " request-date request-no amount transaction", prepareHuifuTrade},
		{"huifu v2-close", submit, "汇付 V2 关闭未完成支付", huifuFlags + " request-file", prepareHuifuTrade},
		{"huifu v2-close-query", query, "汇付 V2 关单查询，核对原支付定位键", huifuFlags + " request-file", prepareHuifuTrade},
		{"huifu request", routed, "按 SDK 固定路径调用汇付接口，写操作按路径识别并单独确认", huifuFlags + " operation path request-file amount confirm launch-file sms-file order-type", prepareHuifu},
		{"huifu scanpay-query", query, "按原支付日期和流水号查询扫码订单", huifuFlags + " request-date request-no amount transaction", prepareHuifu},
		{"huifu scanpay-refund-query", query, "按退款请求日期和流水号查询退款", huifuFlags + " request-date request-no amount transaction", prepareHuifu},
		{"huifu payment-notify", verify, "验证汇付支付通知的原始 resp_data", huifuFlags + " request-date request-no amount transaction request-file format", prepareHuifu},
	}
}

// Classify by the actual SDK route. An operator-supplied label never turns a
// payment, refund or close into a read-only query.
func huifuOperation(path string) string {
	switch path {
	case huifu.ScanpayQueryPath, huifu.ScanpayRefundQueryPath, huifu.OnlinePaymentQueryPath, huifu.QuickbuckleQueryPath,
		huifu.WithholdQueryPath, huifu.BindCardinfoQueryPath, huifu.BankQueryPath:
		return "query"
	case huifu.JSPayPath, huifu.QuickpayFrontpayPath, huifu.QuickpayPayPath, huifu.WithholdPayPath, huifu.OnekeyCardbindPath, huifu.WithholdApplyPath,
		huifu.WithholdPageGetPath, huifu.QuickbuckleUnbindPath, huifu.QuickbuckleApplyPath, huifu.QuickbuckleConfirmPath:
		return "submit"
	case huifu.ScanpayRefundPath:
		return "refund"
	case huifu.ScanpayClosePath:
		return "close"
	default:
		return ""
	}
}

func prepareHuifu(c *call) error {
	a := c.args
	path, operation := a["path"], a["operation"]
	if c.name == "huifu request" {
		if operation == "" {
			operation = "query"
		}
		if op := huifuOperation(path); op == "" || op != operation {
			return invalid("unsupported Huifu operation or path mismatch")
		}
		c.kind = query
		if operation != "query" {
			c.kind = submit
		}
		if a["launch-file"] != "" && path != huifu.JSPayPath && path != huifu.QuickpayFrontpayPath {
			return invalid("requested operation has no launch data")
		}
		if path != huifu.QuickpayPayPath && a["sms-file"] != "" || path != huifu.QuickpayPayPath && path != huifu.OnlinePaymentQueryPath && a["order-type"] != "" {
			return invalid("unexpected quickpay option")
		}
		if path == huifu.QuickpayFrontpayPath {
			return prepareHuifuFrontpay(c)
		}
	} else {
		switch c.name {
		case "huifu scanpay-query":
			path = huifu.ScanpayQueryPath
		case "huifu scanpay-refund-query":
			path = huifu.ScanpayRefundQueryPath
		}
	}
	if err := c.huifuIdentity(); err != nil {
		return err
	}
	var err error
	var fields map[string]string
	if c.kind == verify {
		if a["format"] != "" && a["format"] != "json" && a["format"] != "form" {
			return invalid("expected JSON or form callback")
		}
		if !date(a["request-date"]) || !validID(a["request-no"], 128) || len(c.body) == 0 || len(a["amount"]) > 14 || !validYuan(a["amount"]) {
			return invalid("provide the original date, reference, amount and callback")
		}
		c.Reference, c.Amount, c.Unit = a["request-no"], a["amount"], "yuan"
	} else if c.name == "huifu request" {
		fields, err = c.textFields(huifuRequestFields(path))
		if err != nil {
			return err
		}
		if path == huifu.QuickpayPayPath || path == huifu.OnlinePaymentQueryPath && fields["pay_type"] == "QUICK_PAY" {
			return c.prepareRoutedQuickpay(path, fields)
		}
		if a["order-type"] != "" {
			return invalid("order type is limited to quickpay")
		}
	} else {
		fields = map[string]string{"huifu_id": c.merchant, "org_req_seq_id": a["request-no"], "org_req_date": a["request-date"]}
	}
	if c.kind != verify {
		if err = c.prepareHuifuFields(path, fields); err != nil {
			return err
		}
	}
	if v := a["transaction"]; v != "" && !validID(v, 128) {
		return invalid("invalid transaction")
	}
	c.execute = func(ctx context.Context, h *http.Client) (evidence, error) {
		cfg, err := c.huifuConfig(h)
		if err != nil {
			return evidence{}, err
		}
		if c.kind == verify {
			verifier, err := huifu.NewVerifier(cfg)
			if err != nil {
				return evidence{}, err
			}
			parse := verifier.VerifyCallback
			if a["format"] == "form" {
				parse = verifier.VerifyFormCallback
			}
			n, err := parse(c.body)
			if err != nil {
				return evidence{}, err
			}
			if err := n.CheckPayment(c.huifuOriginal()); err != nil {
				return evidence{}, err
			}
			return c.huifuEvidence(path, n.Data)
		}
		client, err := huifu.NewClient(cfg)
		if err != nil {
			return evidence{}, err
		}
		v, err := client.Execute(ctx, path, fields)
		if err != nil {
			return evidence{}, err
		}
		return c.huifuEvidence(path, v.Data)
	}
	return nil
}

func (c *call) huifuIdentity() error {
	a := c.args
	switch a["response-sign-mode"] {
	case "", huifu.ResponseSignRaw, huifu.ResponseSignSorted:
	default:
		return invalid("expected a raw or sorted synchronous response")
	}
	switch a["sign-type"] {
	case "", huifu.SignTypeRSA, huifu.SignTypeSM2:
	default:
		return invalid("Huifu sign type must be RSA or SM2")
	}
	c.Environment = a["environment"]
	if c.Environment == "" {
		c.Environment = "test"
	}
	target := huifu.TestBaseURL
	switch c.Environment {
	case "test":
	case "production":
		target = huifu.ProductionBaseURL
	default:
		return invalid("Huifu environment must be test or production")
	}
	c.merchant = a["merchant-no"]
	if c.merchant == "" {
		c.merchant = a["sys-id"]
	}
	if !validID(c.merchant, 32) || !validID(a["sys-id"], 32) || !validID(a["product-id"], 32) {
		return invalid("invalid Huifu merchant, system or product")
	}
	c.Product = a["product-id"]
	return c.setGatewayOrigin(target)
}

// A provider origin must remain a single HTTPS authority. In particular,
// an SDK base URL change may not add embedded credentials or routing fields.
func (c *call) setGatewayOrigin(target string) error {
	u, err := url.Parse(target)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return invalid("invalid gateway origin")
	}
	c.host = u.Host
	return nil
}

func (c *call) huifuConfig(h *http.Client) (huifu.Config, error) {
	cfg := huifu.Config{ProductID: c.Product, SysID: c.args["sys-id"], HuifuID: c.merchant, SignType: c.args["sign-type"], ResponseSignMode: c.args["response-sign-mode"], IsProd: c.Environment == "production", HTTPClient: h}
	public, err := readKey(c.args["platform-public-key-file"], "GOPAY_HUIFU_PLATFORM_PUBLIC_KEY")
	if err != nil {
		return huifu.Config{}, err
	}
	var private string
	if c.kind != verify {
		private, err = readKey(c.args["merchant-private-key-file"], "GOPAY_HUIFU_MERCHANT_PRIVATE_KEY")
		if err != nil {
			return huifu.Config{}, err
		}
	}
	if cfg.SignType == huifu.SignTypeSM2 {
		cfg.Sm2MerchantPrivateKey, cfg.Sm2HuifuPublicKey = private, public
	} else {
		cfg.RsaMerchantPrivateKey, cfg.RsaHuifuPublicKey = private, public
	}
	return cfg, nil
}

func huifuRequestFields(path string) string {
	const ids = "huifu_id req_seq_id req_date"
	const original = "org_req_date org_req_seq_id org_hf_seq_id"
	switch path {
	case huifu.ScanpayQueryPath, huifu.ScanpayRefundQueryPath:
		return "huifu_id " + original
	case huifu.OnlinePaymentQueryPath:
		return "huifu_id pay_type " + original
	case huifu.QuickbuckleQueryPath:
		return ids + " out_cust_id"
	case huifu.JSPayPath:
		return ids + " goods_desc trade_type trans_amt notify_url wx_data alipay_data terminal_device_data risk_check_data expire_time"
	case huifu.ScanpayRefundPath:
		return ids + " " + original + " ord_amt notify_url remark terminal_device_data"
	case huifu.ScanpayClosePath:
		return ids + " " + original
	case huifu.QuickpayPayPath:
		return ids + " sms_code"
	}
	return ""
}

func (c *call) prepareHuifuFields(path string, b map[string]string) error {
	if b["huifu_id"] != c.merchant {
		return invalid("Huifu merchant mismatch")
	}
	if b["notify_url"] != "" && !httpsURL(b["notify_url"]) {
		return invalid("invalid notify_url")
	}
	c.scope = "payment"
	switch huifuOperation(path) {
	case "refund":
		c.scope = "refund"
	case "close":
		c.scope = "close"
	case "submit":
		if path == huifu.QuickpayPayPath {
			return invalid("original SMS receipt required")
		}
	}
	if c.kind == submit || path == huifu.QuickbuckleQueryPath {
		c.Reference = b["req_seq_id"]
		if !date(b["req_date"]) || !validID(c.Reference, 128) {
			return invalid("invalid req_date or req_seq_id")
		}
	} else {
		c.Reference = b["org_req_seq_id"]
		if !validID(c.Reference, 128) || !date(b["org_req_date"]) {
			return invalid("original date and request ID required")
		}
	}
	if c.scope == "refund" || c.scope == "close" {
		if !date(b["org_req_date"]) || !validID(b["org_req_seq_id"], 128) && !validID(b["org_hf_seq_id"], 128) {
			return invalid("original date and reference required")
		}
	}
	for _, k := range []string{"org_req_seq_id", "org_hf_seq_id"} {
		if b[k] != "" && !validID(b[k], 128) {
			return invalid("invalid original reference")
		}
	}
	switch path {
	case huifu.JSPayPath:
		if b["goods_desc"] == "" || b["trade_type"] == "" {
			return invalid("missing goods_desc or trade_type")
		}
	case huifu.QuickbuckleQueryPath:
		if b["out_cust_id"] == "" {
			return invalid("missing out_cust_id")
		}
	case huifu.OnlinePaymentQueryPath:
		if b["pay_type"] == "" {
			return invalid("missing pay_type")
		}
	}
	c.Amount = c.args["amount"]
	if c.kind == submit {
		amount := b["trans_amt"]
		if c.scope == "refund" {
			amount = b["ord_amt"]
		}
		if c.Amount != "" && c.Amount != amount {
			return invalid("Huifu amount mismatch")
		}
		c.Amount = amount
	}
	if path != huifu.ScanpayClosePath && path != huifu.QuickbuckleQueryPath {
		if !validYuan(c.Amount) || len(c.Amount) > 14 {
			return invalid("expected amount in yuan required")
		}
		c.Unit = "yuan"
	} else if c.Amount != "" {
		return invalid("amount not supported for this operation")
	}
	return nil
}

func (c *call) huifuEvidence(path string, data map[string]any) (evidence, error) {
	for _, key := range strings.Fields("resp_code huifu_id req_seq_id req_date hf_seq_id org_req_seq_id org_req_date org_hf_seq_id trans_stat") {
		if value, present := data[key]; present {
			if _, ok := value.(string); !ok {
				return evidence{}, invalid("invalid Huifu evidence field")
			}
		}
	}
	field := func(k string) string {
		if k == "trans_amt" || k == "ord_amt" {
			if number, ok := data[k].(json.Number); ok {
				return string(number)
			}
		}
		text, _ := data[k].(string)
		return text
	}
	if c.kind == verify && field("req_date") != c.args["request-date"] {
		return evidence{}, invalid("mismatched original date")
	}
	code := field("resp_code")
	if code != "00000000" && code != "00000" && code != "00000100" || field("huifu_id") != c.merchant {
		return evidence{}, invalid("unconfirmed response")
	}
	seq, tx, amount := field("req_seq_id"), field("hf_seq_id"), field("trans_amt")
	if c.kind == query && (path == huifu.ScanpayQueryPath || path == huifu.ScanpayRefundQueryPath || path == huifu.OnlinePaymentQueryPath || path == huifu.V4ScanpayRefundQueryPath) {
		seq, tx = field("org_req_seq_id"), field("org_hf_seq_id")
	}
	if path == huifu.ScanpayRefundQueryPath || path == huifu.ScanpayRefundPath || path == huifu.V4ScanpayRefundPath || path == huifu.V4ScanpayRefundQueryPath {
		amount = field("ord_amt")
	}
	if path == huifu.V2ScanpayCloseQueryPath || path == huifu.ScanpayClosePath {
		tx = field("org_hf_seq_id")
	}
	if seq != c.Reference || !matches(c.args["transaction"], tx) || c.Amount != "" && (amount != "" || c.kind != submit) && !sameYuan(amount, c.Amount) {
		return evidence{}, invalid("mismatched transaction")
	}
	var ev = evidence{Transaction: tx, Status: field("trans_stat"), ReturnCode: code}
	if c.kind == submit {
		switch ev.Status {
		case "F":
			ev.Outcome = "failed"
		case "", "S", "P", "I":
			ev.Outcome = "accepted"
		}
		for _, name := range strings.Fields("pay_info qr_code qr_code_url cashier_url redirect_url") {
			if value := field(name); value != "" {
				if ev.launch == nil {
					ev.launch = make(map[string]string)
				}
				ev.launch[name] = value
			}
		}
		return ev, nil
	}
	if path == huifu.QuickbuckleQueryPath {
		ev.Outcome = "observed"
		return ev, nil
	}
	switch ev.Status {
	case "S":
		if path == huifu.V2ScanpayCloseQueryPath && code != "00000100" {
			ev.Outcome = "closed"
		} else if code != "00000100" && tx != "" {
			ev.Outcome = "succeeded"
		}
	case "F":
		ev.Outcome = "failed"
	case "I", "P":
		ev.Outcome = "pending"
	}
	return ev, nil
}

func (c *call) huifuOriginal() huifu.ScanpayOrder {
	return huifu.ScanpayOrder{HuifuID: c.merchant, ReqDate: c.args["request-date"], ReqSeqID: c.Reference, HFSeqID: c.args["transaction"], Amount: c.Amount}
}
