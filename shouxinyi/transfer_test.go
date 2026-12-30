package shouxinyi

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/go-pay/gopay/shouxinyi/utils"
)

func (f *merchantFixture) withReply(t *testing.T, path, raw, source string, inspect func(map[string]json.RawMessage)) *Client {
	t.Helper()
	body, key := f.reply(t, raw, source)
	calls := 0
	c, err := f.client.WithHTTPClient(&http.Client{Transport: shouxinyiRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.String() != "https://fixture.invalid"+path || r.Header.Get("Content-Type") != ContentType || r.Method != "POST" {
			t.Fatal("wrong operation")
		}
		session, e := utils.PrivateDecrypt(r.Header.Get("encryptKey"), f.platform)
		data, e2 := io.ReadAll(r.Body)
		plain, e3 := utils.AesECBDecrypt(string(data), session)
		var fields map[string]json.RawMessage
		if e != nil || e2 != nil || e3 != nil || json.Unmarshal([]byte(plain), &fields) != nil || string(fields["requestId"]) != `"R"` || string(fields["merchantId"]) != `"M"` || string(fields["partnerId"]) != `"P"` || fields["hmac"] == nil {
			t.Fatal("invalid merchant request")
		}
		if inspect != nil {
			inspect(fields)
		}
		var hdr = http.Header{}
		hdr.Set("encryptKey", key)
		return &http.Response{StatusCode: 200, Header: hdr, Body: io.NopCloser(bytes.NewReader(body)), Request: r}, nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if calls != 1 {
			t.Errorf("got %d requests, want 1", calls)
		}
	})
	return c
}

func TestTransferContract(t *testing.T) {
	f := newMerchantFixture(t)
	var req = TransferOrder{RequestId: "R", Amount: "100", Currency: "CNY", NotifyUrl: "https://notify.invalid/payout", Payee: TransferPayee{Name: "fixture", BankCardNum: "account"}}
	c := f.withReply(t, TransferSingleOrder, `{"merchantId":"M","partnerId":"P","requestId":"R","status":"SUCCESS"}`, "M#P#R#SUCCESS#", func(fields map[string]json.RawMessage) {
		if string(fields["amount"]) != `"100"` || fields["payee"] == nil {
			t.Fatal("invalid remit amount or receiver")
		}
	})
	if result, err := c.SingleTransfer(&req); err != nil || result.Status != "SUCCESS" || req.MerchantId != "" || req.Hmac != "" {
		t.Fatal("receipt", err)
	}
	for _, status := range []string{"SUCCESS", "FAILED", "CANCEL", "INIT", "REMITING"} {
		raw := `{"merchantId":"M","partnerId":"P","requestId":"R","status":"` + status + `","currency":"CNY","amount":"100","serialNumber":"T"}`
		canonical := "100#CNY#M#P#R#T#" + status + "#"
		c = f.withReply(t, TransferSingleQuery, raw, canonical, func(fields map[string]json.RawMessage) {
			if len(fields) != 4 || fields["payee"] != nil || fields["amount"] != nil {
				t.Fatal("query must only carry identity")
			}
		})
		if result, err := c.QueryTransferDetail(t.Context(), "R", "100"); err != nil || result.Status != status {
			t.Fatal(status, err)
		}
		body, key := f.reply(t, raw, canonical)
		n, err := c.VerifyTransferCallback(body, key)
		terminal := status != "INIT" && status != "REMITING"
		if terminal != (err == nil) || terminal != (n != nil) {
			t.Errorf("invalid notice status %s", status)
		}
		if status == "SUCCESS" {
			c = f.withReply(t, TransferSingleQuery, raw, canonical, nil)
			if res, err := c.QueryTransferDetail(t.Context(), "R", "101"); res != nil || !errors.Is(err, ErrIdentity) {
				t.Error("signed wrong amount accepted")
			}
		}
	}
}

func TestTransferPreflightAndNotice(t *testing.T) {
	f := newMerchantFixture(t)
	var valid = TransferOrder{RequestId: "R", Amount: "1", Currency: "CNY", NotifyUrl: "https://merchant.invalid/notify", Payee: TransferPayee{Name: "name", BankCardNum: "account"}}
	for _, amount := range []string{"", "0", "00", "001", "1.00", "-1", "1e2", strings.Repeat("9", 19)} {
		v := valid
		v.Amount = amount
		if err := ValidateTransfer(v); err == nil {
			t.Errorf("invalid minor units %q", amount)
		}
	}
	for _, change := range []func(*TransferOrder){
		func(r *TransferOrder) { r.NotifyUrl = "http://x.invalid" },
		func(r *TransferOrder) { r.Payee.Name = " " },
		func(r *TransferOrder) { r.Payee.BankCardNum = "" },
		func(r *TransferOrder) { r.Currency = "USD" },
		func(r *TransferOrder) { r.RequestId = "R\tT" },
		func(r *TransferOrder) { r.PartnerId = "other" },
	} {
		v := valid
		change(&v)
		if _, err := f.client.SingleTransfer(&v); err == nil {
			t.Fatal("invalid order accepted")
		}
	}
	for _, tc := range []struct{ raw, source string }{
		{`{"amount":"1","currency":"USD","merchantId":"M","requestId":"R","serialNumber":"T","status":"SUCCESS"}`, "1#USD#M#R#T#SUCCESS#"},
		{`{"amount":"1","currency":"CNY","merchantId":"M","partnerId":"Z","requestId":"R","serialNumber":"T","status":"SUCCESS"}`, "1#CNY#M#Z#R#T#SUCCESS#"},
		{`{"amount":"1","currency":"CNY","merchantId":"M","requestId":"R","status":"SUCCESS"}`, "1#CNY#M#R#SUCCESS#"},
		{`{"amount":"1","currency":"CNY","merchantId":"M","requestId":"R","serialNumber":"T","status":"NEW"}`, "1#CNY#M#R#T#NEW#"},
		{`{"amount":"1","currency":"CNY","merchantId":"M","orderAmount":"1","requestId":"R","serialNumber":"T","status":"SUCCESS"}`, "1#CNY#M#1#R#T#SUCCESS#"},
	} {
		body, key := f.reply(t, tc.raw, tc.source)
		if _, err := f.client.VerifyTransferCallback(body, key); !errors.Is(err, ErrIdentity) {
			t.Error("bad signed notification", err)
		}
	}
}
