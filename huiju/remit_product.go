package huiju

import (
	"regexp"
)

// 委托付款 V2.0.1 §7.4。未选择产品时保持原有 Z 产品。
const (
	ProductCodeOrdinaryOrder = "BANK_PAY_ORDINARY_ORDER" // P，工作日结算账户
	ProductCodeComposeOrder  = "BANK_PAY_COMPOSE_ORDER"  // 组合付
)

var remitDetailOrder = regexp.MustCompile(`^[A-Za-z0-9]{1,30}$`)

func remitProduct(product string) string {
	if product == "" {
		return ProductCodeDailyOrder
	}
	return product
}

func validRemitProduct(product, first string) bool {
	switch remitProduct(product) {
	case ProductCodeDailyOrder, ProductCodeOrdinaryOrder, ProductCodeMatEndowmentOrder:
		return first == ""
	case ProductCodeComposeOrder:
		return first == ProductCodeDailyOrder || first == ProductCodeMatEndowmentOrder
	}
	return false
}

func validRemitUse(value string) bool {
	switch value {
	case "201", "202", "203", "204", "205", "206", "207", "208", "209", "210", "211":
		return true
	}
	return false
}
