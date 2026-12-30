package huifu

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"strings"
	"testing"

	"github.com/go-pay/gopay"
)

func quickpayFixture() gopay.BodyMap {
	return gopay.BodyMap{
		"req_date": "20261201", "req_seq_id": "REQ", "huifu_id": "SHOP", "user_huifu_id": "USER", "card_bind_id": "CARD", "trans_amt": "1.20",
		"notify_url": "https://shop.invalid/sms", "nucc_data": gopay.BodyMap{"goods_short_name": "图书"},
		"terminal_device_data": `{"device_type":"4","device_ip":"192.0.2.1"}`,
		"risk_check_data":      gopay.BodyMap{"ip_addr": "192.0.2.1"},
	}
}

const quickSMSData = `{"resp_code":"00000100","resp_desc":"pending","req_date":"20261201","req_seq_id":"REQ","hf_seq_id":"APPLY","huifu_id":"SHOP","user_huifu_id":"USER","card_bind_id":"CARD","trans_amt":"1.20","trans_type":"QUICK_PAY_APPLY","sms_send_stat":"P"}`
const quickConfirmationData = `{"resp_code":"00000100","resp_desc":"pending","req_date":"20261201","req_seq_id":"REQ","hf_seq_id":"PAY","user_huifu_id":"USER","trans_amt":"1.20","trans_type":"QUICK_PAY","trans_stat":"P"}`
const quickQueryData = `{"resp_code":"00000000","huifu_id":"SHOP","org_req_date":"20261201","org_req_seq_id":"REQ","org_hf_seq_id":"PAY","trans_amt":"1.20","trans_stat":"S","pay_type":"QUICK_PAY","fee_amt":"0.10"}`

