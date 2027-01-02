package huiju

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/go-pay/gopay"
	"github.com/go-pay/gopay/internal/paywire"
)

// 列表子字段是合成值，不假定汇聚未公布的行模型。故意保留空白、顺序及尾零。
const refundRows = `[ { "reference":"R2", "value":0.10 }, {"reference":"R1","value":"0.20"} ]`
const refundTotals = `"r1_MerchantNo":"M","r2_OrderNo":"ORDER","r3_OrderAmount":1.00,"r4_MarketAmount":"0.10","r5_RemainOrderAmount":"0.70","r6_RemainMarketAmount":0.05,"r7_RefundInfo":"[ { \"reference\":\"R2\", \"value\":0.10 }, {\"reference\":\"R1\",\"value\":\"0.20\"} ]","rb_Code":100`
const refundInfo23 = `{"r0_Version":"2.3",` + refundTotals + `,"hmac":"a8d8cccb14f75c7d6b2706c8c7f77f68"}`
const refundInfoNoVersion = `{` + refundTotals + `,"hmac":"374651fb11a12c6daba4046b7193a5ae"}`

func TestRefundBalanceDecimalLimits(t *testing.T) {
	for _, tc := range []struct {
		total, remaining string
		ok               bool
	}{
		{"0.00", "0", true},
		{"0", "0.01", false},
		{"10", "9.99", true},
		{"9.99", "10", false},
		{"99999999999999.99", "99999999999999.99", true},
		{"99999999999999.98", "99999999999999.99", false},
		{"99999999999999.99", "100000000000000.00", false},
		{"1", "0.001", false},
		{"1", "-1", false},
		{"1", "1e0", false},
	} {
		if validRefundBalance(tc.total, tc.remaining) != tc.ok {
			t.Errorf("unexpected balance for %s of %s", tc.remaining, tc.total)
		}
	}
}

func refundInfoClient(t *testing.T, raw string, withVersion bool) *JoinClient {
	t.Helper()
	c := New("M", "fixture-secret", true)
	expected := "hmac=f23f80664a2d9fbe9a93430486c21232&p1_MerchantNo=M&p2_OrderNo=ORDER"
	if withVersion {
		expected = "hmac=35a7ac18369d1ea57e02fc04fdf8aa6a&p0_Version=2.3&p1_MerchantNo=M&p2_OrderNo=ORDER"
	}
	calls := 0
	c.SetHTTPClient(&http.Client{Transport: queryFixtureTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		data, err := io.ReadAll(req.Body)
		if err != nil || req.Method != http.MethodPost || req.URL.String() != "https://trade.joinpay.com/tradeRt/queryRefundInfo" ||
			req.Header.Get("Content-Type") != "application/x-www-form-urlencoded" || string(data) != expected {
			t.Fatal("unexpected refund info request")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(raw)), Request: req}, nil
	})})
	t.Cleanup(func() {
		if calls != 1 {
			t.Fatalf("sent %d requests", calls)
		}
	})
	return c
}

func TestQueryRefundInfo(t *testing.T) {
	for _, tc := range []struct{ name, raw, version string }{
		{"matrix", refundInfo23, "2.3"}, {"example", refundInfoNoVersion, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := refundInfoClient(t, tc.raw, tc.version != "")
			query := c.QueryRefundInfo
			if tc.version == "" {
				query = c.QueryRefundInfoWithoutVersion
			}
			r, err := query(t.Context(), "ORDER")
			if err != nil || r == nil || r.Version != tc.version || r.Code != "100" || r.OrderNo != "ORDER" || r.MerchantNo != "M" ||
				r.OrderAmount != "1.00" || r.MarketAmount != "0.10" || r.RemainMarketAmount != "0.05" || r.RemainOrderAmount != "0.70" {
				t.Fatal("refund totals", err)
			}
			if r.RefundInfo != refundRows || len(r.Records) != 2 || r.Records[0]["value"] != json.Number("0.10") || r.Records[1]["reference"] != "R1" {
				t.Fatal("list text, decimal type or order changed")
			}
			if !r.MatchesOrderAmount("1") || !r.MatchesOrderAmount("1.00") || r.MatchesOrderAmount("100") || r.MatchesOrderAmount("1e0") {
				t.Fatal("wrong amount comparison")
			}
		})
	}
	wrongMerchant := strings.Replace(refundInfo23, `"r1_MerchantNo":"M"`, `"r1_MerchantNo":"OTHER"`, 1)
	if r, err := refundInfoClient(t, wrongMerchant, true).QueryRefundInfo(t.Context(), "ORDER"); r != nil || !errors.Is(err, ErrIdentity) {
		t.Fatal("refund info from another merchant was accepted")
	}
	const none = `{"r0_Version":"2.3","r1_MerchantNo":"M","r2_OrderNo":"ORDER","rb_Code":"20090022","rc_CodeMsg":"none","hmac":"b248fa74586bfada09d2f5bf20cc462b"}`
	r, err := refundInfoClient(t, none, true).QueryRefundInfo(t.Context(), "ORDER")
	if err != nil || r.Code != "20090022" || r.Records != nil || r.MatchesOrderAmount("1.00") || r.RemainOrderAmount != "" {
		t.Fatal("no record case", err)
	}
}

