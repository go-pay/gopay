package huiju

import (
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"strings"
	"testing"
)

func TestAggregateDoesNotMutateOrForwardUnboundFields(t *testing.T) {
	c := New("merchant", "fixture", true)
	calls := 0
	c.SetHTTPClient(&http.Client{Transport: queryFixtureTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		return nil, errors.New("synthetic timeout")
	})})
	valid := BodyMap{"p2_OrderNo": "ORDER", "p3_Amount": "1.00", "p4_Cur": "1", "p5_ProductName": "A B", "q1_FrpCode": "UNIONPAY_APP", "qa_TradeMerchantNo": "registered"}
	for _, prepay := range []func(BodyMap) error{
		func(v BodyMap) error { _, e := c.AggregatePrepay(t.Context(), v); return e },
		func(v BodyMap) error { _, e := c.UnionAppPrepay(t.Context(), v); return e },
	} {
		v := maps.Clone(valid)
		calls = 0
		if prepay(v) == nil || calls != 1 || !maps.Equal(v, valid) {
			t.Error("prepay mutated input or retried")
		}
		for key, value := range map[string]any{"p0_Version": "1.0", "p1_MerchantNo": "other", "p2_OrderNo": " ORDER ", "unknown": true, "hmac": "external", "p3_Amount": 1.20, "p5_ProductName": "", "qa_TradeMerchantNo": ""} {
			v := maps.Clone(valid)
			v[key] = value
			calls = 0
			if prepay(v) == nil || calls != 0 {
				t.Errorf("%s reached transport", key)
			}
		}
	}
}

func TestAggregatePrepayBoundaryFields(t *testing.T) {
	c := New("M", "fixture-secret", true)
	body := prepayFixture(TradeType_Ali_H5)
	if err := ValidateAggregatePrepay(" ", body); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	if _, err := c.prepayForm(prepayFixture(TradeType_Ali_H5).Set("p9_NotifyUrl", "file:///invalid")); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	if _, err := c.BuildAggregatePrepayRequest(t.Context(), prepayFixture(TradeType_Wx_Native).Set("qj_DJPlan", `{"extra":"no"}`)); !errors.Is(err, ErrInput) {
		t.Error("bad DJ plan accepted", err)
	}
	r, err := c.BuildAggregatePrepayRequest(t.Context(), prepayFixture(TradeType_Wx_Native).Set("qj_DJPlan", `{"headline":"test"}`).Set("p3_Amount", json.Number("2.00")))
	if err != nil || r.ParseForm() != nil || r.PostForm.Get("p3_Amount") != "2.00" {
		t.Fatal("lost decimal statement", err)
	}
	r.Body.Close()
	if _, err = c.UnionAppPrepay(t.Context(), body); !errors.Is(err, ErrInput) {
		t.Error("accepted Alipay as UnionPay", err)
	}
	if _, err = c.UnionAppQueryForProduct(t.Context(), "O", TradeType_Ali_H5); err == nil {
		t.Error("invalid UnionPay product")
	}
	if _, err = unionPrepayResult(OrderQueryEvidence{"ra_Code": "unknown"}, TradeType_Unionpay_App, "O", "1.00"); err == nil {
		t.Error("malformed response code")
	}
	if strings.Contains((&UnionAppPrepayError{Code: "101", Message: "private"}).Error(), "private") {
		t.Error("raw bank error leaked")
	}
	for _, change := range []string{"reject", "missing transaction"} {
		v := map[string]string{"r0_Version": "2.6", "r1_MerchantNo": "M", "r2_OrderNo": "ORDER", "r3_Amount": "1.00", "r4_Cur": "1", "r6_FrpCode": TradeType_Ali_H5, "ra_Code": "100"}
		if change == "reject" {
			v["ra_Code"] = "101"
			v["rb_CodeMsg"] = "private"
		}
		data := legacyResponseBody(unionPrepayFields, v)
		out, err := c.VerifyAggregatePrepayResponse(t.Context(), []byte(data), body)
		if out != nil || err == nil || strings.Contains(err.Error(), "private") {
			t.Fatal(change, err)
		}
		var refusal *AggregateError
		if (change == "reject") != errors.As(err, &refusal) {
			t.Error("invalid prepayment classification", err)
		}
	}
}

func TestAggregateInvoiceLineBoundaries(t *testing.T) {
	for _, fragment := range []string{`"station":"station"`, `"specification":"123456789012345678901"`, `"preferential_policy_code":19`} {
		bad := strings.Replace(aggregateInvoice, `"unit":"本"`, fragment, 1)
		if err := validateInvoicePrepay(bad); err == nil {
			t.Error("invalid invoice row accepted", fragment)
		}
	}
}

func TestAggregateInquiriesAndCloseFailClosed(t *testing.T) {
	c := New("M", "fixture-secret", true)
	c.SetHTTPClient(&http.Client{Transport: queryFixtureTransport(func(r *http.Request) (*http.Response, error) {
		var raw string
		switch r.URL.Path {
		case "/tradeRt/queryOrder":
			raw = legacyResponseBody(orderQuerySignFields, map[string]string{"r0_Version": "2.6", "r1_MerchantNo": "M", "r2_OrderNo": "O", "r3_Amount": "1.00", "ra_Status": "100", "rb_Code": "100"})
		case "/tradeRt/closeOrder":
			raw = legacyResponseBody([]string{"r0_Version", "r1_MerchantNo", "r2_OrderNo", "r3_FrpCode", "ra_Code", "rb_CodeMsg"}, map[string]string{"r0_Version": "1.0", "r1_MerchantNo": "M", "r2_OrderNo": "O", "r3_FrpCode": "OTHER", "ra_Code": "100"})
		default:
			t.Fatal("unexpected request")
		}
		return &http.Response{StatusCode: 200, Request: r, Body: io.NopCloser(strings.NewReader(raw))}, nil
	})})
	if _, err := c.UnionAppQuery(t.Context(), "O"); !errors.Is(err, ErrIdentity) {
		t.Error("missing paid reference", err)
	}
	if err := c.AggregateCloseWithTrade(t.Context(), "O", TradeType_Unionpay_App, "P"); err == nil {
		t.Error("other closed product accepted")
	}
	c.SetHTTPClient(&http.Client{Transport: queryFixtureTransport(func(r *http.Request) (*http.Response, error) { return nil, io.ErrUnexpectedEOF })})
	if err := c.AggregateCloseWithTrade(t.Context(), "O", TradeType_Unionpay_App, "P"); err == nil {
		t.Error("failed close confirmed")
	}
	if _, err := c.QueryFunds(t.Context(), "O"); err == nil {
		t.Error("failed inquiry confirmed")
	}
	if _, err := c.QueryFunds(t.Context(), "bad order"); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	if _, err := c.VerifyUnfreezeNotifyDetail(t.Context(), []byte("invalid"), "O", "1.00", "P"); err == nil {
		t.Error("forged unfreeze accepted")
	}
	if _, err := c.VerifyPlatformRefundNotifyDetail(t.Context(), nil, PlatformRefund{}); err == nil {
		t.Error("empty platform refund accepted")
	}
	if validFundsFields(OrderQueryEvidence{"r4_OrderAmount": "-2.00"}, false) {
		t.Error("negative total accepted")
	}
}
