package huiju

import (
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"strings"
	"testing"
)

func prepayFixture(product string) BodyMap {
	return BodyMap{"p2_OrderNo": "ORDER", "p3_Amount": "1.00", "p4_Cur": "1", "p5_ProductName": "商品", "q1_FrpCode": product, "qa_TradeMerchantNo": "REPORT"}
}

func TestAggregateProductFields(t *testing.T) {
	for _, tc := range []struct {
		product string
		extra   BodyMap
	}{
		{"WEIXIN_NATIVE", BodyMap{"q4_IsShowPic": "1", "qk_DisablePayModel": "no_credit"}},
		{"ALIPAY_NATIVE", BodyMap{"q4_IsShowPic": "1", "qk_DisablePayModel": "credit_group"}},
		{"WEIXIN_GZH", BodyMap{"q5_OpenId": "OPEN", "q7_AppId": "APP"}},
		{"WEIXIN_XCX", BodyMap{"q5_OpenId": "OPEN", "q7_AppId": "APP"}},
		{"WEIXIN_APP", BodyMap{"q7_AppId": "APP"}},
		{"WEIXIN_APPMAX", BodyMap{"q7_AppId": "APP", "qn_SpecialInfo": `{"logo_url":"https://images.invalid/logo.png"}`}},
		{"WEIXIN_H5MAX", BodyMap{"q7_AppId": "APP"}},
		{"WEIXIN_CARD", BodyMap{"q6_AuthCode": "1234", "q8_TerminalNo": "TERMINAL", "ql_TerminalIp": "192.0.2.1"}},
		{"ALIPAY_CARD", BodyMap{"q6_AuthCode": "1234", "q8_TerminalNo": "TERM", "ql_TerminalIp": "2001:db8::1"}},
		{"JD_CARD", BodyMap{"q6_AuthCode": "1234"}},
		{"ALIPAY_FWC", BodyMap{"qb_buyerId": "2088" + strings.Repeat("0", 12), "qn_SpecialInfo": `{"trade_component_order_id":"ORDER"}`}},
		{"ALIPAY_H5", BodyMap{"q9_TransactionModel": "MODEL3", "qh_HbFqNum": "3", "qi_FqSellerPercen": "0"}},
		{"UNIONPAY_APP", BodyMap{"qn_SpecialInfo": `{"unionpay_Ebankcode":"ICBC"}`}},
		{"UNIONPAY_SYT", BodyMap{"qk_DisablePayModel": "no_credit"}},
		{"UNIONPAY_H5", BodyMap{"p8_ReturnUrl": "https://merchant.invalid/back"}},
		{"UNIONPAY_WXMP", BodyMap{"q7_AppId": "APP", "p8_ReturnUrl": "/pages/pay/result?a=1", "qm_ContractId": "TOKEN", "qn_SpecialInfo": `{"scene_info":"03","discount_code":"D"}`}},
		{"UNIONPAY_JFQCOM", BodyMap{"qn_SpecialInfo": `{"limit_num":"3,6,9","supp_bank_name":"ABC,ICBC","front_url":"https://merchant.invalid/return"}`}},
		{"UNIONPAY_JFQMCH", BodyMap{"qn_SpecialInfo": `{"user_ip":"192.0.2.1"}`}},
	} {
		bm := prepayFixture(tc.product)
		maps.Copy(bm, tc.extra)
		before := maps.Clone(bm)
		if err := ValidateAggregatePrepay("M", bm); err != nil || !maps.Equal(before, bm) {
			t.Error("invalid product", tc.product, err)
		}
	}
	for _, product := range []string{"WEIXIN_APP", "WEIXIN_APPMAX", "WEIXIN_H5MAX", "UNIONPAY_WXMP", "WEIXIN_GZH", "WEIXIN_XCX", "WEIXIN_CARD", "ALIPAY_CARD", "JD_CARD", "UNIONPAY_CARD", "QQ_CARD", "ALIPAY_FWC", "UNKNOWN", ""} {
		if err := ValidateAggregatePrepay("M", prepayFixture(product)); err == nil {
			t.Error("missing required fields", product)
		}
	}
}

