package huifu

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/go-pay/gopay"
)

func TestBalanceOptionalEvidence(t *testing.T) {
	f := newResponseFixture(t)
	req := BalanceRequest{HuifuID: "SHOP", ReqDate: "20261201"}
	good := strings.Replace(signedBalanceData(t, "["+currentBalance+"]"), "{", `{"acct_date":"20261201",`, 1)
	c := f.withGateway(t, V2AccountBalanceQueryPath, good, nil)
	r, err := c.V2AccountBalanceQuery(t.Context(), req)
	if err != nil || r.AcctDate != "20261201" || r.ReqSeqID != "REQ" {
		t.Fatal("optional date or sequence lost", err)
	}
	for _, bad := range []string{
		strings.Replace(good, `"REQ"`, `""`, 1),
		signedBalanceData(t, "["+strings.Replace(currentBalance, "0.08", "-0.08", 1)+"]"),
		signedBalanceData(t, "["+strings.Replace(lastBalance, "{", `{"control_bal":"0.00",`, 1)+"]"),
	} {
		c = f.withGateway(t, V2AccountBalanceQueryPath, bad, nil)
		if r, err := c.V2AccountBalanceQuery(t.Context(), req); r != nil || !errors.Is(err, ErrIdentity) {
			t.Fatal("accepted inconsistent subaccount")
		}
	}
	c = f.withGateway(t, V2DMAmountQueryPath, `{"resp_code":"00000000","huifu_id":"SHOP","dm_amt":"1.00","acct_id":""}`, nil)
	if r, err := c.V2DMAmountQuery(t.Context(), "SHOP", ""); r != nil || !errors.Is(err, ErrIdentity) {
		t.Fatal("blank optional account accepted")
	}
}

func TestUninitializedAndInvalidIdentity(t *testing.T) {
	var client *Client
	var response *Response
	var notice *AsyncNotify
	if response.IsAccepted() || response.DataString("amount") != "" || notice.DataString("amount") != "" || client.BaseURL() != "" {
		t.Fatal("nil value gave evidence")
	}
	if _, err := client.WithHttpClient(http.DefaultClient); err == nil {
		t.Fatal("nil client copied")
	}
	if err := client.VerifyDataSignature(nil, ""); err == nil {
		t.Fatal("nil client verified signature")
	}
	if r, err := client.BuildRequest(t.Context(), JSPayPath, nil); r != nil || err == nil {
		t.Fatal("nil client built a request")
	}
	if n, err := client.VerifyCallback([]byte("{}")); n != nil || err == nil {
		t.Fatal("nil client verified a callback")
	}
	f := newResponseFixture(t)
	if err := f.VerifyDataSignature([]byte("{"), "invalid"); err == nil {
		t.Fatal("invalid JSON accepted")
	}
	if _, err := f.WithHttpClient(nil); err == nil {
		t.Fatal("nil transport accepted")
	}
	if f.BaseURL() != TestBaseURL {
		t.Fatal("unspecified production flag must use test endpoint")
	}
	prod := f.config
	prod.IsProd = true
	c, err := NewClient(prod)
	if err != nil || c.BaseURL() != ProductionBaseURL {
		t.Fatal("production endpoint selection failed")
	}
	for _, cfg := range []Config{{ProductID: "P", SysID: " "}, {ProductID: "P", SysID: "SYS", HuifuID: " H"}, {ProductID: "P", SysID: "SYS", HuifuID: strings.Repeat("H", 33)}} {
		if cfg.validateIdentity() == nil {
			t.Error("bad client identity accepted")
		}
	}
	if _, err := f.VerifyResponseFor(invalidRequest{}, nil); err == nil {
		t.Fatal("invalid request accepted")
	}
	bind := BindCardinfoQueryRequest{ProductId: "PRODUCT", HuifuId: "M", ReqSeqId: "R"}
	if r, err := f.VerifyResponseFor(&bind, f.reply(t, `{"huifu_id":"M","req_seq_id":"R"}`)); err != nil || r == nil {
		t.Fatal("signed binding response rejected", err)
	}
	for _, s := range []string{`{"resp_code":null}`, `{"resp_desc":[]}`, `{"resp_data":"{}"}`, `{"sign":3}`} {
		if n, err := f.VerifyCallback([]byte(s)); n != nil || err == nil {
			t.Fatal("invalid callback accepted")
		}
	}
	if n, err := f.signedNotification(map[string]json.RawMessage{"sign": json.RawMessage(`"X"`), "resp_data": json.RawMessage(`"unterminated`)}); n != nil || err == nil {
		t.Fatal("broken data string accepted")
	}
}

