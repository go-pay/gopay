package gopaycli

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/go-pay/gopay"
)

type commandHelp struct {
	Command       string          `json:"command"`
	Action        operation       `json:"action"`
	Summary       string          `json:"summary"`
	Options       []string        `json:"options"`
	Required      []string        `json:"required"`
	Unit          string          `json:"unit,omitempty"`
	DefaultMode   string          `json:"defaultMode"`
	Activate      []string        `json:"activate,omitempty"`
	CredentialEnv []string        `json:"credentialEnv,omitempty"`
	Conditions    []string        `json:"conditions,omitempty"`
	ExampleArgs   []string        `json:"exampleArgs"`
	Stdin         json.RawMessage `json:"stdin,omitempty"`
	Files         []string        `json:"files,omitempty"`
}

func (r runner) catalog(provider string) error {
	var list []commandHelp
	for _, cmd := range commands() {
		if provider == "" || strings.HasPrefix(cmd.name, provider+" ") {
			list = append(list, cmd.help())
		}
	}
	if len(list) == 0 {
		return r.fail(result{}, invalid("unknown provider"))
	}
	return r.write(struct {
		Version  string        `json:"version"`
		Commands []commandHelp `json:"commands"`
	}{gopay.Version, list})
}

// 必填项按离线输入约定给出，商户配置可由 profile 补全。执行开关和密钥独立列出。
func (cmd command) required(k string) bool {
	switch k {
	case "sms-file":
		return cmd.name != "huifu request"
	case "request-id":
		return cmd.name != "shouxinyi balance-query"
	case "pay-type", "snapshot-date", "into-acct-date-type", "payment-date":
		return true
	case "merchant-no":
		return !strings.HasPrefix(cmd.name, "huifu ")
	case "merchant-id", "product-id", "sys-id", "order-no", "order-id", "batch-no", "refund-no", "request-no", "amount-fen",
		"request-time", "request-date", "product-name", "goods-name", "return-url", "page-url", "pay-way-code", "channel", "path", "notify-file":
		return true
	case "parent-merchant-no":
		return cmd.name == "yeepay combined-close"
	case "amount":
		switch cmd.name {
		case "huiju agreement-sign-sms", "huifu v4-create", "huifu v4-refund", "huifu request":
			return false
		}
		return true
	case "original-amount":
		return cmd.name == "huiju platform-refund-notify" || cmd.name == "huiju fastpay-refund-submit" || cmd.name == "huiju netbank-refund-submit" ||
			cmd.name == "huifu online-refund-submit" || cmd.name == "huifu online-refund-notify"
	case "request-file":
		switch cmd.name {
		case "yeepay cashier-order", "yeepay recharge-submit", "huiju aggregate-prepay", "huiju alipay-h5-form", "huiju face-query", "shouxinyi refund-submit", "shouxinyi withdraw-submit":
			return false
		}
		return true
	case "transaction":
		return cmd.name == "huiju agreement-notify" || cmd.name == "huiju unfreeze-notify" ||
			cmd.name == "shouxinyi transfer-return-notify" || cmd.name == "shouxinyi withdraw-return-notify"
	case "trade-merchant-no":
		return cmd.name == "huiju aggregate-prepay" || cmd.name == "huiju alipay-h5-form"
	case "operation":
		return cmd.name == "huiju agreement-query"
	case "product":
		return cmd.name == "huiju legacy-close" || cmd.name == "huiju aggregate-close" || cmd.name == "huiju netbank-query" || cmd.name == "huiju netbank-notify" ||
			cmd.name == "huifu settlement-query" || cmd.name == "huifu settlement-notify"
	case "notify-url":
		switch cmd.name {
		case "yeepay cashier-order", "yeepay aggregate-prepay", "huifu quickpay-sms", "huiju fastpay-refund-submit", "huiju netbank-refund-submit", "huiju netbank-prepay",
			"huiju direct-pay-sms", "huiju agreement-pay", "huiju agreement-pay-sms", "shouxinyi transfer-submit", "shouxinyi refund-submit", "shouxinyi withdraw-submit":
			return true
		}
	case "launch-file":
		return cmd.name == "huiju face-apply" || cmd.name == "huiju agreement-gw-sign" || cmd.name == "huiju netbank-prepay" || cmd.name == "huiju alipay-h5-form" || cmd.name == "huifu withhold-page" || cmd.name == "huifu quickpay-frontpay"
	case "receipt-file":
		return cmd.name == "huiju agreement-sign-sms" || cmd.name == "huiju direct-pay-sms" || cmd.name == "huiju agreement-pay-sms" || cmd.name == "huifu quickpay-sms"
	}
	return false
}

