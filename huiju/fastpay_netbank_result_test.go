package huiju

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestNetbankQueryProductAndVersion(t *testing.T) {
	f := newFixtureGateway(t)
	long := strings.Repeat("X", 32)
	const when = "2026-12-01 10:11:12"
	for _, tc := range []struct{ merchant, platform, product, version string }{
		{"O", "", "NET_B2C", "1.1"}, {"", "JP", "NET_B2B", "1.1"}, {long, "JP", "NET_B2C", "1.1"}, {long, "", "NET_B2C", "1.0"},
	} {
		want := tc.merchant
		if want == "" {
			want = "O"
		}
		req := NetbankQueryReq{OrderNo: tc.merchant, OrgReqTime: when, JpOrderNo: tc.platform}
		data := strings.Replace(paymentDetail, `"O"`, `"`+want+`"`, 1)
		data = strings.Replace(data, "{", `{"product_type":"`+tc.product+`","bank_code":"ICBC",`, 1)
		raw := f.sign(t, data, map[string]string{"resp_code": "SUCCESS", "version": tc.version})
		c := fastpayGateway(t, f, MethodNetbankQuery, "/query", tc.version, raw, func(sent map[string]string) {
			id := tc.merchant
			if tc.version == "1.1" && len(id) > 15 {
				id = ""
			}
			_, ok := sent["mch_order_no"]
			if sent["mch_order_no"] != id || ok != (id != "") || sent["jp_order_no"] != tc.platform || sent["org_mch_req_time"] != when {
				t.Fatal("wrong netbank locator")
			}
		})
		if tc.version == "1.0" {
			if _, err := c.NetbankQueryV10(req); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if r, err := c.QueryNetbankDetail(t.Context(), req, "1.20", tc.product); err != nil || r.OrderNo != want || r.ProductType != tc.product {
			t.Fatal("query failed", err)
		}
		notice := f.sign(t, data, nil)
		if v, err := c.VerifyNetbankPaymentNotify(t.Context(), notice, tc.product); err != nil || !v.Matches("", "JP", "1.20") {
			t.Fatal("valid netbank notification rejected", err)
		}
		if v, err := c.VerifyPaymentNotify(t.Context(), notice, ""); err == nil || v != nil {
			t.Fatal("netbank receipt accepted as fastpay")
		}
	}
	for _, bad := range []NetbankQueryReq{{OrderNo: long, OrgReqTime: when}, {OrderNo: "X"}, {JpOrderNo: strings.Repeat("J", 36), OrgReqTime: when}, {OrgReqTime: when}} {
		if ValidateNetbankQuery(bad) == nil {
			t.Error("invalid netbank query")
		}
	}
	for _, e := range []string{`"product_type":"NET_B2B","bank_code":"ABC"`, `"product_type":"NET_B2C"`, `"bank_code":"CIB"`} {
		data := strings.Replace(paymentDetail, "{", "{"+e+",", 1)
		c := fastpayGateway(t, f, MethodNetbankQuery, "/query", "1.1", f.sign(t, data, map[string]string{"resp_code": "SUCCESS"}), nil)
		if v, err := c.QueryNetbankDetail(t.Context(), NetbankQueryReq{OrderNo: "O", OrgReqTime: when}, "1.20", NetbankB2C); err == nil || v != nil {
			t.Error("wrong netbank query product accepted")
		}
		if v, err := c.VerifyNetbankPaymentNotify(t.Context(), f.sign(t, data, nil), NetbankB2C); err == nil || v != nil {
			t.Error("wrong notification product accepted")
		}
	}
}

func TestNetbankRefundRoutes(t *testing.T) {
	f := newFixtureGateway(t)
	req := NetbankRefundReq{RefundOrderNo: "R", RefundAmount: "0.10", OrgOrderNo: "O", OrgReqTime: "2026-12-01 10:11:12", CallbackURL: "https://shop.invalid/notify"}
	const created = `{"refund_status":"102","refund_order_no":"R","refund_amount":"0.10","refund_trx_no":"REF"}`
	const final = `{"refund_status":"100","refund_order_no":"R","refund_amount":"0.10","refund_trx_no":"REF","refund_complete_time":"2026-12-01 11:01:01"}`
	query := strings.Replace(final, "{", `{"refund_way":"原路退回",`, 1)
	c := fastpayGateway(t, f, "netPay.refund", "/refund", "1.0", f.sign(t, created, map[string]string{"resp_code": "SUCCESS"}), func(data map[string]string) {
		if data["refund_order_no"] != "R" || data["org_mch_order_no"] != "O" || data["refund_amount"] != "0.10" {
			t.Fatal("wrong netbank refund parameters")
		}
	})
	if r, err := c.SubmitNetbankRefund(t.Context(), req, "1.00"); err != nil || r.Status != "102" {
		t.Error("netbank refund submit", err)
	}
	c = fastpayGateway(t, f, "refund.query", "/refund", "1.0", f.sign(t, query, map[string]string{"resp_code": "SUCCESS"}), nil)
	if r, err := c.QueryNetbankRefundDetail(t.Context(), "R", "0.10"); err != nil || !r.Matches("R", "REF", "0.10") {
		t.Error("netbank refund query", err)
	}
	if n, err := c.VerifyNetbankRefundNotify(t.Context(), f.sign(t, final, nil)); err != nil || n.Status != "100" {
		t.Error("netbank refund notice", err)
	}
	if n, err := c.VerifyRefundNotify(t.Context(), f.sign(t, final, nil)); n != nil || err == nil {
		t.Error("netbank refund notice accepted as fastpay")
	}
	for _, bad := range []string{created, query, strings.Replace(final, "100", "102", 1)} {
		if n, err := c.VerifyNetbankRefundNotify(t.Context(), f.sign(t, bad, nil)); n != nil || err == nil {
			t.Error("inconsistent netbank refund notice")
		}
	}
}

type netbankSigner struct {
	FastpaySecurity
	mode string
}

func (s netbankSigner) SealFastpay(ctx context.Context, method, version string, data map[string]any, private map[string]string) (map[string]string, error) {
	if s.mode == "error" {
		return nil, errors.New("private-bank-message")
	}
	fields, err := s.FastpaySecurity.SealFastpay(ctx, method, version, data, private)
	if err != nil {
		return nil, err
	}
	switch s.mode {
	case "wrong-route":
		fields["method"] = MethodFastpayQuery
	case "wrong-data":
		fields["data"] = strings.Replace(fields["data"], "1.20", "2.00", 1)
	case "extra":
		fields["private"] = "other"
	case "plain":
		fields["sec_key"] = "raw"
	}
	return fields, nil
}

func TestNetbankFormAndSignatureBoundaries(t *testing.T) {
	f := newFixtureGateway(t)
	order := NetbankPrePayReq{OrderNo: "O", ReqTime: "2026-12-01 10:11:12", Amount: "1.20", PayWayCode: "ICBC_NET_B2C", CallbackURL: "https://shop.invalid/pay", PageURL: "https://shop.invalid/done", OrderDesc: "商品", CallbackParam: "REF"}
	res, err := f.client.NetbankPrePayParams(order)
	if err != nil || res.GatewayURL != "https://gateway.invalid/netpay" || !RsaVerifyMD5(FastpaySignString(res.Params), res.Params["sign"], &f.m.PublicKey) {
		t.Fatal("wrong signed bank form", err)
	}
	var data map[string]string
	if json.Unmarshal([]byte(res.Params["data"]), &data) != nil || data["callback_param"] != "REF" || res.Params["version"] != "1.0" {
		t.Fatal("wrong form fields")
	}
	for _, change := range []func(*NetbankPrePayReq){
		func(v *NetbankPrePayReq) { v.CallbackParam = strings.Repeat("c", 51) },
		func(v *NetbankPrePayReq) { v.PageURL = "http://example.invalid" },
		func(v *NetbankPrePayReq) { v.PayWayCode = "UNKNOWN" },
		func(v *NetbankPrePayReq) { v.OrderNo = strings.Repeat("A", 33) },
		func(v *NetbankPrePayReq) { v.CallbackURL += "?order=1" },
		func(v *NetbankPrePayReq) { v.OrderDesc = "x#y" },
		func(v *NetbankPrePayReq) { v.OrderDesc = "x\ry" },
	} {
		v := order
		change(&v)
		if _, err := f.client.NetbankPrePayParams(v); err == nil {
			t.Error("unsafe network form accepted")
		}
	}
	inner := f.client.security
	for _, mode := range []string{"error", "wrong-route", "wrong-data", "extra", "plain"} {
		f.client.security = netbankSigner{inner, mode}
		if v, err := f.client.NetbankPrePayParams(order); v != nil || err == nil || strings.Contains(err.Error(), "private-bank-message") {
			t.Error("untrusted signer result", mode)
		}
	}
	f.client.signType = "3"
	if _, err := f.client.NetbankPrePayParams(order); !errors.Is(err, ErrInput) {
		t.Error("wrong bank product algorithm")
	}
	if _, err := f.client.SubmitNetbankRefund(t.Context(), NetbankRefundReq{}, "1.20"); !errors.Is(err, ErrInput) {
		t.Error("wrong refund algorithm")
	}
	if _, err := f.client.QueryNetbankRefundDetail(t.Context(), "R", "1.20"); !errors.Is(err, ErrInput) {
		t.Error("wrong lookup algorithm")
	}
}
