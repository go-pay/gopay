package shouxinyi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/go-pay/gopay"
	"github.com/go-pay/gopay/shouxinyi/utils"
)

const balanceWhen = "2026-11-05 16:02:03"
const balanceJSON = `{"merchantId":"M","dateTime":"2026-11-05 16:02:03","status":"SUCCESS","accountList":[{"currency":"CNY","balance":100,"availableBalance":98,"transitFund":2}]}`
const balanceSource = "98#100#CNY#2#2026-11-05 16:02:03#M#SUCCESS#"

func TestMerchantBalance(t *testing.T) {
	f := newMerchantFixture(t)
	req := BalanceRequest{RequestId: "R", Currency: "CNY", AccountType: "fundAccount", DateTime: balanceWhen}
	c := f.withReply(t, BalanceQuery, balanceJSON, balanceSource, func(data map[string]json.RawMessage) {
		if len(data) != 7 || string(data["dateTime"]) != `"2026-11-05 16:02:03"` || string(data["accountType"]) != `"fundAccount"` {
			t.Fatal("wrong balance request")
		}
		f.checkSignature(t, data, "fundAccount#CNY#2026-11-05 16:02:03#M#P#R#")
	})
	r, err := c.QueryBalance(t.Context(), req)
	if err != nil || r.RequestId != "" || r.AccountType != "" || r.AccountList[0].Balance != "100" || r.AccountList[0].AvailableBalance != "98" || r.AccountList[0].TransitFund != "2" {
		t.Fatal("incorrect account fields", err)
	}
	signed := func(raw, source string) (*BalanceResult, error) {
		body, key := f.reply(t, raw, source)
		return c.VerifyBalanceResponse(body, key, req)
	}
	echo := strings.Replace(balanceJSON, "{", `{"accountType":"fundAccount","partnerId":"P","requestId":"R",`, 1)
	source := "98#100#CNY#2#fundAccount#" + balanceWhen + "#M#P#R#SUCCESS#"
	if v, err := signed(echo, source); err != nil || v.AccountType != "fundAccount" || v.RequestId != "R" {
		t.Fatal("wrong optional echo", err)
	}
	large := strings.Repeat("9", 21)
	if v, err := signed(strings.Replace(balanceJSON, "100", large, 1), strings.Replace(balanceSource, "100", large, 1)); err != nil || v.AccountList[0].Balance.String() != large {
		t.Error("large integer rounded", err)
	}
	for i, tc := range [][2]string{
		{strings.Replace(echo, "fundAccount", "allAccount", 1), strings.Replace(source, "fundAccount", "allAccount", 1)},
		{strings.Replace(echo, `"R"`, `"OTHER"`, 1), strings.Replace(source, "#R#", "#OTHER#", 1)},
		{strings.Replace(echo, `"P"`, `"Q"`, 1), strings.Replace(source, "#P#", "#Q#", 1)},
		{strings.Replace(balanceJSON, `"M"`, `"X"`, 1), strings.Replace(balanceSource, "#M#", "#X#", 1)},
		{strings.Replace(balanceJSON, "CNY", "JPY", 1), strings.Replace(balanceSource, "CNY", "JPY", 1)},
		{strings.Replace(balanceJSON, "SUCCESS", "ERROR", 1), strings.Replace(balanceSource, "SUCCESS", "ERROR", 1)},
		{strings.Replace(balanceJSON, `"transitFund":2`, `"transitFund":null`, 1), strings.Replace(balanceSource, "#2#", "#", 1)},
		{strings.Replace(balanceJSON, "100", "100.0", 1), balanceSource},
		{strings.Replace(balanceJSON, "100", "99", 1), balanceSource},
		{strings.Replace(balanceJSON, "balance", "Balance", 1), "100#98#CNY#2#" + balanceWhen + "#M#SUCCESS#"},
		{strings.Replace(balanceJSON, "{", `{"amount":"7",`, 1), "98#100#CNY#2#7#" + balanceWhen + "#M#SUCCESS#"},
		{balanceJSON, ""},
	} {
		if v, err := signed(tc[0], tc[1]); err == nil || v != nil {
			t.Error("bad balance accepted", i)
		}
	}
	req.RequestId = ""
	built, err := c.BuildBalanceRequest(t.Context(), req)
	if err != nil || built.Header.Values("requestId") != nil {
		t.Fatal("unexpected header", err)
	}
	fields := f.balanceBody(t, built)
	if fields["requestId"] != nil {
		t.Error("invented body requestId")
	}
	f.checkSignature(t, fields, "fundAccount#CNY#2026-11-05 16:02:03#M#P#")
	if _, err := c.BuildRequest(t.Context(), BalanceQuery, &QueryOrder{}); !errors.Is(err, ErrInput) {
		t.Error("weakened generic request contract")
	}
}

func (f *merchantFixture) balanceBody(t *testing.T, r *http.Request) map[string]json.RawMessage {
	t.Helper()
	defer r.Body.Close()
	raw, e1 := io.ReadAll(r.Body)
	session, e2 := utils.PrivateDecrypt(r.Header.Get("encryptKey"), f.platform)
	plain, e3 := utils.AesECBDecrypt(string(raw), session)
	var data map[string]json.RawMessage
	if e1 != nil || e2 != nil || e3 != nil || json.Unmarshal([]byte(plain), &data) != nil {
		t.Fatal("unreadable balance body")
	}
	return data
}