func TestAggregateInvalidFieldsStayOffline(t *testing.T) {
	c := New("M", "fixture-secret", true)
	c.SetHTTPClient(&http.Client{Transport: queryFixtureTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("invalid product reached network")
		return nil, nil
	})})
	for _, tc := range []struct{ product, key, value string }{
		{"ALIPAY_NATIVE", "p8_ReturnUrl", "https://merchant.invalid"}, {"UNIONPAY_H5", "p8_ReturnUrl", "http://merchant.invalid"},
		{"UNIONPAY_WXMP", "p8_ReturnUrl", "pages/../return"}, {"UNIONPAY_WXMP", "p8_ReturnUrl", "javascript:bad"},
		{"WEIXIN_NATIVE", "q4_IsShowPic", "0"}, {"WEIXIN_NATIVE", "q6_AuthCode", "123"}, {"WEIXIN_NATIVE", "qa_TradeMerchantNo", " T"},
		{"WEIXIN_NATIVE", "q5_OpenId", strings.Repeat("O", 101)}, {"WEIXIN_NATIVE", "q7_AppId", strings.Repeat("A", 51)},
		{"WEIXIN_NATIVE", "q8_TerminalNo", strings.Repeat("0", 51)}, {"WEIXIN_NATIVE", "q2_MerchantBankCode", strings.Repeat("0", 21)},
		{"WEIXIN_NATIVE", "q9_TransactionModel", "MODEL1"}, {"WEIXIN_NATIVE", "ql_TerminalIp", "bad"},
		{"ALIPAY_H5", "q9_TransactionModel", "MODEL4"}, {"ALIPAY_H5", "q4_IsShowPic", "1"}, {"ALIPAY_H5", "qh_HbFqNum", "0"},
		{"ALIPAY_H5", "qi_FqSellerPercen", "1"}, {"ALIPAY_H5", "qi_FqSellerPercen", "0"}, {"WEIXIN_NATIVE", "qh_HbFqNum", "3"},
		{"WEIXIN_NATIVE", "qk_DisablePayModel", "pcredit"}, {"ALIPAY_H5", "qk_DisablePayModel", "no_credit"}, {"UNIONPAY_JFQMCH", "qk_DisablePayModel", "no_credit"},
		{"WEIXIN_NATIVE", "qm_ContractId", "X"}, {"ALIPAY_FWC", "qb_buyerId", "2088"}, {"ALIPAY_FWC", "qb_buyerId", strings.Repeat("0", 16)},
		{"JD_CARD", "q6_AuthCode", "OBAD"}, {"QQ_CARD", "q6_AuthCode", strings.Repeat("1", 81)}, {"WEIXIN_NATIVE", "p5_ProductName", "line\nfeed"},
		{"WEIXIN_NATIVE", "p9_NotifyUrl", "https://merchant.invalid/path with spaces"},
	} {
		bm := prepayFixture(tc.product).Set(tc.key, tc.value)
		if tc.product == "UNIONPAY_WXMP" {
			bm.Set("q7_AppId", "APP")
		}
		if err := ValidateAggregatePrepay("M", bm); err == nil {
			t.Error("accepted invalid field", tc.product, tc.key)
		}
		if _, err := c.AggregatePrepay(t.Context(), bm); err == nil {
			t.Error("preflight not enforced")
		}
	}
	if err := ValidateAggregatePrepay(strings.Repeat("M", 16), prepayFixture("WEIXIN_NATIVE")); err == nil {
		t.Error("long merchant")
	}
}

