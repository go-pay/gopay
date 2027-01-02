package huiju

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func fastpayGateway(t *testing.T, f *fixtureGateway, method, path, version string, reply []byte, inspect func(map[string]string)) *FastpayClient {
	t.Helper()
	calls := 0
	c, err := f.client.WithTransport(queryFixtureTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		var env, data map[string]string
		if r.URL.Path != path || r.Method != "POST" || json.NewDecoder(r.Body).Decode(&env) != nil || env["method"] != method || env["version"] != version || !RsaVerifyMD5(FastpaySignString(env), env["sign"], &f.m.PublicKey) || json.Unmarshal([]byte(env["data"]), &data) != nil {
			t.Fatal("wrong request version, route or signature")
		}
		if inspect != nil {
			inspect(data)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(reply)), Request: r}, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if calls != 1 {
			t.Error("unexpected request count", calls)
		}
	})
	return c
}

const paymentDetail = `{"mch_order_no":"O","jp_order_no":"JP","order_desc":"商品","bank_trx_no":"BANK","order_status":"P1000","org_mch_req_time":"2026-12-01 10:11:12","pay_success_time":"2026-12-01 10:12:13","order_amount":1.20}`

func TestFastpayQueryOriginalKeys(t *testing.T) {
	f := newFixtureGateway(t)
	const when = "2026-12-01 10:11:12"
	for _, req := range []FastpayQueryReq{{OrderNo: "O", OrgReqTime: when}, {JpOrderNo: "JP", OrgReqTime: when}, {OrderNo: "O", JpOrderNo: "JP", OrgReqTime: when}} {
		c := fastpayGateway(t, f, MethodFastpayQuery, "/query", "1.1", f.sign(t, paymentDetail, map[string]string{"resp_code": "SUCCESS"}), func(data map[string]string) {
			_, merchant := data["mch_order_no"]
			_, platform := data["jp_order_no"]
			if data["org_mch_req_time"] != when || data["mch_order_no"] != req.OrderNo || data["jp_order_no"] != req.JpOrderNo || merchant != (req.OrderNo != "") || platform != (req.JpOrderNo != "") || data["order_amount"] != "" {
				t.Error("extra or incorrect payment query fields")
			}
		})
		r, err := c.QueryFastpayDetail(t.Context(), req, "1.20")
		if err != nil || r.Amount != "1.20" || !r.Matches("O", "JP", "1.20") || r.Matches("O", "wrong", "1.20") || r.Matches("O", "JP", "1.21") {
			t.Error("wrong payment evidence", err)
		}
	}
	req := FastpayQueryReq{OrderNo: "O", JpOrderNo: "JP", OrgReqTime: when}
	for _, change := range [][2]string{
		{`"O"`, `"OTHER"`}, {`"JP"`, `"OTHER"`}, {"1.20", "1.21"}, {"10:11:12", "10:11:10"}, {"10:12:13", "24:00:00"}, {`"BANK"`, `""`}, {"P1000", "P9999"},
		{"{", `{"refund_status":100,`}, {"{", `{"status":"02",`}, {"{", `{"err_code":"1",`}, {"order_status", "Order_Status"},
	} {
		raw := f.sign(t, strings.Replace(paymentDetail, change[0], change[1], 1), map[string]string{"resp_code": "SUCCESS"})
		c := fastpayGateway(t, f, MethodFastpayQuery, "/query", "1.1", raw, nil)
		if r, err := c.QueryFastpayDetail(t.Context(), req, "1.20"); err == nil || r != nil {
			t.Error("accepted inconsistent payment", change[0])
		}
	}
	for _, state := range []string{"P2000", "P3000", "P4000", "P5000", "P6000"} {
		raw := `{"mch_order_no":"O","jp_order_no":"JP","order_desc":"商品","org_mch_req_time":"` + when + `","order_status":"` + state + `","order_amount":"1.20"}`
		c := fastpayGateway(t, f, MethodFastpayQuery, "/query", "1.1", f.sign(t, raw, map[string]string{"resp_code": "SUCCESS"}), nil)
		if r, err := c.QueryFastpayDetail(t.Context(), req, "1.20"); err != nil || r.Status != state {
			t.Error("bad state", state, err)
		}
		if _, err := c.VerifyPaymentNotify(t.Context(), f.sign(t, raw, nil), ""); (err != nil) != (state == "P3000") {
			t.Error("notification vs processing", state)
		}
	}
	for _, x := range []FastpayQueryReq{{OrderNo: "O"}, {OrderNo: "O", OrgReqTime: "2026-12-01"}, {OrderNo: "O", OrgReqTime: when + ".013"}, {OrgReqTime: when}, {OrgReqTime: when, OrderNo: "a b"}, {OrgReqTime: when, JpOrderNo: " "}} {
		if !errors.Is(ValidateFastpayQuery(x), ErrInput) {
			t.Error("invalid query accepted")
		}
	}
}

