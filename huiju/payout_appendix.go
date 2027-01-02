package huiju

// ProductCodeDailyOrder is the 7x24 settlement-account remit product.
const ProductCodeDailyOrder = "BANK_PAY_DAILY_ORDER"

// ProductCodeMatEndowmentOrder is the remit product using the receiving-account balance.
const ProductCodeMatEndowmentOrder = "BANK_PAY_MAT_ENDOWMENT_ORDER"

const (
	AccountTypePrivate   = 201
	AccountTypeCorporate = 204
	CurrencyCNY          = 201
	CurrencyUSD          = 202
	ReviewRequired       = 201
	ReviewNotRequired    = 202

	RemitUseSalaryBonus      = 201
	RemitUseActivityExpense  = 202
	RemitUsePension          = 203
	RemitUseGoodsPayment     = 204
	RemitUseLaborFee         = 205
	RemitUseInsurance        = 206
	RemitUseFundDistribution = 207
	RemitUseOperatingFunds   = 208
	RemitUseOther            = 209
	RemitUseReturn           = 210
	RemitUseConsumption      = 211
)