func TestSettlementMissingScope(t *testing.T) {
	var v *Verifier
	var c *Client
	order := sampleSettlement()
	if _, err := v.VerifySettlementNotify(nil, order); !errors.Is(err, ErrIdentity) {
		t.Fatal(err)
	}
	if _, err := v.VerifySettlementFormNotify(nil, order); !errors.Is(err, ErrIdentity) {
		t.Fatal(err)
	}
	if _, err := v.VerifySettlementAcknowledgement(nil, order); !errors.Is(err, ErrIdentity) {
		t.Fatal(err)
	}
	for _, o := range []SettlementOrder{{}, order} {
		if r, err := c.VerifySettlementNotify(nil, o); r != nil || err == nil {
			t.Fatal("settlement notification without original identity")
		}
		if r, err := c.VerifySettlementAcknowledgement(nil, o); r != nil || err == nil {
			t.Fatal("acknowledgement without original identity")
		}
	}
	if r, err := order.acknowledgement(map[string]any{"Req_Date": "20261201"}); r != nil || !errors.Is(err, ErrIdentity) {
		t.Fatal("ambiguous acknowledgement")
	}
	if r, err := c.V2SettlementEncashment(t.Context(), EncashmentRequest{}); r != nil || err == nil {
		t.Fatal("empty encashment")
	}
	if err := (*AsyncNotify)(nil).CheckPayment(ScanpayOrder{}); err == nil {
		t.Fatal("empty payment order")
	}
}

func TestTradeFailureBoundaries(t *testing.T) {
	if err := checkTradeResponse(V4ScanpayQueryPath, nil, &Response{}); err == nil {
		t.Fatal("missing business code")
	}
	d := map[string]any{"resp_code": "00000000", "huifu_id": "SHOP", "req_date": "20261201", "trans_amt": "1.20"}
	if err := checkTradeResponse(V4ScanpayQueryPath, map[string]any{"huifu_id": "SHOP", "hf_seq_id": "HF"}, &Response{Data: d}); err == nil {
		t.Fatal("missing requested transaction")
	}
	d["trans_stat"] = "I"
	if err := checkTradeResponse(V4ScanpayRefundPath, map[string]any{"huifu_id": "SHOP"}, &Response{Data: d}); err == nil {
		t.Fatal("unexpected initial state")
	}
	if err := ValidateTradeRequest(V4ScanpayQueryPath, gopay.BodyMap{"req_seq_id": invalidRequest{}}); err == nil {
		t.Fatal("invalid trade input")
	}
	if _, _, err := tradeJSON("risk_check_data", invalidRequest{}); err == nil {
		t.Fatal("invalid nested data accepted")
	}
	if _, err := requestMap(map[string]any{"opt": nil}); err == nil {
		t.Fatal("empty effective request")
	}
	f := newResponseFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if r, err := f.ScanpayRefund(ctx, ScanpayRefundRequest{}); r != nil || !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled request sent")
	}
	copyClient := *f.Client
	copyClient.baseURL = "https://%"
	if r, err := copyClient.BuildRequest(t.Context(), JSPayPath, map[string]any{"req_seq_id": "R"}); r != nil || err == nil {
		t.Fatal("invalid endpoint")
	}
}

// Escaping U+2028 in a JSON string doubles its byte length. The original
// message fits the limit, while the normalized form must be rejected.
func TestEncodingExpansionLimits(t *testing.T) {
	f := newResponseFixture(t)
	payload := json.RawMessage(`{"value":"` + strings.Repeat("\u2028", MaxRequestBody/6+1) + `"}`)
	if len(payload) > MaxRequestBody {
		t.Fatal("fixture already exceeds limit")
	}
	if r, err := f.BuildRequest(t.Context(), JSPayPath, payload); r != nil || err == nil {
		t.Fatal("oversized normalized request")
	}
	if _, err := sortedResponse(payload); err == nil {
		t.Fatal("oversized normalized response")
	}
	if _, err := normalizedResponseString(json.RawMessage(`"unterminated`)); err == nil {
		t.Fatal("invalid string accepted")
	}
	if _, err := callbackForm([]byte("resp_data=" + strings.Repeat("\x00", MaxResponseBody/6+1))); err == nil {
		t.Fatal("oversized expanded form")
	}
	if r, err := f.VerifyResponse(f.reply(t, `{"resp_code":"00000000"}`)); r == nil || err != nil {
		t.Fatal("valid request after refusal", err)
	}
}