func TestFastpayRefundProof(t *testing.T) {
	f := newFixtureGateway(t)
	req := FastpayRefundReq{RefundOrderNo: "R", RefundAmount: "0.20", OrgOrderNo: "O", OrgReqTime: "2026-12-01 10:11:12", CallbackURL: "https://shop.invalid/refund", FundsAccount: "SETTLED"}
	const created = `{"refund_order_no":"R","refund_amount":"0.20","refund_trx_no":"REF","refund_status":102,"funds_account":"SETTLED"}`
	const success = `{"refund_order_no":"R","refund_amount":0.20,"refund_trx_no":"REF","refund_status":"100","refund_complete_time":"2026-12-01 11:12:13","refund_way":"原路退回","funds_account":"SETTLED"}`
	for _, tc := range []struct {
		data string
		ok   bool
	}{{created, true}, {strings.Replace(created, "SETTLED", "ADVANCE", 1), false}, {strings.Replace(created, "0.20", "0.10", 1), false}, {strings.Replace(created, "REF", "", 1), false}} {
		c := fastpayGateway(t, f, MethodFastpayRefund, "/refund", "1.0", f.sign(t, tc.data, map[string]string{"resp_code": "SUCCESS"}), func(m map[string]string) {
			if m["org_mch_order_no"] != "O" || m["refund_amount"] != "0.20" || m["org_mch_req_time"] != req.OrgReqTime || m["order_amount"] != "" {
				t.Fatal("wrong refund instruction")
			}
		})
		r, err := c.SubmitFastpayRefund(t.Context(), req, "1.20")
		if (err == nil) != tc.ok || (r != nil) != tc.ok {
			t.Error("wrong refund submit", err)
		}
	}
	for _, tc := range []struct {
		body          string
		query, notice bool
	}{
		{success, true, true}, {created, true, false}, {strings.Replace(success, `"100"`, `"101"`, 1), true, true},
		{strings.Replace(success, `"100"`, `"999"`, 1), false, false},
		{strings.Replace(success, "2026-12-01 11:12:13", "", 1), false, false},
		{strings.Replace(success, "SETTLED", "BAD", 1), false, false},
		{strings.Replace(success, "原路退回", "", 1), false, false},
		{strings.Replace(success, "{", `{"err_code":"FAILED",`, 1), false, false},
	} {
		c := fastpayGateway(t, f, MethodFastpayRefundQuery, "/refund", "1.0", f.sign(t, tc.body, map[string]string{"resp_code": "SUCCESS"}), func(data map[string]string) {
			if len(data) != 1 || data["refund_order_no"] != "R" {
				t.Error("refund query sent original order data")
			}
		})
		r, err := c.QueryFastpayRefundDetail(t.Context(), "R", "0.20")
		if (err == nil) != tc.query || (r != nil && (!r.Matches("R", "REF", "0.20") || r.Matches("O", "REF", "0.20"))) {
			t.Error("invalid refund query", err)
		}
		r, err = c.VerifyRefundNotify(t.Context(), f.sign(t, tc.body, nil))
		if (err == nil) != tc.notice || (r != nil && r.Matches("R", "OTHER", "0.20")) {
			t.Error("invalid refund notification")
		}
	}
	for _, amount := range []string{"0.00", "0.19", "1.0", "1.00e0", "10000000000.00"} {
		if err := ValidateFastpayRefund(req, amount); !errors.Is(err, ErrInput) {
			t.Error("invalid original amount accepted")
		}
	}
	for _, amount := range []string{"0.20", "1.00"} {
		if err := ValidateFastpayRefund(req, amount); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := f.client.SubmitFastpayRefund(ctx, req, "1.00"); !errors.Is(err, context.Canceled) {
		t.Error("cancel not propagated")
	}
}

func TestFastpayQueryRejectsUnacceptedEnvelope(t *testing.T) {
	f := newFixtureGateway(t)
	req := FastpayQueryReq{OrderNo: "O", OrgReqTime: "2026-12-01 10:11:12"}
	for _, extra := range []map[string]string{{"resp_code": "FAIL"}, {"resp_code": "UNKNOWN"}, {"resp_code": "SUCCESS", "biz_code": "private-message"}, {"resp_code": "SUCCESS", "version": "1.0"}} {
		c := fastpayGateway(t, f, MethodFastpayQuery, "/query", "1.1", f.sign(t, paymentDetail, extra), nil)
		if r, err := c.QueryFastpayDetail(t.Context(), req, "1.20"); r != nil || err == nil || strings.Contains(err.Error(), "private-message") {
			t.Error("unconfirmed payment or raw error")
		}
	}
}

func TestFastpayQueryPreservesOriginalRequestAndSignedEcho(t *testing.T) {
	f := newFixtureGateway(t)
	const when = "2026-12-01 10:11:12"
	req := FastpayQueryReq{OrderNo: "O", OrgReqTime: when}
	different := strings.Replace(paymentDetail, "10:11:12", "10:11:13", 1)
	newGateway := func(raw string) *FastpayClient {
		return fastpayGateway(t, f, MethodFastpayQuery, "/query", "1.1", f.sign(t, raw, map[string]string{"resp_code": "SUCCESS"}), func(d map[string]string) {
			if d["org_mch_req_time"] != when || d["mch_order_no"] != "O" {
				t.Fatal("changed original query")
			}
		})
	}
	r, err := newGateway(different).Query(req)
	if err != nil || r.Data["org_mch_req_time"] != "2026-12-01 10:11:13" || req.OrgReqTime != when {
		t.Fatal("signed echo lost", err)
	}
	if detail, err := newGateway(different).QueryFastpayDetail(t.Context(), req, "1.20"); detail != nil || !errors.Is(err, ErrIdentity) {
		t.Fatal("time mismatch accepted as full evidence")
	}
	for _, bad := range []string{
		strings.Replace(different, `"O"`, `"OTHER"`, 1),
		strings.Replace(different, "10:11:13", "25:00:00", 1),
		strings.Replace(different, `"mch_order_no":"O",`, "", 1),
	} {
		if r, err := newGateway(bad).Query(req); r != nil || !errors.Is(err, ErrIdentity) {
			t.Fatal("invalid signed response accepted")
		}
	}
}
