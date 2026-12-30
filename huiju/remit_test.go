package huiju

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestRemitV2(t *testing.T) {
	f := newFixtureGateway(t)
	x := RemitRequest{OrderNo: "O", AccountNo: "fixture-card", Name: "fixture-holder", Amount: "1.00", AccountType: "201", Use: "209", Description: "demo"}
	ctx := t.Context()
	receipt := func(sync bool, status string) []byte {
		session := rand.Text()[:16]
		enc, err := RsaEncryptPKCS1(session, &f.m.PublicKey)
		if err != nil {
			t.Fatal(err)
		}
		card, err := AesECBEncrypt(x.AccountNo, session)
		if err != nil {
			t.Fatal(err)
		}
		name, err := AesECBEncrypt(x.Name, session)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := json.Marshal(map[string]string{"merchant_order_no": "O", "paid_amount": "1.00", "receiver_account_no": card, "receiver_name": name, "platform_serial_no": "JP", "fee": "0.00", "complete_time": "2026-10-11 12:13:14", "status": status})
		extra := map[string]string{"sec_key": enc}
		if sync {
			extra["resp_code"] = "SUCCESS"
		}
		return f.sign(t, string(data), extra)
	}
	calls := 0
	c, err := f.client.WithTransport(queryFixtureTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		var env, data map[string]string
		if r.URL.Path != "/remit" || json.NewDecoder(r.Body).Decode(&env) != nil || env["version"] != "2.0" || !RsaVerifyMD5(FastpaySignString(env), env["sign"], &f.m.PublicKey) || json.Unmarshal([]byte(env["data"]), &data) != nil || data["merchant_order_no"] != "O" {
			t.Fatal("invalid signed remit request")
		}
		var raw []byte
		switch env["method"] {
		case "pay.singlePay":
			key, e := RsaDecryptPKCS1(env["sec_key"], f.p)
			card, e1 := AesECBDecrypt(data["receiver_account_no"], key)
			name, e2 := AesECBDecrypt(data["receiver_name"], key)
			if e != nil || e1 != nil || e2 != nil || card != x.AccountNo || name != x.Name || strings.Contains(env["data"], x.Name) || strings.Contains(env["data"], x.AccountNo) || data["is_checked"] != "201" || data["paid_amount"] != "1.00" || data["product_code"] != "BANK_PAY_DAILY_ORDER" {
				t.Fatal("wrong recipient protection, amount or review flag")
			}
			raw = f.sign(t, `{"merchant_order_no":"O","status":"201"}`, map[string]string{"resp_code": "SUCCESS"})
		case "pay.singlePayQuery":
			if len(data) != 1 || env["sec_key"] != "" {
				t.Fatal("query resubmitted recipient")
			}
			raw = receipt(true, "205")
		default:
			t.Fatal("wrong operation")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(raw))), Request: r}, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := c.SubmitRemit(ctx, x); err != nil || got.Status != "201" || got.PlatformNo != "" {
		t.Fatal(err)
	}
	if got, err := c.QueryRemit(ctx, x); err != nil || got.Status != "205" || got.PlatformNo != "JP" {
		t.Fatal(err)
	}
	notice := receipt(false, "205")
	if got, err := c.VerifyRemitNotify(ctx, notice, x); err != nil || got.Amount != "1.00" {
		t.Fatal(err)
	}
	for _, alter := range []func(*RemitRequest){
		func(v *RemitRequest) { v.AccountNo = "other" }, func(v *RemitRequest) { v.Name = "other" }, func(v *RemitRequest) { v.Amount = "2.00" }, func(v *RemitRequest) { v.OrderNo = "other" }, func(v *RemitRequest) { v.TradeMerchant = "other" },
	} {
		bad := x
		alter(&bad)
		if got, err := c.VerifyRemitNotify(ctx, notice, bad); err == nil || got != nil {
			t.Fatal("unexpected instruction mismatch")
		}
	}
	for _, bad := range [][]byte{receipt(true, "205"), receipt(false, "201"), receipt(false, "unknown"), f.sign(t, `{"merchant_order_no":"O","status":"205"}`, nil)} {
		if got, err := c.VerifyRemitNotify(ctx, bad, x); err == nil || got != nil {
			t.Fatal("invalid terminal receipt")
		}
	}
	if calls != 2 {
		t.Fatal("unexpected network requests")
	}
}
func TestRemitDoesNotRetryOrLogRecipient(t *testing.T) {
	f := newFixtureGateway(t)
	x := RemitRequest{OrderNo: "PAY_TEST", AccountNo: "fixture-card", Name: "fixture-holder", Amount: "1.00", AccountType: "204", Use: "209", Description: "demo", CallbackURL: "https://fixture.invalid/notify"}
	calls := 0
	c, err := f.client.WithTransport(queryFixtureTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			return nil, errors.New(x.AccountNo)
		}
		raw := f.sign(t, "{}", map[string]string{"resp_code": "FAIL", "biz_code": "JS100006"})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(raw))), Request: r}, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.SubmitRemit(t.Context(), x); err == nil || calls != 0 {
		t.Fatal("corporate payment without branch")
	}
	x.Branch = "BRANCH"
	if _, err := c.SubmitRemit(t.Context(), x); err == nil || strings.Contains(err.Error(), x.AccountNo) || calls != 1 {
		t.Fatal("unexpected transport outcome")
	}
	var code *RemitError
	if _, err := c.QueryRemit(t.Context(), x); !errors.As(err, &code) || code.BusinessCode != "JS100006" || calls != 2 {
		t.Fatal("lost signed business refusal", err)
	}
}
