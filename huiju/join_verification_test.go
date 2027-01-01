package huiju

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/go-pay/gopay/internal/paywire"
)

func TestClientLegacyNoticesBindMerchant(t *testing.T) {
	client := New("M", "fixture-secret", true)
	merchant := New("OTHER", "fixture-secret", true)
	n := &JoinNotifyRequest{R1MerchantNo: "M", R2OrderNo: "O", R3Amount: "1.00", R4Cur: "1", R5Mp: "A+B", R6Status: "100", R7TrxNo: "P"}
	mac := hmac.New(sha256.New, []byte("fixture-secret"))
	mac.Write([]byte("MO1.001A+B100Pfixture-secret"))
	for _, tc := range []struct{ kind, want string }{
		{SignType_MD5, unionFixtureSign("MO1.001A+B100P")},
		{SignType_HMAC_SHA256, hex.EncodeToString(mac.Sum(nil))},
	} {
		actual, err := client.BuildNotificationSignature(n, tc.kind)
		if err != nil || !strings.EqualFold(actual, tc.want) {
			t.Fatal("wrong short-form canonical fields", err)
		}
		n.Hmac = strings.ToLower(actual)
		if ok, s := client.VerifyNotification(n, tc.kind); !ok || s != actual {
			t.Fatal("valid notification failed")
		}
		if ok, s := merchant.VerifyNotification(n, tc.kind); ok || s != "" {
			t.Fatal("other merchant accepted")
		}
		n.R3Amount = "2.00"
		if ok, s := client.VerifyNotification(n, tc.kind); ok || s != "" {
			t.Fatal("changed amount accepted or expected signature returned")
		}
		n.R3Amount = "1.00"
	}
	if _, err := merchant.BuildNotificationSignature(n, SignType_MD5); !errors.Is(err, ErrIdentity) {
		t.Fatal("signed for wrong merchant", err)
	}
	for _, bad := range []*JoinClient{nil, {}, New("M", "", true)} {
		if bad.Configured() {
			t.Error("unconfigured client reported ready")
		}
		if ok, s := bad.VerifyNotification(n, SignType_MD5); ok || s != "" {
			t.Error("verified without a client")
		}
		if s, err := bad.BuildNotificationSignature(n, SignType_MD5); s != "" || err == nil {
			t.Error("signed without a client")
		}
		if ok, s := bad.VerifyResponse(&Notify{}); ok || s != "" {
			t.Error("verified response without a client")
		}
	}
	if ok, s := VerifyPayResultSign("fixture-secret", "invalid", n); ok || s != "" {
		t.Error("unknown algorithm accepted")
	}
	if _, err := client.BuildNotificationSignature(nil, SignType_MD5); err == nil {
		t.Error("nil input signed")
	}
}

func TestLegacyTypedResponseVerification(t *testing.T) {
	c := New("M", "fixture-secret", true)
	other := New("OTHER", "fixture-secret", true)
	for _, r := range []Response{
		&Notify{R1MerchantNo: "M", R2OrderNo: "O", Common: Common{Hmac: unionFixtureSign("MO")}},
		&RefundNotifyResponse{R1MerchantNo: "M", R2OrderNo: "O", Common: Common{Hmac: unionFixtureSign("MO")}},
		&LegacyPayoutNotify{UserNo: "M", MerchantOrderNo: "O", Common: Common{Hmac: unionFixtureSign("MO")}},
	} {
		if ok, s := c.VerifyResponse(r); !ok || s == "" {
			t.Errorf("valid %T rejected", r)
		}
		if ok, s := other.VerifyResponse(r); ok || s != "" {
			t.Errorf("foreign %T accepted", r)
		}
		if ok, s := Verify(r, "other-key"); ok || s != "" {
			t.Errorf("incorrect key accepted for %T", r)
		}
	}
	for _, r := range []Response{nil, (*Notify)(nil), (*LegacyPayoutNotify)(nil), (*RefundNotifyResponse)(nil)} {
		if ok, s := Verify(r, "fixture-secret"); ok || s != "" {
			t.Error("nil response verified")
		}
		if ok, s := c.VerifyResponse(r); ok || s != "" {
			t.Error("nil response verified with client")
		}
	}
}

