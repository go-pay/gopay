package huiju

// Deprecated: 新接入使用 LegacyPayoutNotify。
type O代付Notify = LegacyPayoutNotify

// 旧版代付常量仍可用于已有请求。新接入使用右侧的协议常量。
const (
	O朝夕付  = ProductCodeDailyOrder
	O对私账户 = AccountTypePrivate
	O对公账户 = AccountTypeCorporate
	O人民币  = CurrencyCNY
	O美元   = CurrencyUSD
	O复核   = ReviewRequired
	O不复核  = ReviewNotRequired
	O工资资金 = RemitUseSalaryBonus
	O活动经费 = RemitUseActivityExpense
	O养老金  = RemitUsePension
	O货款   = RemitUseGoodsPayment
	O劳务费  = RemitUseLaborFee
	O保险理财 = RemitUseInsurance
	O资金下发 = RemitUseFundDistribution
	O营业退款 = RemitUseOperatingFunds
	O其他   = RemitUseOther
	O退回款项 = RemitUseReturn
	O消费款项 = RemitUseConsumption
)