func (cmd command) help() commandHelp {
	provider, _, _ := strings.Cut(cmd.name, " ")
	h := commandHelp{Command: cmd.name, Action: cmd.kind, Summary: cmd.summary, Options: cmd.options(), DefaultMode: "dry-run"}
	h.Conditions = append(h.Conditions, "配置可通过 --profile，或 GOPAY_"+strings.ToUpper(provider)+"_PROFILE、GOPAY_PROFILE 自动指定。配置只能提供身份、环境、签名类型和密钥文件路径。")
	switch cmd.kind {
	case submit:
		h.Activate = []string{"--live", "--confirm", "<confirmation>"}
	case query:
		h.Activate = []string{"--live"}
	case issue:
		h.Activate = []string{"--issue", "--confirm", "<confirmation>"}
	case verify:
		h.DefaultMode = "verify"
	case routed:
		h.Conditions = append(h.Conditions, "操作由固定路径决定。查询需要 --live，写操作还需 --confirm 和本次摘要。")
	}
	if containsOption(cmd.flags, "amount-fen") {
		h.Unit = "fen"
	} else if containsOption(cmd.flags, "amount") {
		h.Unit = "yuan"
	}
	for _, k := range strings.Fields(cmd.flags) {
		if cmd.required(k) {
			h.Required = append(h.Required, k)
		}
	}
	if cmd.kind != validate {
		env := "GOPAY_" + strings.ToUpper(provider) + "_"
		if provider == "yeepay" {
			h.CredentialEnv = append(h.CredentialEnv, env+"APP_KEY")
		}
		if containsOption(cmd.flags, "api-key-file") {
			h.CredentialEnv = append(h.CredentialEnv, env+"API_KEY")
			if containsOption(cmd.flags, "platform-public-key-file") {
				h.Conditions = append(h.Conditions, "默认 MD5 使用 API_KEY，--sign-type RSA 使用商户私钥和平台公钥，不能混用。")
			}
		}
		if !(provider == "huifu" && cmd.kind == verify) && containsOption(cmd.flags, "merchant-private-key-file") {
			h.CredentialEnv = append(h.CredentialEnv, env+"MERCHANT_PRIVATE_KEY")
		}
		if containsOption(cmd.flags, "platform-public-key-file") {
			h.CredentialEnv = append(h.CredentialEnv, env+"PLATFORM_PUBLIC_KEY")
		}
		if containsOption(cmd.flags, "encrypt-key-file") {
			h.CredentialEnv = append(h.CredentialEnv, env+"ENCRYPT_KEY")
		}
		if containsOption(cmd.flags, "encryption-key-file") {
			h.CredentialEnv = append(h.CredentialEnv, env+"RSA_ENCRYPT_PUBLIC_KEY")
		}
	}
	h.describe(provider)
	h.example(cmd)
	return h
}

