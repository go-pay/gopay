package huiju

import (
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/go-pay/gopay/internal/paywire"
)

func TestPayoutRejectsInvalidInstructionsBeforeIO(t *testing.T) {
	c := New("M", "fixture-secret", true)
	c.SetHTTPClient(&http.Client{Transport: queryFixtureTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("invalid payout reached gateway")
		return nil, nil
	})})
	for _, call := range []func(BodyMap) ([]byte, error){c.SinglePay, c.SinglePayQuery, c.BatchPay, c.BatchPayQuery, c.AccountBalanceQuery, c.AdvanceQuery} {
		for _, bad := range []BodyMap{{"userNo": "OTHER"}, {"userNo": true}} {
			if raw, err := call(bad); raw != nil || !errors.Is(err, ErrInput) {
				t.Error("account mismatch accepted", err)
			}
		}
	}
	if _, err := (*JoinClient)(nil).AdvanceQuery(nil); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	if _, err := c.SinglePayQuery(BodyMap{"merchantOrderNo": "short"}); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	if _, err := c.BatchPayQuery(BodyMap{"merchantBatchNo": "bad"}); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	original := BodyMap{"productCode": "PRODUCT", "merchantOrderNo": "TESTORDER001", "receiverAccountNoEnc": "account", "receiverNameEnc": "name", "receiverAccountType": "201", "paidAmount": "0.50", "currency": "201", "isChecked": "201", "paidDesc": "test", "paidUse": "201"}
	for k, v := range map[string]string{"receiverNameEnc": " ", "paidAmount": "0.00", "receiverAccountType": "204", "callbackUrl": "http://invalid.test", "currency": "999", "paidDesc": strings.Repeat("字", 31)} {
		changed := maps.Clone(original).Set(k, v)
		if raw, err := c.SinglePay(changed); raw != nil || !errors.Is(err, ErrInput) || changed.Get("requestTime") != "" {
			t.Error(k, err)
		}
	}
	if _, err := c.SinglePay(maps.Clone(original).Set("receiverAccountType", "unknown")); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	good := maps.Clone(original).Set("receiverAccountType", "204").Set("receiverBankChannelNo", "branch")
	if checkPayoutHeader(good) != nil || checkPayoutDetail(good) != nil {
		t.Fatal("valid corporate account rejected")
	}
	if _, err := time.Parse(TimeLayout, good.Get("requestTime")); err != nil {
		t.Fatal("missing default request time", err)
	}
	detail := maps.Clone(original)
	delete(detail, "productCode")
	batch := BodyMap{"merchantBatchNo": "TESTBATCH001", "productCode": "PRODUCT", "requestAmount": "1.00", "requestCount": 1, "details": []BodyMap{detail}}
	for _, bad := range []BodyMap{nil, batch, maps.Clone(batch).Set("requestAmount", "0.00"), maps.Clone(batch).Set("details", func() {}), maps.Clone(batch).Set("details", []BodyMap{maps.Clone(detail).Set("paidAmount", "1.01")})} {
		if raw, err := c.BatchPay(bad); raw != nil || !errors.Is(err, ErrInput) {
			t.Error("unbalanced batch accepted", err)
		}
	}
	c.SetHTTPClient(&http.Client{Transport: queryFixtureTransport(func(*http.Request) (*http.Response, error) { return nil, io.ErrUnexpectedEOF })})
	if v, err := c.SinglePay(original); v != nil || err == nil {
		t.Error("transport failure treated as acceptance")
	}
}

func TestLegacyPayoutTypedNotificationBoundary(t *testing.T) {
	c := New("M", "fixture-secret", true)
	if _, err := (*JoinClient)(nil).VerifyLegacyPayoutNotify(nil); !errors.Is(err, ErrInput) {
		t.Fatal(err)
	}
	for _, raw := range []string{`{"merchantOrderNo":123}`, `{"userNo":"M","userNo":"X"}`, `null`} {
		if _, err := c.VerifyLegacyPayoutNotify([]byte(raw)); !errors.Is(err, paywire.ErrMessage) {
			t.Error(err)
		}
	}
	raw := legacyPayoutWire(t, "205", "", true, nil)
	for _, name := range []string{"userNo", "merchantOrderNo", "hmac"} {
		changed := strings.Replace(string(raw), name, strings.ToUpper(name), 1)
		if v, err := c.VerifyLegacyPayoutNotify([]byte(changed)); v != nil || !errors.Is(err, ErrIdentity) {
			t.Error("field alias accepted", name, err)
		}
	}
	order := legacyPayoutRecord()
	for _, fields := range []map[string]any{
		{"status": false}, {"merchantOrderNo": json.Number("1")}, {"merchantOrderNo": order.MerchantOrderNo, "status": "201"},
	} {
		if got, err := order.check(fields, true); got != nil || !errors.Is(err, ErrIdentity) {
			t.Error("bad notification accepted", err)
		}
	}
	// A valid envelope with a non-success gateway code must never authorize a transfer.
	data := `{"statusCode":500,"message":"busy","data":{"userNo":"M","merchantOrderNo":"TESTPAYOUT01","hmac":"` + unionFixtureSign("500busyMTESTPAYOUT01") + `"}}`
	if r, err := legacyPayoutGateway(t, []byte(data)).QueryLegacyPayoutDetail(t.Context(), order); r != nil || !errors.Is(err, ErrIdentity) {
		t.Error(err)
	}
}
