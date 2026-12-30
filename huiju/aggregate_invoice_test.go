package huiju

import (
	"encoding/json"
	"strings"
	"testing"
)

const aggregateInvoice = `{
 "is_invoice":true,"invoice_apply_id":"TEST_INVOICE-1","auto_change_invoice":false,
 "invoice_notify_url":"https://shop.invalid/invoice",
 "buyer_information":{"type":"ORGANIZATION","name":"DEMO","taxpayer_id":"TEST"},
 "invoice_information":{"invoice_industry":"BASE_ABILITY","invoice_bill_type":"VAT_FAPIAO","total_amount":"0.95"},
 "invoice_items":[
    {"tax_code":"T","goods_name":"book","quantity":2,"total_amount":"0.50","tax_rate":1300,"discount":false,"unit":"本"},
    {"tax_code":"T","goods_name":"book","total_amount":"-0.05","tax_rate":1300,"discount":true}
 ]
}`

func validateInvoicePrepay(text string) error {
	return ValidateAggregateInvoice(text, "1.00")
}

func TestAggregateInvoice(t *testing.T) {
	for _, valid := range []string{aggregateInvoice,
		strings.NewReplacer("ORGANIZATION", "INDIVIDUAL", `,"taxpayer_id":"TEST"`, "", "VAT_FAPIAO", "COMM_FAPIAO").Replace(aggregateInvoice),
		strings.Replace(aggregateInvoice, `"invoice_information":{`, `"invoice_information":{"export_business_policy_code":1,"vat_refund_levy_code":12,`, 1),
	} {
		if err := validateInvoicePrepay(valid); err != nil {
			t.Error("valid invoice rejected", err)
		}
	}
	for i, tc := range [][2]string{
		{`"is_invoice":true`, `"is_invoice":"true"`}, {`"is_invoice":true`, `"is_invoice":false`},
		{`"is_invoice":true,`, ""}, {`"is_invoice":true,`, `"is_invoice":true,"IS_INVOICE":false,`},
		{"TEST_INVOICE-1", strings.Repeat("A", 33)}, {"TEST_INVOICE-1", "bad#id"}, {"https://shop.invalid", "http://shop.invalid"},
		{`"auto_change_invoice":false`, `"auto_change_invoice":"false"`}, {"buyer_information", "buyer"}, {"invoice_items", "rows"}, {"invoice_information", "invoice"},
		{"ORGANIZATION", "INDIVIDUAL"}, {`,"taxpayer_id":"TEST"`, ""}, {"taxpayer_id", "tax_id"}, {"VAT_FAPIAO", "UNKNOWN"},
		{"BASE_ABILITY", "UNLISTED"}, {"0.95", "0.96"}, {"0.95", "1.05"}, {"0.95", "-0.95"},
		{`"quantity":2`, `"quantity":"2"`}, {`"quantity":2`, `"quantity":0`},
		{`"quantity":2`, `"quantity":9223372036854775807`}, {`"quantity":2`, `"quantity":2.00`},
		{`"tax_rate":1300`, `"tax_rate":300`}, {`"tax_rate":1300`, `"tax_rate":"1300"`},
		{`"discount":true`, `"discount":"true"`}, {`"discount":true`, `"discount":true,"unit":"X"`},
		{`"discount":true`, `"discount":true,"specification":"X"`}, {`"discount":true`, `"discount":true,"preferential_policy_code":1`},
		{`"discount":false`, `"discount":true`}, {"-0.05", "0.05"}, {"-0.05", "-0.51"}, {"book", "other"},
		{`"tax_code":"T"`, `"tax_code":"OTHER"`}, {`"discount":false`, `"discount":false,"unknown":false`},
		{`"invoice_information":{`, `"invoice_information":{"export_business_policy_code":4,`},
		{`"invoice_information":{`, `"invoice_information":{"vat_refund_levy_code":13,`},
		{`"buyer_information":{`, `"buyer_information":{"phone":123,`},
	} {
		changed := strings.Replace(aggregateInvoice, tc[0], tc[1], 1)
		if changed == aggregateInvoice || !json.Valid([]byte(changed)) {
			t.Fatalf("invalid setup at %d", i)
		}
		if validateInvoicePrepay(changed) == nil {
			t.Errorf("invalid invoice admitted at %d", i)
		}
	}
	tooLarge := strings.NewReplacer("0.95", "1.15", "0.50", "0.60").Replace(aggregateInvoice)
	if validateInvoicePrepay(tooLarge) == nil {
		t.Fatal("invoice greater than payment")
	}
}

func TestInvoiceAmountBoundaries(t *testing.T) {
	row := map[string]any{"tax_code": "CODE", "goods_name": "item", "tax_rate": json.Number("100"), "total_amount": "0.01", "discount": false}
	for _, rate := range []string{"0", "100", "150", "300", "500", "600", "900", "1000", "1100", "1300", "1600", "1700"} {
		row["tax_rate"] = json.Number(rate)
		if invoiceSum([]any{row}, false) != "1" {
			t.Error("unsupported documented rate", rate)
		}
	}
	for _, rate := range []string{"1", "1701", "-1", "1e2", "0.0"} {
		row["tax_rate"] = json.Number(rate)
		if invoiceSum([]any{row}, false) != "" {
			t.Error("unexpected rate", rate)
		}
	}
	row["tax_rate"] = json.Number("0")
	row["quantity"] = json.Number("9223372036854775807")
	if invoiceSum([]any{row, row}, false) != "" || invoiceSum([]any{nil}, false) != "" {
		t.Error("overflow or invalid item")
	}
}

func TestAggregateRefinedOilInvoice(t *testing.T) {
	const article = `{"tax_code":"1070101040100000000","goods_name":"demo","unit":"TON","total_amount":"0.10","tax_rate":1300,"discount":false,"trade_time":"2026-02-03 15:04:05","station":"X","gun_number":"G"}`
	const prefix = `{"is_invoice":true,"invoice_apply_id":"TEST","buyer_information":{"name":"DEMO","type":"INDIVIDUAL"},"invoice_information":{"invoice_industry":"REFINED_OIL_ABILITY","invoice_bill_type":"COMM_FAPIAO","total_amount":"0.80"},"invoice_items":[`
	raw := prefix + strings.Repeat(article+",", 7) + article + "]}"
	if err := validateInvoicePrepay(raw); err != nil {
		t.Fatal("valid refined oil", err)
	}
	for _, pair := range [][2]string{{"TON", "LITER"}, {"TON", "barrel"}, {"10701010", "10101010"}, {"2026-02-03", "2026-02-31"}, {`,"station":"X"`, ""}, {`,"gun_number":"G"`, ""}} {
		if validateInvoicePrepay(strings.Replace(raw, pair[0], pair[1], 1)) == nil {
			t.Error("invalid oil invoice", pair[0])
		}
	}
	nine := strings.Replace(prefix, "0.80", "0.90", 1) + strings.Repeat(article+",", 8) + article + "]}"
	if validateInvoicePrepay(nine) == nil {
		t.Fatal("more than eight rows accepted")
	}
}