func TestAggregateSpecialFields(t *testing.T) {
	identity := `{"order_push_identity":{"name":"DEMO","cert_type":"IDCARD","cert_no":"` + strings.Repeat("0", 17) + `X"}}`
	for _, tc := range []struct {
		product, raw string
		valid        bool
	}{
		{"WEIXIN_NATIVE", identity, true}, {"UNIONPAY_APP", identity, false}, {"ALIPAY_NATIVE", strings.Replace(identity, "IDCARD", "OTHER", 1), false},
		{"UNIONPAY_APP", `{"user_ip":"127.0.0.1","user_ip":"192.0.2.1"}`, false}, {"UNIONPAY_APP", `{"user_ip":"bad"}`, false},
		{"ALIPAY_NATIVE", `{"unionpay_Ebankcode":"ICBC"}`, false}, {"WEIXIN_NATIVE", `{"discount_code":"D"}`, false},
		{"UNIONPAY_APP", `{"scene_info":"03"}`, false}, {"UNIONPAY_WXMP", `{"scene_info":"02"}`, false},
		{"UNIONPAY_JFQCOM", `{"limit_num":"3,3"}`, false}, {"UNIONPAY_JFQCOM", `{"limit_num":"3,x"}`, false},
		{"UNIONPAY_JFQMCH", `{"supp_bank_name":"ABC, ICBC"}`, false}, {"UNIONPAY_JFQMCH", `{"front_url":"file://invalid"}`, false},
		{"ALIPAY_NATIVE", `{"limit_num":"3"}`, false}, {"ALIPAY_NATIVE", `{"trade_component_order_id":"x"}`, false},
		{"WEIXIN_NATIVE", `{"logo_url":"https://logo.invalid"}`, false}, {"WEIXIN_NATIVE", `{"hmac":"OTHER"}`, false},
		{"WEIXIN_NATIVE", `{"user_ip":null}`, false}, {"WEIXIN_NATIVE", `{}`, false}, {"WEIXIN_NATIVE", `[]`, false},
	} {
		if validSpecialInfo(tc.raw, tc.product, "1.00") != tc.valid {
			t.Error("unexpected special data result", tc.product)
		}
	}
	for _, raw := range []string{`{"headline":"one","Headline":"two"}`, `{"headline":"12345678901"}`, `{"remark":true}`,
		`{"hyperlink":"http://merchant.invalid"}`, `{"hyperlink_location":"missing"}`, `{"hyperlink_location":"remark"}`, `{"unknown":"value"}`, `null`} {
		if validDJPlan(raw) {
			t.Error("bad DJ plan")
		}
	}
}

func TestAggregatePreservesSpecialJSONSignature(t *testing.T) {
	c := New("M", "fixture-secret", true)
	const dj = `{ "hyperlink_location":"headline", "headline":"测试", "hyperlink":"https://shop.invalid/?a=1&b=2" }`
	const special = `{ "user_ip":"192.0.2.1" }`
	bm := prepayFixture("WEIXIN_NATIVE").Set("qj_DJPlan", dj).Set("qn_SpecialInfo", special)
	c.SetHTTPClient(&http.Client{Transport: queryFixtureTransport(func(r *http.Request) (*http.Response, error) {
		if r.ParseForm() != nil || r.PostForm.Get("qj_DJPlan") != dj || r.PostForm.Get("qn_SpecialInfo") != special ||
			!strings.EqualFold(r.PostForm.Get("hmac"), unionFixtureSign("2.6MORDER1.001商品WEIXIN_NATIVEREPORT"+dj+special)) {
			t.Error("original JSON changed before signing")
		}
		wire := map[string]string{"r0_Version": "2.6", "r1_MerchantNo": "M", "r2_OrderNo": "ORDER", "r3_Amount": "1.00", "r4_Cur": "1", "r6_FrpCode": "WEIXIN_NATIVE", "r7_TrxNo": "TX", "ra_Code": "100", "rc_Result": "QR", "hmac": unionFixtureSign("2.6MORDER1.001WEIXIN_NATIVETX100QR")}
		raw, _ := json.Marshal(wire)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(raw))), Request: r}, nil
	})})
	if v, err := c.AggregatePrepay(t.Context(), bm); err != nil || v["rc_Result"] != "QR" {
		t.Fatal(err)
	}
}

func TestInvoiceAndAggregatePreflight(t *testing.T) {
	for _, x := range []struct {
		raw string
		ok  bool
	}{
		{aggregateInvoice, true}, {`{"is_invoice":false}`, true}, {`{"is_invoice":true}`, false},
		{strings.Replace(aggregateInvoice, "0.95", "1.01", 1), false}, {`{"invoice_information":{}}`, false},
		{`{"is_invoice":false,"invoice_items":[]}`, false},
	} {
		if (ValidateAggregatePrepay("M", prepayFixture("WEIXIN_NATIVE").Set("qn_SpecialInfo", x.raw)) == nil) != x.ok {
			t.Error("invalid invoice integration")
		}
	}
}