func (h *commandHelp) describe(provider string) {
	add := func(s string) { h.Conditions = append(h.Conditions, s) }
	if provider == "huifu" {
		add("同步应答默认按 raw 验签，已确认需要排序的协议使用 --response-sign-mode sorted。异步正文始终使用原文。")
		add("默认联调环境，生产需显式指定 --environment production。渠道商另填交易商户 --merchant-no。")
		if strings.HasPrefix(h.Command, "huifu quickpay-") {
			add("--order-type 默认 P 支付，R 充值。申请和扣款确认沿用原日期和原流水。")
		}
	}
	if slices.Contains(h.Options, "first-product") {
		add("选择 BANK_PAY_COMPOSE_ORDER 时必须用 --first-product 指定 BANK_PAY_DAILY_ORDER 或 BANK_PAY_MAT_ENDOWMENT_ORDER。")
	}
	if slices.Contains(h.Options, "ip-num") {
		add("--ip-num 与 --ip-mode 成对使用。申请短信后须等待用户本人提供验证码。")
	}
	if slices.Contains(h.Options, "face-file") {
		add("--face-file 只接受与本次用户和商户匹配的已核身流水文件。")
	}
	if slices.Contains(h.Options, "sms-file") {
		add("确认前需要此前签发的同产品短信申请回执，报备商户和原申请信息保持一致。")
	}
	if slices.Contains(h.Options, "notify-file") {
		add("原请求文件和通知原文必须分开，不能同时从标准输入读取。")
	}
	switch h.Command {
	case "yeepay account-balance-query", "yeepay all-balances-query", "yeepay account-book-query":
		add("只读余额快照。未回显的金额或状态保持缺失，不据此推断付款结果。")
	case "yeepay recharge-submit":
		add("--pay-type BANK_TRANSFER、B2B、B2C 需 --launch-file。网银、BANK_PAY 和 QUICK_PUBLIC 需 --request-file。默认 FUND_ACCOUNT 和 OUTER。")
	case "yeepay recharge-query", "yeepay recharge-notify":
		add("--amount 是充值申请金额。--transaction 只填易宝充值单号。ACCOUNTING_EXCEPTION 需要查证，禁止再次充值。")
	case "yeepay yjzf-firstpay", "yeepay yjzf-bindpay", "yeepay yjzf-sendsms", "yeepay yjzf-confirm":
		add("YJZF 请求资料只从私有 JSON 文件读取。首付或绑卡申请返回 recordId 后，后续命令的 --request-no 必须与 recordId 一致。短信和确认受理不代表支付成功，仍需按易宝原单查证。")
	case "yeepay trade-close", "yeepay combined-close":
		add("定位键上限 32 位。商户订单号超过 32 位时另提供已核实的 --transaction，保留完整 --order-no。")
	case "yeepay aggregate-close":
		add("仅限 --channel WECHAT 或 ALIPAY，排除微信直连 B2B。")
	case "yeepay refund-submit":
		add("提供 --refunded-amount 时必须同时提供 --original-amount。")
	case "yeepay refund-query", "yeepay refund-notify":
		add("--transaction 是平台支付单号，--refund-transaction 是平台退款单号。")
	case "huiju legacy-close":
		add("使用 V1.2 附录列出的原支付产品码。签名应答不回显原单，请按原支付协议查证。")
	case "huiju alipay-h5-form":
		add("固定 ALIPAY_H5 与 MODEL2。签发后安全提交到 gatewayUrl，不能据页面跳转确认付款。")
	case "huiju legacy-payout-query", "huiju legacy-payout-notify":
		add("仅限 104/105 旧代付。商户订单号为 12 至 25 位字母数字。214 为未查到，保留原号继续查证。")
	case "huiju refund-submit":
		add("默认 2.4，--version 2.3 必须提供 --notify-url。指定 --refunded-amount 时还需 --original-amount。")
	case "huiju refund-query", "huiju refund-notify":
		add("仅支持 --version 2.3 或 2.4，默认 2.4。2.3 通知未签入资金账户，核对 --funds-account 时用单笔查询。")
	case "huiju funds-query", "huiju unfreeze-notify", "huiju platform-refund-notify":
		add("只报告发货管理的资金冻结状态，不能据此确认普通支付或退款的终态。")
	case "huiju account-balance-query", "huiju advance-balance-query":
		add("只读余额查询使用汇聚 MD5 商户密钥，结果必须包含已验签的账户金额。不会发起充值、提现或付款。")
	case "huiju refund-info":
		add("--amount 是原支付金额。默认版本 2.3，无版本协议使用 --version none。")
	case "huiju agreement-sign-sms":
		add("金额为可选的签约校验值，示例以元表示，不会实际扣款。")
	case "huiju agreement-query":
		add("--operation 明确选择 sign 或 unsign。解约不签发凭据文件。")
	case "huiju netbank-query":
		add("按原单选择 NET_B2C 或 NET_B2B，商户订单号超过 15 位时另提供 --transaction。")
	case "huiju netbank-notify":
		add("按原单选择 --product NET_B2C 或 NET_B2B。")
	case "huifu request":
		add("默认 query。支付和退款查询需显式给出期望金额，写请求使用对应的 submit、refund 或 close。")
		add("V3 快捷确认必须使用原 --sms-file、--amount 和同一状态目录，查询快捷充值需 --order-type R。")
	case "huifu balance-query":
		add("请求日期与可选的账务日期 --account-date 均用 yyyyMMdd。结果分别保留当前与上一日的账户数据。")
	case "huifu encashment-submit":
		add("取现卡使用 token_no。到账日期选 D0、D1、T1 或 DM。")
	case "huifu surrogate-submit":
		add("对私 P、对公 E。到账日期选 T0、D1 或 T1。SM2 签名另需已核实的 RSA 字段加密公钥。")
	case "huifu settlement-query", "huifu settlement-notify":
		add("--product 选择 encashment 或 surrogate。已知平台流水用 --transaction 核对，未回显商户时必须有原流水。")
	case "huifu dm-amount-query":
		add("默认查基本户，可用 --account-file 指定只包含 acct_id 的私有 JSON 文件。")
	case "huifu quickpay-confirm":
		add("使用原申请的私有状态目录和短信回执。标准输入只给持卡人本人提供的 6 位短信码，不能重复扣款。")
	case "huifu quickpay-notify", "huifu quickpay-sms-notify":
		add("只需平台公钥。短信通知不证明支付成功。--transaction 分别为支付流水或短信申请流水。")
	case "huifu payment-notify":
		add("只需平台公钥。默认 JSON，表单通知用 --format form。")
	case "huifu online-refund-submit", "huifu online-refund-notify":
		add("--order-no、--payment-date、--original-amount 和可选 --payment-transaction 对应原支付。--request-no、--request-date、--amount 对应退款申请。")
	case "huifu online-refund-query":
		add("按退款申请日期和流水查证。--transaction 只填已知的汇付退款流水。")
	case "huifu card-bind", "huifu card-confirm", "huifu card-query", "huifu card-unbind", "huifu withhold-bind", "huifu withhold-page", "huifu withhold-query", "huifu bind-cardinfo-query", "huifu bank-query":
		add("请求文件只在本地读取，不会出现在标准输出。卡号、证件号和手机号不写入错误信息。联网请求使用固定的 GoPay 路径，不接受命令行自定义路径。")
	case "huifu quickpay-frontpay":
		add("托管页面材料只写入新的 --launch-file。页面跳转和同步受理都不是支付成功证据，支付结果必须使用原日期和流水查证。")
	case "huifu withhold-pay":
		add("代扣支付使用已保存的用户号和绑卡号。它与代扣绑卡申请是不同产品，受理响应不等于扣款成功，需保留原请求号查证。")
	case "shouxinyi payment-submit":
		add("默认复算商品合计，优惠等场景另用 --product-total-fen 指明商品总额。")
	case "shouxinyi balance-query", "shouxinyi balance-snapshot":
		add("默认 CNY 与 allAccount。按北京时间生成请求时间。日终查询使用早于当天的 yyyy-MM-dd。金额按币种最小单位返回。")
	case "shouxinyi refund-submit":
		add("--order-id 为原支付平台流水，--request-id 为新的退款请求号。")
	case "shouxinyi withdraw-submit":
		add("提现到已绑定结算卡。指定到账金额需 --depute-mark DO_DEPUTE、--received-fen 和 --fee-fen。近场场景另传 location。")
	case "shouxinyi withdraw-query", "shouxinyi withdraw-notify":
		add("可通过 --transaction 核对平台提现号，--account-file 在本地比对已保存的结算卡资料。")
	case "shouxinyi transfer-return-notify", "shouxinyi withdraw-return-notify":
		add("只用于单独配置的银行退票地址。--transaction 填已保存的代付 serialNumber 或提现 orderId。退票成功返回 reversed 和退出码 3。")
	}
}
