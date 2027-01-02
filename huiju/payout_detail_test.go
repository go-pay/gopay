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
)

func legacyPayoutRecord() LegacyPayoutOrder {
	return LegacyPayoutOrder{MerchantOrderNo: "TESTPAYOUT01", TradeMerchantNo: "T", PlatformSerialNo: "JP", PaidAmount: "1.20",
		ReceiverAccountNoEnc: "private-account", ReceiverNameEnc: "private-name"}
}

func legacyPayoutWire(t *testing.T, status, code string, notify bool, edit func(map[string]any)) []byte {
	t.Helper()
	const order = "TESTPAYOUT01"
	d := map[string]any{"userNo": "M", "merchantOrderNo": order, "status": json.Number(status)}
	if status == "214" {
		d["status"] = "214"
	} else {
		d["tradeMerchantNo"], d["platformSerialNo"] = "T", "JP"
		d["paidAmount"], d["fee"] = json.Number("1.20"), json.Number("0.00")
		d["receiverAccountNoEnc"], d["receiverNameEnc"] = "private-account", "private-name"
	}
	errorField := "errorDesc"
	if notify {
		errorField = "errorCodeDesc"
	}
	if code != "" {
		d["errorCode"] = code
		d[errorField] = "refusal"
	}
	if edit != nil {
		edit(d)
	}
	src := ""
	if !notify {
		src = "2001ok"
	}
	for _, key := range []string{"status", "errorCode", errorField, "userNo", "tradeMerchantNo", "merchantOrderNo", "platformSerialNo", "receiverAccountNoEnc", "receiverNameEnc", "paidAmount", "fee"} {
		switch k := d[key].(type) {
		case json.Number:
			src += k.String()
		case string:
			src += k
		}
	}
	d["hmac"] = unionFixtureSign(src)
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	if notify {
		return b
	}
	return []byte(`{"statusCode":2001,"message":"ok","data":` + string(b) + "}")
}

func legacyPayoutGateway(t *testing.T, body []byte) *JoinClient {
	t.Helper()
	c := New("M", "fixture-secret", true)
	calls := 0
	c.SetHTTPClient(&http.Client{Transport: queryFixtureTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		var in map[string]string
		if r.URL.String() != "https://www.joinpay.com/payment/pay/singlePayQuery" || json.NewDecoder(r.Body).Decode(&in) != nil ||
			len(in) != 3 || in["userNo"] != "M" || in["merchantOrderNo"] != "TESTPAYOUT01" ||
			!strings.EqualFold(in["hmac"], unionFixtureSign("MTESTPAYOUT01")) {
			t.Fatal("wrong legacy query or extra data")
		}
		return &http.Response{Request: r, StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(body)))}, nil
	})})
	t.Cleanup(func() {
		if calls != 1 {
			t.Error("expected exactly one query")
		}
	})
	return c
}

func TestLegacyPayoutDetailStates(t *testing.T) {
	if LegacyPayoutNotifySuccess != `{"statusCode":"2001","message":"成功"}` {
		t.Fatal("legacy acknowledgement changed")
	}
	for _, state := range []string{"201", "202", "203", "204", "205", "208", "210", "211", "212", "213", "214", "999"} {
		order := legacyPayoutRecord()
		code := ""
		if state == "204" {
			code = "300002008"
		}
		if state == "214" {
			code = "300002014"
			order.PlatformSerialNo = ""
		}
		raw := legacyPayoutWire(t, state, code, false, nil)
		c := legacyPayoutGateway(t, raw)
		r, err := c.QueryLegacyPayoutDetail(t.Context(), order)
		if (err == nil) != (state != "999") || (r != nil) != (state != "999") {
			t.Error("query state", state, err)
		}
		if r != nil && state != "214" && (r.Status != state || r.PaidAmount != "1.20" || r.Fee != "0.00" || r.ErrorCode != code) {
			t.Error("wrong response")
		}
		if state == "214" && r != nil && (r.PaidAmount != "" || r.PlatformSerialNo != "") {
			t.Error("invented transaction")
		}
		notice := legacyPayoutWire(t, state, code, true, nil)
		n, err := c.VerifyLegacyPayoutNotifyDetail(notice, order)
		final := state == "204" || state == "205" || state == "208"
		if (err == nil) != final || (n != nil) != final {
			t.Error("notice", state, err)
		}
		b, _ := json.Marshal([]any{order, r, n})
		if strings.Contains(string(b), "private-") {
			t.Error("account or name exposed")
		}
	}
}

