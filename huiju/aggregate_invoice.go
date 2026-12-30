package huiju

import (
	"encoding/json"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/go-pay/gopay/internal/paywire"
)

var invoiceID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)

// ValidateAggregateInvoice 对一份启用开票的 qn_SpecialInfo 原始 JSON 做金额和结构预检。
// 只检查聚合支付的开票相关字段，不会生成支付指令或改变原始签名参数。
func ValidateAggregateInvoice(raw, orderAmount string) error {
	var data map[string]any
	if paywire.DecodeObject([]byte(raw), paywire.Limit, &data) != nil || data["is_invoice"] != true || !validInvoice(data, orderAmount) {
		return ErrInput
	}
	return nil
}

func specialText(fields map[string]any, k string) string {
	s, _ := fields[k].(string)
	return s
}

func invoiceInteger(v any, min, max int64) (int64, bool) {
	raw, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	n, err := raw.Int64()
	return n, err == nil && n >= min && n <= max && strconv.FormatInt(n, 10) == raw.String()
}

func invoiceText(data map[string]any, key string, limit int, required bool) bool {
	v, exists := data[key]
	if !exists {
		return !required
	}
	s, ok := v.(string)
	return ok && validFastpayText(s, limit, required)
}

func invoiceFields(data map[string]any, names string) bool {
	keys := strings.Fields(names)
	for k := range data {
		if !slices.Contains(keys, k) {
			return false
		}
	}
	return true
}

func validInvoice(data map[string]any, amount string) bool {
	enabled, ok := data["is_invoice"].(bool)
	if !ok {
		return false
	}
	if !enabled {
		for _, key := range []string{"invoice_notify_url", "auto_change_invoice", "invoice_apply_id", "buyer_information", "invoice_information", "invoice_items"} {
			if _, present := data[key]; present {
				return false
			}
		}
		return true
	}
	if !invoiceID.MatchString(specialText(data, "invoice_apply_id")) {
		return false
	}
	if value, ok := data["invoice_notify_url"]; ok {
		raw, ok := value.(string)
		if !ok || len(raw) > 255 || !aggregateURL(raw) {
			return false
		}
	}
	if value, present := data["auto_change_invoice"]; present {
		if _, ok := value.(bool); !ok {
			return false
		}
	}
	buyer, buyerOK := data["buyer_information"].(map[string]any)
	info, infoOK := data["invoice_information"].(map[string]any)
	items, rowsOK := data["invoice_items"].([]any)
	if !buyerOK || !infoOK || !rowsOK || len(items) == 0 {
		return false
	}
	if !invoiceFields(buyer, "type name taxpayer_id address telephone bank_name bank_account phone email") ||
		!invoiceFields(info, "invoice_industry invoice_bill_type total_amount export_business_policy_code vat_refund_levy_code remark") {
		return false
	}
	oil := info["invoice_industry"] == "REFINED_OIL_ABILITY"
	if !oil && info["invoice_industry"] != "BASE_ABILITY" || oil && len(items) > 8 {
		return false
	}
	vat := info["invoice_bill_type"] == "VAT_FAPIAO"
	organization := buyer["type"] == "ORGANIZATION"
	if !vat && info["invoice_bill_type"] != "COMM_FAPIAO" || !organization && buyer["type"] != "INDIVIDUAL" ||
		vat && !organization || !invoiceText(buyer, "name", 256, true) || !invoiceText(buyer, "taxpayer_id", 32, organization) {
		return false
	}
	for k, limit := range map[string]int{"address": 128, "telephone": 32, "bank_name": 128, "bank_account": 32, "phone": 20, "email": 50} {
		if !invoiceText(buyer, k, limit, false) {
			return false
		}
	}
	for k, max := range map[string]int64{"export_business_policy_code": 3, "vat_refund_levy_code": 12} {
		if v, ok := info[k]; ok {
			if _, ok := invoiceInteger(v, 1, max); !ok {
				return false
			}
		}
	}
	total := specialText(info, "total_amount")
	if !invoiceText(info, "remark", 255, false) || aggregateCents(total) == "" || !validRefundBalance(amount, total) {
		return false
	}
	return invoiceSum(items, oil) == aggregateCents(total)
}

type invoiceItem struct {
	code, name                string
	rate, policy, unit, cents int64
	discount                  bool
}

// 按原字段表用整数分计算 total_amount × quantity。折扣行只允许抵减相邻的商品行。
func invoiceSum(rows []any, oil bool) string {
	var previous invoiceItem
	var sum int64
	for _, v := range rows {
		row, ok := v.(map[string]any)
		if !ok {
			return ""
		}
		item, ok := invoiceLine(row, oil)
		if !ok {
			return ""
		}
		if item.discount {
			if previous.discount || item.name != previous.name || item.code != previous.code ||
				item.rate != previous.rate || item.policy != previous.policy || item.cents > previous.cents || item.unit > previous.unit {
				return ""
			}
			sum -= item.cents
		} else {
			if item.cents > math.MaxInt64-sum {
				return ""
			}
			sum += item.cents
		}
		previous = item
	}
	return strconv.FormatInt(sum, 10)
}

func invoiceLine(row map[string]any, oil bool) (invoiceItem, bool) {
	var x invoiceItem
	if !invoiceFields(row, "tax_code goods_name specification unit quantity total_amount tax_rate discount preferential_policy_code station trade_time gun_number") {
		return x, false
	}
	if !oil && (row["station"] != nil || row["trade_time"] != nil || row["gun_number"] != nil) {
		return x, false
	}
	if !invoiceText(row, "tax_code", 32, true) || !invoiceText(row, "goods_name", 128, true) ||
		!invoiceText(row, "specification", 20, false) || !invoiceText(row, "unit", 30, false) {
		return x, false
	}
	x.name, x.code = specialText(row, "goods_name"), specialText(row, "tax_code")
	discount, ok := row["discount"].(bool)
	if !ok {
		return x, false
	}
	x.discount = discount
	rate, ok := invoiceInteger(row["tax_rate"], 0, 1700)
	if !ok {
		return x, false
	}
	switch rate {
	case 0, 100, 150, 300, 500, 600, 900, 1000, 1100, 1300, 1600, 1700:
		x.rate = rate
	default:
		return x, false
	}
	if v, present := row["preferential_policy_code"]; present {
		x.policy, ok = invoiceInteger(v, 1, 18)
		if !ok {
			return x, false
		}
	}
	quantity := int64(1)
	if v, present := row["quantity"]; present {
		quantity, ok = invoiceInteger(v, 1, math.MaxInt64)
		if !ok {
			return x, false
		}
	}
	value := specialText(row, "total_amount")
	unit := specialText(row, "unit")
	if discount != strings.HasPrefix(value, "-") || discount && (unit != "" || specialText(row, "specification") != "") {
		return x, false
	}
	price, err := strconv.ParseInt(aggregateCents(strings.TrimPrefix(value, "-")), 10, 64)
	if err != nil || price <= 0 || price > math.MaxInt64/quantity {
		return x, false
	}
	x.unit, x.cents = price, price*quantity
	if oil {
		if !strings.HasPrefix(x.code, "10701010") || !invoiceText(row, "station", 100, true) ||
			!invoiceText(row, "gun_number", 10, true) || !validCompleteTime(specialText(row, "trade_time"), true) {
			return x, false
		}
		if !discount && unit != "TON" && unit != "LITER" {
			return x, false
		}
		switch x.code {
		case "1070101040100000000", "1070101040200000000", "1070101040300000000":
			if !discount && unit != "TON" {
				return x, false
			}
		}
	}
	return x, true
}