func TestLegacyNotificationHTTP(t *testing.T) {
	client := New("M", "fixture-secret", true)
	form := url.Values{"r1_MerchantNo": {"M"}, "r2_OrderNo": {"O"}, "r3_Amount": {"1.00"}, "r4_Cur": {"1"}, "r5_Mp": {"A+B"}, "r6_Status": {"100"}, "r7_TrxNo": {"P"}, "hmac": {unionFixtureSign("MO1.001A+B100P")}}
	get := func(raw string) *http.Request { return httptest.NewRequest("GET", "/notify?"+raw, nil) }
	post := func() *http.Request {
		r := httptest.NewRequest("POST", "/notify", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
		return r
	}
	for _, r := range []*http.Request{get(form.Encode()), post()} {
		n, err := ParseJoinNotifyResult(r)
		if err != nil || n.R5Mp != "A+B" || n.R3Amount != "1.00" {
			t.Fatal("form decode mismatch", err)
		}
	}
	badRead := post()
	badRead.Body = io.NopCloser(iotest.ErrReader(errors.New("test read")))
	wrongType := post()
	wrongType.Header.Set("Content-Type", "application/json")
	mixed := post()
	mixed.URL.RawQuery = "duplicate=1"
	for _, r := range []*http.Request{nil, {}, wrongType, mixed, badRead, httptest.NewRequest("PUT", "/notify", nil),
		get("r1_MerchantNo=M"), get(form.Encode() + "&extra=1"), get(form.Encode() + "&hmac=duplicate"),
	} {
		if n, err := ParseJoinNotifyResult(r); n != nil || err == nil {
			t.Error("malformed notice accepted")
		}
	}
	calls := 0
	accept := func(n *JoinNotifyRequest) error {
		calls++
		if n.R7TrxNo != "P" || n.R5Mp != "A+B" {
			t.Fatal("wrong notification delivered")
		}
		return nil
	}
	for _, tc := range []struct {
		client  *JoinClient
		request *http.Request
		handler func(*JoinNotifyRequest) error
		code    int
	}{
		{nil, post(), accept, 503}, {client, post(), nil, 503}, {client, get("bad=value"), accept, 400},
		{client, get(strings.Replace(form.Encode(), "r3_Amount=1.00", "r3_Amount=2.00", 1)), accept, 400},
		{client, post(), func(*JoinNotifyRequest) error { return errors.New("private diagnostic") }, 500},
		{client, post(), accept, 200},
	} {
		w := httptest.NewRecorder()
		tc.client.NotifyHandler(SignType_MD5, tc.handler).ServeHTTP(w, tc.request)
		if w.Code != tc.code || strings.Contains(w.Body.String(), "private") || (w.Body.String() == "success") != (tc.code == 200) {
			t.Errorf("unexpected notification ack %d", w.Code)
		}
	}
	if calls != 1 {
		t.Fatal("wrong number of authorized callbacks")
	}
}

func TestLegacyPaymentEnvelopeIdentity(t *testing.T) {
	c := New("M", "fixture-secret", true)
	other := New("OTHER", "fixture-secret", true)
	for _, tc := range []struct {
		kind, balance string
		verify        func([]byte, string) (bool, string, error)
	}{
		{"single", "", VerifySinglePay}, {"single_query", "", VerifySinglePayQuery},
		{"batch", "", VerifyBatchPay}, {"batch_query", "", VerifyBatchPayQuery},
		{"account", "withdrawable", VerifyAccountBalance}, {"advance", "receipt", VerifyAdvance},
	} {
		raw := []byte(`{"statusCode":200,"message":"OK","data":{"userNo":"M","hmac":"` + unionFixtureSign("200OKM") + `"}}`)
		if ok, s, err := tc.verify(raw, "fixture-secret"); !ok || s == "" || err != nil {
			t.Error(tc.kind, err)
		}
		if ok, s, err := c.VerifyPaymentEnvelope(raw, tc.kind); !ok || s == "" || err != nil {
			t.Error(tc.kind, err)
		}
		if ok, s, err := other.VerifyPaymentEnvelope(raw, tc.kind); ok || s != "" || !errors.Is(err, ErrIdentity) {
			t.Error("foreign merchant", tc.kind, err)
		}
		if tc.balance != "" {
			if ok, s, err := c.VerifyBalanceResponse(raw, tc.balance); !ok || s == "" || err != nil {
				t.Error(tc.balance, err)
			}
		}
	}
	if _, _, err := c.VerifyBalanceResponse(nil, "unknown"); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	if _, _, err := (*JoinClient)(nil).VerifyPaymentResponse(nil, "single"); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	if _, _, err := New("", "", true).VerifyPaymentEnvelope(nil, "account"); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	if _, _, err := c.VerifyPaymentEnvelope(nil, "unknown"); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	for _, tc := range []struct {
		raw string
		err error
	}{
		{`{"statusCode":100,"message":"ok","data":"invalid"}`, paywire.ErrMessage},
		{`{"statusCode":100,"message":"ok","data":{}}`, ErrIdentity},
		{`{"statusCode":100,"message":false,"data":{"userNo":"M"}}`, paywire.ErrMessage},
		{`{"statusCode":100,"message":"ok","data":{"userNo":"M","statusCode":"100"}}`, paywire.ErrMessage},
		{`{"statusCode":100,"message":"ok","data":{"userNo":"M","status":[]}}`, paywire.ErrMessage},
		{`{"statusCode":100,"message":"ok","data":{"userNo":"M","batchList":{}}}`, paywire.ErrMessage},
		{`{"statusCode":100,"message":"ok","data":{"userNo":"M","batchList":[{"userNo":"other"}]}}`, ErrIdentity},
		{`{"statusCode":100,"message":"ok","data":{"userNo":"M","batchList":[{"userNo":"M","paidAmount":false}]}}`, paywire.ErrMessage},
	} {
		if ok, s, err := c.VerifyPaymentResponse([]byte(tc.raw), "batch_query"); ok || s != "" || !errors.Is(err, tc.err) {
			t.Error("malformed envelope", err)
		}
	}
	data, _ := json.Marshal(map[string]string{"userNo": "M", "hmac": unionFixtureSign("100okM")})
	raw, _ := json.Marshal(map[string]any{"statusCode": 100, "message": "ok", "data": string(data)})
	if ok, _, err := c.VerifyPaymentResponse(raw, "single"); !ok || err != nil {
		t.Error("stringified data", err)
	}
}