func TestLegacyPayoutDetailRejectsChangedIdentity(t *testing.T) {
	order := legacyPayoutRecord()
	for name, edit := range map[string]func(map[string]any){
		"wrong merchant":        func(m map[string]any) { m["userNo"] = "OTHER" },
		"wrong payee":           func(m map[string]any) { m["receiverNameEnc"] = "OTHER" },
		"wrong card":            func(m map[string]any) { m["receiverAccountNoEnc"] = "OTHER" },
		"wrong order":           func(m map[string]any) { m["merchantOrderNo"] = "TESTPAYOUT02" },
		"wrong sub merchant":    func(m map[string]any) { m["tradeMerchantNo"] = "X" },
		"wrong amount":          func(m map[string]any) { m["paidAmount"] = "1.21" },
		"missing fee":           func(m map[string]any) { delete(m, "fee") },
		"invalid fee":           func(m map[string]any) { m["fee"] = "0.001" },
		"different platform ID": func(m map[string]any) { m["platformSerialNo"] = "Y" },
		"unsigned extension":    func(m map[string]any) { m["paid_amount"] = "1.20" },
		"success and error":     func(m map[string]any) { m["errorCode"] = "300002011" },
		"missing transaction":   func(m map[string]any) { delete(m, "platformSerialNo") },
		"wrong type":            func(m map[string]any) { m["paidAmount"] = true },
	} {
		t.Run(name, func(t *testing.T) {
			c := legacyPayoutGateway(t, legacyPayoutWire(t, "205", "", false, edit))
			if v, err := c.QueryLegacyPayoutDetail(t.Context(), order); v != nil || err == nil {
				t.Error("bad query accepted")
			}
			if v, err := c.VerifyLegacyPayoutNotifyDetail(legacyPayoutWire(t, "205", "", true, edit), order); v != nil || err == nil {
				t.Error("wrong notification accepted")
			}
		})
	}
	c := legacyPayoutGateway(t, legacyPayoutWire(t, "214", "300002014", false, nil))
	if r, err := c.QueryLegacyPayoutDetail(t.Context(), order); r != nil || !errors.Is(err, ErrIdentity) {
		t.Error("absent order with known platform transaction")
	}
	for _, code := range []string{"300002011", "300002014", "300002015", "300003017", "300003020"} {
		raw := legacyPayoutWire(t, "204", code, true, nil)
		if v, err := c.VerifyLegacyPayoutNotifyDetail(raw, order); v != nil || err == nil {
			t.Error("unconfirmed treated as terminal")
		}
	}
	raw := legacyPayoutWire(t, "205", "", true, nil)
	if _, err := c.VerifyLegacyPayoutNotifyDetail([]byte(strings.Replace(string(raw), "1.20", "1.21", 1)), order); !errors.Is(err, gopay.VerifySignatureErr) {
		t.Error("changed original signature")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.QueryLegacyPayoutDetail(ctx, order); !errors.Is(err, context.Canceled) {
		t.Error("cancellation ignored")
	}
	order.PaidAmount = "1.200"
	if _, err := c.VerifyLegacyPayoutNotifyDetail(raw, order); !errors.Is(err, ErrInput) {
		t.Error("invalid expectation")
	}
	if _, err := c.QueryLegacyPayoutDetail(t.Context(), order); !errors.Is(err, ErrInput) {
		t.Error("invalid query")
	}
}
