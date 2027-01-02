package huiju

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

func TestRemitProductSelection(t *testing.T) {
	f := newFixtureGateway(t)
	for _, tc := range []struct{ product, first, want string }{
		{"", "", "BANK_PAY_DAILY_ORDER"},
		{ProductCodeOrdinaryOrder, "", "BANK_PAY_ORDINARY_ORDER"},
		{ProductCodeDailyOrder, "", "BANK_PAY_DAILY_ORDER"},
		{ProductCodeMatEndowmentOrder, "", "BANK_PAY_MAT_ENDOWMENT_ORDER"},
		{ProductCodeComposeOrder, ProductCodeDailyOrder, "BANK_PAY_COMPOSE_ORDER"},
		{ProductCodeComposeOrder, ProductCodeMatEndowmentOrder, "BANK_PAY_COMPOSE_ORDER"},
	} {
		single := singleProductFixture()
		single.ProductCode, single.FirstProductCode = tc.product, tc.first
		batch := batchFixture()
		batch.ProductCode, batch.FirstProductCode = tc.product, tc.first
		if ValidateBatchRemit(batch) != nil || ValidateRemit(single) != nil {
			t.Fatal("valid product rejected")
		}
		data, err := f.client.batchRemitData(batch, "demoSessionKeyAA")
		if err != nil || data["product_code"] != tc.want || tc.first != "" && data["first_product_code"] != tc.first || tc.first == "" && data["first_product_code"] != nil {
			t.Error("wrong batch product")
		}
		c, err := f.client.WithTransport(queryFixtureTransport(func(r *http.Request) (*http.Response, error) {
			var env, fields map[string]string
			if json.NewDecoder(r.Body).Decode(&env) != nil || json.Unmarshal([]byte(env["data"]), &fields) != nil || fields["product_code"] != tc.want || fields["first_product_code"] != tc.first || fields["is_checked"] != "201" {
				t.Fatal("wrong single product or review flag")
			}
			raw := f.sign(t, `{"merchant_order_no":"O","status":"201"}`, map[string]string{"resp_code": "SUCCESS"})
			return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(raw)), Request: r}, nil
		}))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.SubmitRemit(t.Context(), single); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range [][2]string{{"UNKNOWN", ""}, {"", ProductCodeDailyOrder}, {ProductCodeOrdinaryOrder, ProductCodeDailyOrder}, {ProductCodeComposeOrder, ""}, {ProductCodeComposeOrder, ProductCodeOrdinaryOrder}} {
		single := singleProductFixture()
		single.ProductCode, single.FirstProductCode = tc[0], tc[1]
		batch := batchFixture()
		batch.ProductCode, batch.FirstProductCode = tc[0], tc[1]
		if !errors.Is(ValidateRemit(single), ErrInput) || !errors.Is(ValidateBatchRemit(batch), ErrInput) {
			t.Fatal("accepted inconsistent product")
		}
	}
}

func TestRemitRequestBoundaries(t *testing.T) {
	for _, bad := range []string{"0.00", "00.01", "1", "1.0", "1.000", "10000000000.00", "1e2", " 1.00"} {
		x := singleProductFixture()
		x.Amount = bad
		b := batchFixture()
		b.Details[0].PaidAmount = bad
		if ValidateRemit(x) == nil || ValidateBatchRemit(b) == nil {
			t.Error("unsafe amount", bad)
		}
	}
	for _, bad := range []string{" ", "\r", "M\n", strings.Repeat("X", 16)} {
		x := singleProductFixture()
		x.TradeMerchant = bad
		b := batchFixture()
		b.Details[0].TradeMerchantNo = bad
		if ValidateRemit(x) == nil || ValidateBatchRemit(b) == nil {
			t.Error("unsafe reporting merchant")
		}
	}
	b := batchFixture()
	b.Details[0].MerchantOrderNo = "ITEM_1"
	if ValidateBatchRemit(b) == nil {
		t.Fatal("detail allows batch number alphabet")
	}
	b = batchFixture()
	for len(b.Details) < 200 {
		d := b.Details[0]
		d.MerchantOrderNo = "ITEM" + strconv.Itoa(len(b.Details))
		b.Details = append(b.Details, d)
	}
	if err := ValidateBatchRemit(b); err != nil {
		t.Fatal("200-item boundary", err)
	}
	raw, err := json.Marshal(b)
	if err != nil || strings.Contains(string(raw), "account-A") || strings.Contains(string(raw), "holder-A") {
		t.Fatal("recipient included in generic JSON")
	}
	b.Details = append(b.Details, b.Details[0])
	if !errors.Is(ValidateBatchRemit(b), ErrInput) {
		t.Fatal("201 items accepted")
	}
}

func singleProductFixture() RemitRequest {
	return RemitRequest{OrderNo: "O", AccountNo: "fixture-card", Name: "fixture-holder", Amount: "1.00", AccountType: "201", Use: "209", Description: "demo"}
}