func TestV3QuickpaySMSAndConfirmation(t *testing.T) {
	f := newResponseFixture(t)
	bm := quickpayFixture()
	before, _ := json.Marshal(bm)
	order, err := ValidateQuickpaySmsSend(bm)
	if err != nil || order.OrderType != "P" || order.CardBindID != "CARD" {
		t.Fatal("invalid preflight", err)
	}
	public, _ := json.Marshal(order)
	if strings.Contains(string(public), "USER") || strings.Contains(string(public), "CARD") {
		t.Error("card identifier exposed")
	}
	c := f.withGateway(t, "/v3/trade/onlinepayment/quickpay/smssend", quickSMSData, func(b map[string]any) {
		if len(b) != 11 || b["order_type"] != "P" || b["req_seq_id"] != "REQ" || b["trans_amt"] != "1.20" ||
			b["card_bind_id"] != "CARD" || b["nucc_data"] != `{"goods_short_name":"图书"}` || b["terminal_device_data"] != bm["terminal_device_data"] {
			t.Error("unexpected SMS fields")
		}
	})
	ack, err := c.V3QuickpaySmsSend(t.Context(), bm)
	if err != nil || ack.DataString("sms_send_stat") != "P" {
		t.Fatal("SMS response", err)
	}
	after, _ := json.Marshal(bm)
	if string(before) != string(after) {
		t.Error("mutated request")
	}
	cfg := f.config
	cfg.RsaMerchantPrivateKey = ""
	cfg.HuifuID = "SHOP"
	verifier, err := NewVerifier(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if proof, err := verifier.VerifyQuickpaySMS(ack.Raw, order); err != nil || proof.DataString("hf_seq_id") != "APPLY" {
		t.Fatal("public key verification", err)
	}
	c = f.withGateway(t, "/v3/trade/onlinepayment/quickpay/pay", quickConfirmationData, func(b map[string]any) {
		if len(b) != 5 || b["req_seq_id"] != "REQ" || b["req_date"] != "20261201" || b["huifu_id"] != "SHOP" || b["sms_code"] != "012345" ||
			b["notify_url"] != "https://shop.invalid/pay" {
			t.Error("confirmation sent unrelated fields")
		}
	})
	r, err := c.V3QuickpayPay(t.Context(), order, ack.Raw, "012345", "https://shop.invalid/pay")
	if err != nil || r.DataString("hf_seq_id") != "PAY" || r.DataString("trans_stat") != "P" {
		t.Fatal("confirmation", err)
	}
	for _, v := range [][2]string{{"P", "S"}, {"1.20", "1.21"}, {"USER", "OTHER"}, {"QUICK_PAY", "QUICK_PAY_APPLY"}, {"REQ", "OTHER"}, {"20261201", "20261202"}, {`"user_huifu_id":"USER",`, ""}} {
		raw := strings.Replace(quickConfirmationData, `"`+v[0]+`"`, `"`+v[1]+`"`, 1)
		if raw == quickConfirmationData {
			raw = strings.Replace(quickConfirmationData, v[0], v[1], 1)
		}
		c = f.withGateway(t, QuickpayPayPath, raw, nil)
		if x, err := c.V3QuickpayPay(t.Context(), order, ack.Raw, "123456", ""); x != nil || err == nil {
			t.Error("wrong payment evidence", v[0])
		}
	}
}

func TestV3QuickpayRejectsUnboundSMSBeforePayment(t *testing.T) {
	f := newResponseFixture(t)
	f.SetHttpClient(&http.Client{Transport: huifuRoundTripFunc(func(*http.Request) (*http.Response, error) { t.Fatal("unverified SMS used to pay"); return nil, nil })})
	order, _ := ValidateQuickpaySmsSend(quickpayFixture())
	verified := f.reply(t, quickSMSData)
	for _, change := range [][2]string{
		{"1.20", "1.21"}, {"USER", "OTHER"}, {"CARD", "OTHER"}, {"SHOP", "OTHER"}, {"REQ", "OTHER"}, {"20261201", "20261202"},
		{`"P"`, `"S"`}, {`"P"`, `"F"`}, {"00000100", "DECLINED"}, {"QUICK_PAY_APPLY", "QUICK_PAY"},
		{`"trans_amt":"1.20",`, ""}, {`"user_huifu_id":"USER",`, ""}, {`"card_bind_id":"CARD",`, ""},
		{"{", `{"trans_stat":"S",`}, {"{", `{"order_type":"R",`}, {"{", `{"huifu_id":"SHOP",`},
	} {
		raw := f.reply(t, strings.Replace(quickSMSData, change[0], change[1], 1))
		if v, err := f.V3QuickpayPay(t.Context(), order, raw, "012345", ""); v != nil || err == nil {
			t.Error("bad SMS confirmation", change[0])
		}
	}
	for _, code := range []string{"", "12345", "1234567", " 12345", "1xxxxx", "１２３４５６"} {
		if _, err := f.V3QuickpayPay(t.Context(), order, verified, code, ""); err == nil {
			t.Error("invalid SMS code")
		}
	}
	if _, err := f.V3QuickpayPay(t.Context(), order, verified, "123456", "http://shop.invalid"); err == nil {
		t.Error("insecure notify URL")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := f.V3QuickpayPay(ctx, order, verified, "123456", ""); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	if _, err := f.V3QuickpayPay(t.Context(), order, bytes.Replace(verified, []byte("APPLY"), []byte("OTHER"), 1), "123456", ""); err == nil {
		t.Error("unsigned modification accepted")
	}
}

func TestV3QuickpayRequestFields(t *testing.T) {
	bm := quickpayFixture()
	for k := range bm {
		fields := maps.Clone(bm)
		delete(fields, k)
		if _, err := ValidateQuickpaySmsSend(fields); err == nil {
			t.Error("missing field", k)
		}
	}
	for _, tc := range []struct {
		key string
		v   any
	}{
		{"req_date", "20260229"}, {"req_seq_id", 1}, {"huifu_id", nil}, {"card_bind_id", "   "}, {"user_huifu_id", strings.Repeat("x", 33)},
		{"trans_amt", "0.00"}, {"trans_amt", "1.2"}, {"trans_amt", 1.2}, {"order_type", "X"}, {"fee_flag", "3"}, {"delay_acct_flag", "1"}, {"time_expire", "20261201250101"},
		{"notify_url", "http://shop.invalid"}, {"remark", strings.Repeat("字", 1025)}, {"nucc_data", `{"goods_short_name":""}`}, {"nucc_data", `{"goods_short_name":"a","goods_short_name":"b"}`},
		{"terminal_device_data", `{"device_type":"4"}`}, {"terminal_device_data", `{"device_type":"5","device_ip":"192.0.2.1"}`},
		{"risk_check_data", `{"ip_addr":"invalid"}`}, {"risk_check_data", `{"longitude":"+101"}`}, {"risk_check_data", `{"longitude":"-180.1","latitude":"20"}`},
		{"risk_check_data", `{"longitude":"0","latitude":"0.0000011"}`}, {"sms_code", "S"}, {"extend_infos", gopay.BodyMap{"other": 1}}, {"unknown", "x"},
	} {
		if _, err := ValidateQuickpaySmsSend(maps.Clone(bm).Set(tc.key, tc.v)); err == nil {
			t.Error("invalid field", tc.key)
		}
	}
	for _, v := range []string{`{"longitude":"-180.0","latitude":"+90.0"}`, `{"ip_addr":"192.0.2.10"}`, `{"base_station":"46000000000000"}`} {
		o, err := ValidateQuickpaySmsSend(maps.Clone(bm).Set("risk_check_data", v).Set("order_type", "R"))
		if err != nil || o.OrderType != "R" {
			t.Error("valid risk input or recharge", err)
		}
	}
}
