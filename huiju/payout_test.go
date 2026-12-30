package huiju

import (
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"strings"
	"testing"
)

func TestLegacyPayoutSignedOperations(t *testing.T) {
	const order = "TESTORDER001"
	const batch = "TESTBATCH001"
	const when = "2026-01-02 03:04:05"
	fields := BodyMap{"merchantOrderNo": order, "tradeMerchantNo": "T", "receiverAccountNoEnc": "CARD", "receiverNameEnc": "NAME", "receiverAccountType": 201, "paidAmount": "0.50", "currency": "201", "isChecked": "201", "paidDesc": "test", "paidUse": "201"}
	single := maps.Clone(fields).Set("requestTime", when).Set("productCode", "PRODUCT")
	multi := BodyMap{"merchantBatchNo": batch, "requestTime": when, "productCode": "PRODUCT", "requestCount": 1, "requestAmount": "0.50", "details": []BodyMap{fields}}
	c := New("M", "fixture-secret", true)
	for _, tc := range []struct {
		path, kind    string
		call          func(BodyMap) ([]byte, error)
		params        BodyMap
		in, out, resp string
	}{
		{"singlePay", "single", c.SinglePay, single, "MTPRODUCT" + when + order + "CARDNAME2010.50201201test201", "M" + order, `"userNo":"M","merchantOrderNo":"TESTORDER001"`},
		{"singlePayQuery", "single_query", c.SinglePayQuery, BodyMap{"merchantOrderNo": order}, "M" + order, "205MT" + order + "JP0.50", `"userNo":"M","tradeMerchantNo":"T","status":205,"merchantOrderNo":"TESTORDER001","platformSerialNo":"JP","paidAmount":0.50`},
		{"batchPay", "batch", c.BatchPay, multi, "MPRODUCT" + batch + "10.50" + when + "MT" + order + "CARDNAME2010.50201201test201", "M" + batch + "1010.50", `"userNo":"M","merchantBatchNo":"TESTBATCH001","acceptSuccessCount":1,"acceptFailCount":0,"requestCount":1,"requestAmount":0.50`},
		{"batchPayQuery", "batch_query", c.BatchPayQuery, BodyMap{"merchantBatchNo": batch}, "M" + batch, "205M" + batch + "JP10.5000.0000.0010.5010.500.01205MT" + order + "JPCARDNAME0.500.01", `"userNo":"M","merchantBatchNo":"TESTBATCH001","platformBatchNo":"JP","status":205,"successCount":1,"successAmount":0.50,"failCount":0,"failAmount":0.00,"processCount":0,"processAmount":0.00,"requestCount":1,"requestAmount":0.50,"acceptCount":1,"acceptAmount":0.50,"feeSum":0.01,"batchList":[{"status":205,"userNo":"M","tradeMerchantNo":"T","merchantOrderNo":"TESTORDER001","platformSerialNo":"JP","receiverAccountNoEnc":"CARD","receiverNameEnc":"NAME","paidAmount":"0.50","fee":0.01}]`},
		{"accountBalanceQuery", "account", c.AccountBalanceQuery, nil, "M", "MName20110.000.10", `"userNo":"M","userName":"Name","currency":201,"useAbleSettAmount":10.00,"availableSettAmountFrozen":0.10`},
		{"advanceAccountBalanceResultQuery", "advance", c.AdvanceQuery, nil, "M", "MName2019.000.000.000.00", `"userNo":"M","userName":"Name","currency":201,"useAbleAdvanceAmount":9.00,"currentAdvanceAmount":0.00,"usedAdvanceAmount":0.00,"advanceFrozenAmount":0.00`},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			for _, mode := range []string{"valid", "tamper", "other merchant", "duplicate"} {
				count := 0
				c.SetHTTPClient(&http.Client{Transport: queryFixtureTransport(func(r *http.Request) (*http.Response, error) {
					count++
					var v map[string]any
					if r.URL.Path != "/payment/pay/"+tc.path || json.NewDecoder(r.Body).Decode(&v) != nil || v["userNo"] != "M" || v["hmac"] != strings.ToUpper(unionFixtureSign(tc.in)) {
						t.Fatal("request field order drift")
					}
					data, src := tc.resp, tc.out
					if mode == "other merchant" {
						data = strings.Replace(data, `"userNo":"M"`, `"userNo":"X"`, 1)
						src = strings.Replace(src, "M", "X", 1)
					}
					data = "{" + data + `,"hmac":"` + unionFixtureSign("2001ok"+src) + `"}`
					if mode == "duplicate" {
						data = strings.Replace(data, "{", `{"userNo":"x",`, 1)
					}
					if tc.kind == "account" {
						s, _ := json.Marshal(data)
						data = string(s)
					}
					raw := `{"statusCode":2001,"message":"ok","data":` + data + "}"
					if mode == "tamper" {
						raw = strings.Replace(raw, "2001", "2002", 1)
					}
					return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(raw)), Request: r}, nil
				})})
				before, _ := json.Marshal(tc.params)
				data, err := tc.call(tc.params)
				after, _ := json.Marshal(tc.params)
				if (err == nil) != (mode == "valid") || count != 1 || string(before) != string(after) || err != nil && data != nil {
					t.Fatalf("mode %s: %d %v", mode, count, err)
				}
				if err == nil {
					if ok, _, err := c.VerifyPaymentResponse(data, tc.kind); err != nil || !ok {
						t.Fatal("verification mismatch")
					}
				}
			}
		})
	}
	c.SetHTTPClient(&http.Client{Transport: queryFixtureTransport(func(*http.Request) (*http.Response, error) { t.Fatal("invalid batch dispatched"); return nil, nil })})
	for k, value := range map[string]any{"userNo": "OTHER", "requestAmount": "0.49", "requestCount": 2, "details": []BodyMap{}, "requestTime": "yesterday", "productCode": "", "hmac": "injected"} {
		if _, err := c.BatchPay(maps.Clone(multi).Set(k, value)); err == nil {
			t.Errorf("accepted %s", k)
		}
	}
	if _, err := c.BatchPay(maps.Clone(multi).Set("details", []BodyMap{fields, fields}).Set("requestCount", 2).Set("requestAmount", "1.00")); err == nil {
		t.Fatal("duplicated order")
	}
	n := `{"status":205,"userNo":"M","merchantOrderNo":"TESTORDER001","paidAmount":0.50,"fee":0.01,"hmac":"` + unionFixtureSign("205M"+order+"0.500.01") + `"}`
	if got, err := c.VerifyLegacyPayoutNotify([]byte(n)); err != nil || got.PaidAmount != "0.50" {
		t.Fatal(err)
	}
	if _, err := c.VerifyLegacyPayoutNotify([]byte(strings.Replace(n, "205", "208", 1))); err == nil {
		t.Fatal("changed status")
	}
}
