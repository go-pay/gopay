package huifu

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
)

func TestMerchantBoundCallback(t *testing.T) {
	f := newResponseFixture(t)
	cfg := f.config
	cfg.HuifuID = "STORE"
	c, err := NewClient(cfg)
	if err != nil {
		t.Fatal(err)
	}
	data := ` {"huifu_id":"STORE","req_date":"20261101","req_seq_id":"PAY","resp_code":"00000000","trans_stat":"S","trans_amt":1.230,"remark":"a+b %2B & <ok>"} `
	signed := f.sign(t, data)
	envelope := map[string]string{"resp_code": "10000", "resp_desc": "ok", "sign": signed, "resp_data": data, "sys_id": "SYSTEM", "product_id": "PRODUCT"}
	raw, err := json.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}
	n, err := c.VerifyCallback(raw)
	if err != nil || !n.IsPaySuccess() || string(n.DataRaw) != data || n.DataString("trans_amt") != "1.230" || n.RespCode != "10000" {
		t.Fatalf("signed callback rejected: %v", err)
	}
	if _, err := f.VerifyCallback(raw); err == nil {
		t.Fatal("direct merchant accepted another merchant")
	}
	form := url.Values{}
	for k, v := range envelope {
		form.Set(k, v)
	}
	encoded := form.Encode()
	n, err = c.VerifyFormCallback([]byte(encoded))
	if err != nil || !n.IsPaySuccess() || string(n.DataRaw) != data || n.DataString("remark") != "a+b %2B & <ok>" {
		t.Fatal("form was not decoded exactly once")
	}
	for _, bad := range []string{encoded + "&sign=x", encoded + "&RESP_DATA=x", strings.Replace(encoded, "STORE", "OTHER", 1), strings.Replace(encoded, "SYSTEM", "OTHER", 1), strings.Replace(encoded, "PRODUCT", "OTHER", 1)} {
		if n, err := c.VerifyFormCallback([]byte(bad)); n != nil || err == nil {
			t.Fatal("ambiguous form or changed notification accepted")
		}
	}
	for _, bad := range []string{
		`{"huifu_id":"SYSTEM"}`, `{"huifu_id":null}`, `{"sys_id":"SYSTEM"}`, `{"huifu_id":"STORE","product_id":"OTHER"}`, `{"huifu_id":"STORE","sys_id":"OTHER"}`, `{"huifu_id":123}`,
	} {
		raw := []byte(`{"resp_code":"00000000","sign":"` + f.sign(t, bad) + `","resp_data":` + bad + `}`)
		if n, err := c.VerifyCallback(raw); n != nil || err == nil {
			t.Fatal("valid signature hid a different merchant or product")
		}
	}
}

func TestPayStateUsesSignedFields(t *testing.T) {
	f := newResponseFixture(t)
	for _, tc := range []struct {
		fields string
		ok     bool
	}{
		{`"trans_stat":"S"`, false},
		{`"resp_code":"00000100","trans_stat":"S"`, false},
		{`"resp_code":"FAIL","trans_stat":"S"`, false},
		{`"resp_code":"00000000","trans_stat":"F"`, false},
		{`"resp_code":"00000000","trans_stat":"P"`, false},
		{`"resp_code":"00000000","trans_stat":"S"`, true},
		{`"resp_code":"00000","trans_stat":"S"`, true},
	} {
		data := `{"huifu_id":"SYSTEM",` + tc.fields + `}`
		raw := []byte(`{"resp_code":"00000000","sign":"` + f.sign(t, data) + `","resp_data":` + data + `}`)
		n, err := f.VerifyCallback(raw)
		if err != nil || n.IsPaySuccess() != tc.ok {
			t.Fatal("incorrect signed payment state")
		}
		n.RespCode = "10000"
		if n.IsPaySuccess() != tc.ok {
			t.Fatal("outer code changed signed payment state")
		}
	}
	if (*AsyncNotify)(nil).IsPaySuccess() {
		t.Fatal("nil payment")
	}
}

func TestVerifyResponseForBoundMerchant(t *testing.T) {
	f := newResponseFixture(t)
	f.config.HuifuID = "STORE"
	c, err := NewClient(f.config)
	if err != nil {
		t.Fatal(err)
	}
	req := map[string]string{"huifu_id": "STORE", "req_seq_id": "R", "ord_amt": "1.20"}
	raw := f.reply(t, `{"huifu_id":"STORE","req_seq_id":"R","ord_amt":1.200,"resp_code":"00000000"}`)
	r, err := c.VerifyResponseFor(req, raw)
	if err != nil || !r.IsAccepted() || r.DataString("ord_amt") != "1.200" {
		t.Fatal(err)
	}
	raw[0] = 'X'
	if r.Raw[0] != '{' || r.DataRaw[0] != '{' {
		t.Fatal("response aliases input")
	}
	if r, err := c.VerifyResponseFor(req, f.reply(t, `{"huifu_id":"STORE","req_seq_id":"OTHER"}`)); r != nil || err == nil {
		t.Fatal("wrong request accepted")
	}
	req["huifu_id"] = "SYSTEM"
	if r, err := c.BuildRequest(t.Context(), JSPayPath, req); r != nil || err == nil {
		t.Fatal("built request for another merchant")
	}
	if r, err := c.VerifyResponseFor(req, f.reply(t, `{"huifu_id":"STORE"}`)); r != nil || err == nil {
		t.Fatal("other merchant request accepted")
	}
	if r, err := c.VerifyResponse(f.reply(t, `{"huifu_id":"SYSTEM"}`)); r != nil || err == nil {
		t.Fatal("system substituted for merchant")
	}
	if r, err := (*Client)(nil).VerifyResponseFor(req, raw); r != nil || err == nil {
		t.Fatal("uninitialized client")
	}
}

func TestDecimalEcho(t *testing.T) {
	for _, s := range []string{"", "00.01", "123.", ".00", "-1", " 1", "0.001", "1.2e0", "NaN", "1..00", "12x", "1.0x", strings.Repeat("1", 33)} {
		if amountText(s) != "" {
			t.Errorf("incorrect decimal: %s", s)
		}
	}
	for _, v := range []any{"1.2000", json.Number("1.20"), "1.2"} {
		if amountText(v) != "1.20" {
			t.Error("amount precision")
		}
	}
}
