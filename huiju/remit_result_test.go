package huiju

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"testing"
)

func TestSingleRemitVersionedEvidence(t *testing.T) {
	f := newFixtureGateway(t)
	req := singleProductFixture()
	req.TradeMerchant = "SHOP"
	const key = "batchExample1234"
	enc, err := RsaEncryptPKCS1(key, &f.m.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	holder, err := AesECBEncrypt(req.Name, key)
	if err != nil {
		t.Fatal(err)
	}
	account, err := AesECBEncrypt(req.AccountNo, key)
	if err != nil {
		t.Fatal(err)
	}
	var send func(string) []byte
	c, err := f.client.WithTransport(queryFixtureTransport(func(r *http.Request) (*http.Response, error) {
		var m map[string]string
		if err := json.NewDecoder(r.Body).Decode(&m); err != nil {
			t.Fatal(err)
		}
		switch m["method"] {
		case MethodRemitQuery:
			if m["data"] != `{"merchant_order_no":"O"}` || m["sec_key"] != "" {
				t.Fatal("extra query fields")
			}
		case MethodRemit:
			var data map[string]string
			if json.Unmarshal([]byte(m["data"]), &data) != nil || data["trade_merchant_no"] != "SHOP" {
				t.Fatal("lost reporting merchant on submit")
			}
		default:
			t.Fatal("unexpected route")
		}
		raw := send(m["method"])
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(raw)), Request: r}, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		body  string
		valid bool
	}{
		{`{"merchant_order_no":"O","status":"201"}`, true},
		{`{"merchant_order_no":"O","status":"204"}`, true},
		{`{"merchant_order_no":"O","status":"201","trade_merchant_no":"OTHER"}`, false},
		{`{"merchant_order_no":"O","status":"201","fee":"0.00"}`, false},
		{`{"merchant_order_no":"O","status":"204","platform_serial_no":"S"}`, false},
		{`{"merchant_order_no":"O","status":"205"}`, false},
	} {
		send = func(string) []byte { return f.sign(t, tc.body, map[string]string{"resp_code": "SUCCESS"}) }
		r, err := c.SubmitRemit(t.Context(), req)
		if (err == nil) != tc.valid || (r != nil) != tc.valid {
			t.Error("invalid receipt classification", err)
		}
	}
	send = func(string) []byte {
		return f.sign(t, `{"merchant_order_no":"O","status":"214"}`, map[string]string{"resp_code": "SUCCESS"})
	}
	if r, err := c.QueryRemit(t.Context(), req); err != nil || r.Status != "214" {
		t.Fatal("signed not found", err)
	}
	receipt := func(state string, notify bool, change func(map[string]string)) []byte {
		data := map[string]string{"merchant_order_no": "O", "trade_merchant_no": "SHOP", "status": state, "paid_amount": "1.00", "fee": "0.10", "platform_serial_no": "JP", "receiver_account_no": account, "receiver_name": holder}
		if change != nil {
			change(data)
		}
		raw, _ := json.Marshal(data)
		extra := map[string]string{"sec_key": enc}
		if !notify {
			extra["resp_code"] = "SUCCESS"
		}
		return f.sign(t, string(raw), extra)
	}
	for _, state := range []string{"201", "202", "203", "210", "211", "212", "213"} {
		send = func(string) []byte { return receipt(state, false, nil) }
		if r, err := c.QueryRemit(t.Context(), req); err != nil || r.Status.String() != state {
			t.Error("valid pending status", state, err)
		}
		if r, err := c.VerifyRemitNotify(t.Context(), receipt(state, true, nil), req); r != nil || err == nil {
			t.Error("nonterminal callback", state)
		}
	}
	for _, state := range []string{"204", "205", "208"} {
		good := func(m map[string]string) { m["complete_time"] = "2026-12-01 12:34:56" }
		send = func(string) []byte { return receipt(state, false, good) }
		if r, err := c.QueryRemit(t.Context(), req); err != nil || r.Status.String() != state {
			t.Error("valid final result", state, err)
		}
		if r, err := c.VerifyRemitNotify(t.Context(), receipt(state, true, good), req); err != nil || r.Status.String() != state {
			t.Error("valid final notification", state, err)
		}
	}
	for _, change := range []func(map[string]string){
		func(m map[string]string) { delete(m, "fee") },
		func(m map[string]string) { m["fee"] = "-0.01" },
		func(m map[string]string) { m["complete_time"] = "2026-02-29 12:01:02" },
		func(m map[string]string) { delete(m, "complete_time") },
		func(m map[string]string) { m["paid_amount"] = "0.00" },
		func(m map[string]string) { m["err_code"] = "300002008" },
		func(m map[string]string) { m["trade_merchant_no"] = "OTHER" },
		func(m map[string]string) { m["receiver_account_no"] = holder },
		func(m map[string]string) { m["receiver_name"] = account },
		func(m map[string]string) { m["platform_serial_no"] = " " },
		func(m map[string]string) { m["STATUS"] = "205"; delete(m, "status") },
	} {
		raw := receipt("205", true, func(m map[string]string) { m["complete_time"] = "2026-12-01 12:34:56"; change(m) })
		if r, err := c.VerifyRemitNotify(t.Context(), raw, req); r != nil || !errors.Is(err, ErrIdentity) {
			t.Error("invalid signed final receipt", err)
		}
	}
}