func TestAccountSnapshot(t *testing.T) {
	f := newMerchantFixture(t)
	const raw = `{"merchantId":"M","partnerId":"P","snapshotDate":"2026-11-04","currency":"JPY","queryAccountType":"allAccount","snapshotBalance":-20,"responseTime":"2026-11-05 16:02:03","queryStatus":"SUCCESS"}`
	const src = "JPY#M#P#allAccount#SUCCESS#2026-11-05 16:02:03#-20#2026-11-04#"
	x := AccountSnapshotRequest{Currency: "JPY", SnapshotDate: "2026-11-04", RequestTime: balanceWhen}
	var body []byte
	var key string
	c := f.client
	c.SetHTTPClient(&http.Client{Transport: shouxinyiRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != "https://fixture.invalid/member/queryAccountSnapshot" || r.Header.Values("requestId") != nil {
			t.Fatal("wrong snapshot request")
		}
		data := f.balanceBody(t, r)
		if len(data) != 7 || data["requestId"] != nil || data["accountType"] != nil || string(data["queryAccountType"]) != `"allAccount"` {
			t.Error("snapshot fields")
		}
		f.checkSignature(t, data, "JPY#M#P#allAccount#2026-11-05 16:02:03#2026-11-04#")
		h := http.Header{}
		h.Set("encryptKey", key)
		return &http.Response{StatusCode: 200, Header: h, Body: io.NopCloser(bytes.NewReader(body)), Request: r}, nil
	})})
	body, key = f.reply(t, raw, src)
	got, err := c.QueryAccountSnapshot(t.Context(), x)
	if err != nil || got.SnapshotBalance != "-20" || got.Currency != "JPY" || x.QueryAccountType != "" {
		t.Fatal("invalid snapshot", err)
	}
	for _, tc := range [][2]string{{"JPY", "CNY"}, {"2026-11-04", "2026-11-03"}, {"allAccount", "fundAccount"}, {"-20", "-1.5"}, {"SUCCESS", "ERROR"}, {"16:02:03", "25:05:30"}} {
		body, key = f.reply(t, strings.Replace(raw, tc[0], tc[1], 1), strings.Replace(src, tc[0], tc[1], 1))
		if v, err := c.QueryAccountSnapshot(t.Context(), x); v != nil || !errors.Is(err, ErrIdentity) {
			t.Error("wrong snapshot accepted", tc[0], err)
		}
	}
	body, key = f.reply(t, raw, "")
	if _, err := c.QueryAccountSnapshot(t.Context(), x); !errors.Is(err, gopay.VerifySignatureErr) {
		t.Error("unsigned snapshot")
	}
	body, key = f.reply(t, strings.Replace(raw, "-20", "true", 1), strings.Replace(src, "-20", "true", 1))
	if got, err := c.QueryAccountSnapshot(t.Context(), x); got != nil || err == nil {
		t.Fatal("signed boolean treated as a balance")
	}
}

func TestTransferBalance(t *testing.T) {
	f := newMerchantFixture(t)
	const raw = `{"merchantId":"M","requestId":"R","partnerId":"P","dateTime":"2026-11-05 16:02:03","status":"SUCCESS","availableTransferBalance":"100"}`
	const src = "100#2026-11-05 16:02:03#M#P#R#SUCCESS#"
	for i, tc := range []struct {
		body, source string
		ok           bool
	}{
		{raw, src, true},
		{strings.Replace(raw, `"100"`, "0", 1), strings.Replace(src, "100", "0", 1), true},
		{strings.Replace(raw, "100", "100.00", 1), strings.Replace(src, "100", "100.00", 1), false},
		{strings.Replace(raw, "availableTransferBalance", "accountList", 1), src, false},
		{strings.Replace(raw, "{", `{"amount":"1",`, 1), "1#" + src, false},
		{strings.Replace(raw, `"R"`, `"X"`, 1), strings.Replace(src, "#R#", "#X#", 1), false},
		{strings.Replace(raw, "SUCCESS", "FAILED", 1), strings.Replace(src, "SUCCESS", "FAILED", 1), false},
	} {
		c := f.withReply(t, TransferBalanceQuery, tc.body, tc.source, func(data map[string]json.RawMessage) { f.checkSignature(t, data, "M#P#R#") })
		v, err := c.QueryTransferBalance(t.Context(), "R")
		if tc.ok != (err == nil) || tc.ok != (v != nil) {
			t.Error("wrong transfer balance", i, err)
		}
	}
}

func TestBalancePreflight(t *testing.T) {
	c := newMerchantFixture(t).client
	for _, x := range []BalanceRequest{{}, {Currency: "CNY", DateTime: "2026-02-30 00:00:00"}, {Currency: "XYZ", DateTime: balanceWhen}, {Currency: "CNY", AccountType: "other", DateTime: balanceWhen}, {Currency: "CNY", RequestId: "A B", DateTime: balanceWhen}} {
		if _, err := c.QueryBalance(t.Context(), x); !errors.Is(err, ErrInput) {
			t.Error("invalid request admitted")
		}
	}
	for _, d := range []string{"2026-02-29", "2026-11-05", "2026-11-06", "2026-04-31", ""} {
		if _, err := c.QueryAccountSnapshot(t.Context(), AccountSnapshotRequest{Currency: "CNY", SnapshotDate: d, RequestTime: balanceWhen}); !errors.Is(err, ErrInput) {
			t.Error("invalid date accepted")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.QueryBalance(ctx, BalanceRequest{Currency: "CNY", DateTime: balanceWhen}); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	if _, err := c.QueryTransferBalance(ctx, "R"); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
}