func TestRefundInfoSignedBoundaries(t *testing.T) {
	for _, tc := range []struct {
		field, value string
		valid        bool
	}{
		{"r1_MerchantNo", "other", false}, {"r2_OrderNo", "other", false}, {"r0_Version", "2.4", false},
		{"r3_OrderAmount", "0.00", false}, {"r3_OrderAmount", "-1.00", false}, {"r3_OrderAmount", "1.001", false},
		{"r5_RemainOrderAmount", "1.01", false}, {"r5_RemainOrderAmount", "", false}, {"r5_RemainOrderAmount", "0.00", true},
		{"r4_MarketAmount", "", false}, {"r6_RemainMarketAmount", "0.11", false}, {"r6_RemainMarketAmount", "0", true},
		{"r7_RefundInfo", "null", false}, {"r7_RefundInfo", "", false}, {"r7_RefundInfo", "[]{}", false},
		{"r7_RefundInfo", "[]", true}, {"r7_RefundInfo", "[{}]", false}, {"r7_RefundInfo", "[null]", false},
		{"r7_RefundInfo", `[{"amount":1,"amount":2}]`, false}, {"r7_RefundInfo", `[{"x":1,"X":2}]`, false},
		{"rb_Code", "", false},
	} {
		t.Run(tc.field, func(t *testing.T) {
			var v = map[string]string{"r0_Version": "2.3", "r1_MerchantNo": "M", "r2_OrderNo": "ORDER", "r3_OrderAmount": "1.00", "r4_MarketAmount": "0.10", "r5_RemainOrderAmount": "0.70", "r6_RemainMarketAmount": "0.05", "r7_RefundInfo": refundRows, "rb_Code": "100"}
			v[tc.field] = tc.value
			v["hmac"] = unionFixtureSign(v["r0_Version"] + v["r1_MerchantNo"] + v["r2_OrderNo"] + v["r3_OrderAmount"] + v["r4_MarketAmount"] + v["r5_RemainOrderAmount"] + v["r6_RemainMarketAmount"] + v["r7_RefundInfo"] + v["rb_Code"])
			data, err := json.Marshal(v)
			if err != nil {
				t.Fatal(err)
			}
			r, err := refundInfoClient(t, string(data), true).QueryRefundInfo(t.Context(), "ORDER")
			if (err == nil) != tc.valid || (r != nil) != tc.valid {
				t.Fatal("invalid identity, amount or record handling", err)
			}
		})
	}
}

func TestRefundInfoRequiresSignedRawList(t *testing.T) {
	for _, tc := range []struct {
		old, new string
		want     error
	}{
		{"0.10", "0.1", gopay.VerifySignatureErr},
		{"R2", "R3", gopay.VerifySignatureErr},
		{"[ {", "[{", gopay.VerifySignatureErr},
		{"0.70", "0.50", gopay.VerifySignatureErr},
		{`"hmac"`, `"other"`, gopay.VerifySignatureErr},
		{`"hmac"`, `"hmac":"wrong","hmac"`, paywire.ErrMessage},
		{`"r7_RefundInfo":`, `"r7_RefundInfo":[],"ignore":`, paywire.ErrMessage},
	} {
		data := strings.Replace(refundInfo23, tc.old, tc.new, 1)
		r, err := refundInfoClient(t, data, true).QueryRefundInfo(t.Context(), "ORDER")
		if r != nil || !errors.Is(err, tc.want) {
			t.Errorf("unexpected error on %q: %v", tc.old, err)
		}
	}
	c := New("M", "fixture-secret", true)
	c.SetHTTPClient(&http.Client{Transport: queryFixtureTransport(func(*http.Request) (*http.Response, error) { t.Fatal("unwanted request"); return nil, nil })})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.QueryRefundInfo(ctx, "ORDER"); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	if _, err := c.QueryRefundInfo(t.Context(), " "); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	if _, err := c.QueryRefundInfoWithoutVersion(nil, "ORDER"); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
}
