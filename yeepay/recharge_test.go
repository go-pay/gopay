package yeepay

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

const rechargeFixture = `{"returnCode":"UA00000","returnMsg":"ok","merchantNo":"M","requestNo":"REQ","orderNo":"YP","orderAmount":1.20,"status":"INIT"}`

func TestRechargeSeparateTransport(t *testing.T) {
	m, p := testKeys(t)
	wire := `{"result":` + rechargeFixture + "}"
	c := signedYOPFixture(t, m, p, wire)
	order := RechargeRequest{RequestNo: "REQ", Amount: "1.20", PayType: "BANK_TRANSFER"}
	req, err := c.BuildRechargeRequest(t.Context(), order)
	if err != nil {
		t.Fatal(err)
	}
	response, err := c.httpClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil || response.StatusCode != 200 {
		t.Fatal("unexpected transport response")
	}
	for _, tc := range []struct{ change, method string }{
		{"valid", "BANK_TRANSFER"}, {"wrong-amount", "BANK_TRANSFER"}, {"wrong-number", "BANK_TRANSFER"},
		{"signature", "BANK_TRANSFER"}, {"duplicate-header", "BANK_TRANSFER"}, {"product", "BANK_TRANSFER_AUTO"}, {"missing", ""},
	} {
		expected := order.original()
		expected.PayType = tc.method
		h := response.Header.Clone()
		switch tc.change {
		case "wrong-amount":
			expected.Amount = "1.21"
		case "wrong-number":
			expected.RequestNo = "OTHER"
		case "signature":
			h.Del("X-Yop-Sign")
		case "duplicate-header":
			h.Add("X-Yop-Sign", h.Get("X-Yop-Sign"))
		}
		v, e := c.VerifyRechargeResponse(t.Context(), h, body, expected)
		if (v != nil) != (tc.change == "valid") || (e == nil) != (tc.change == "valid") {
			t.Error("separate verification", tc.change, e)
		}
	}
}

func TestRechargeChannels(t *testing.T) {
	m, p := testKeys(t)
	for _, tc := range []struct {
		method, field, extraResponse string
		extra                        map[string]string
	}{
		{"BANK_TRANSFER", "", `"remitComment":"private-code",`, nil},
		{"B2C", "requestExtParams4NetPay", `"payUrl":"https://cashier.invalid/launch",`, map[string]string{"bankCode": "BANK", "redirectUrl": "https://merchant.invalid/back"}},
		{"B2B", "requestExtParams4NetPay", `"payUrl":"https://cashier.invalid/launch",`, map[string]string{"bankCode": "BANK", "redirectUrl": "https://merchant.invalid/back"}},
		{"BANK_PAY", "requestExtParams4BankPay", "", map[string]string{"bankCode": "BOL", "bankPayCertificate": "private-certificate", "userRequestIP": "192.0.2.1", "bankUsage": "TRANSFER"}},
		{"BANK_PAY", "requestExtParams4BankPay", "", map[string]string{"bankCode": "XIB", "bankAccountNo": "private-account"}},
		{"QUICK_PUBLIC", "quickPublicRequestDTO", "", map[string]string{"bankCode": "XWB", "bankCardNo": "private-account"}},
		{"QUICK_PUBLIC", "quickPublicRequestDTO", "", map[string]string{}},
	} {
		t.Run(tc.method, func(t *testing.T) {
			req := RechargeRequest{RequestNo: "REQ", Amount: "1.20", PayType: tc.method, AccountType: "MARKET_ACCOUNT", FeeType: "INTER", NotifyURL: "https://merchant.invalid/notify", Remark: "充值", MacAddress: "00:00:00:00:00:00", Extra: tc.extra}
			public, _ := json.Marshal(req)
			if strings.Contains(string(public), "private-") {
				t.Fatal("sensitive extension serialized")
			}
			body := `{"result":{` + tc.extraResponse + rechargeFixture[1:] + "}"
			c := signedYOPFixture(t, m, p, body)
			base := c.httpClient.Transport
			calls := 0
			c.SetHttpClient(&http.Client{Transport: yeepayRoundTripFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.Method != "POST" || r.URL.String() != "https://gateway.invalid/yop-center/rest/v1.0/account/recharge" || r.Header.Get("Content-Type") != "application/json" {
					t.Fatal("wrong recharge endpoint")
				}
				payload, err := io.ReadAll(r.Body)
				var fields map[string]json.RawMessage
				if err != nil || json.Unmarshal(payload, &fields) != nil {
					t.Fatal("invalid JSON body")
				}
				if tc.field != "" {
					expected, _ := json.Marshal(tc.extra)
					if string(fields[tc.field]) != string(expected) {
						t.Fatal("missing or double encoded bank fields")
					}
					delete(fields, tc.field)
				}
				if len(fields) != 10 || string(fields["amount"]) != "1.20" || string(fields["merchantNo"]) != `"M"` || string(fields["parentMerchantNo"]) != `"P"` || string(fields["requestNo"]) != `"REQ"` || string(fields["payType"]) != `"`+tc.method+`"` || string(fields["accountType"]) != `"MARKET_ACCOUNT"` || string(fields["feeType"]) != `"INTER"` {
					t.Fatal("wrong recharge payload")
				}
				return base.RoundTrip(r)
			})})
			got, err := c.Recharge(t.Context(), req)
			if err != nil || got.OrderAmount != "1.20" || got.Status != "INIT" || got.OrderNo != "YP" || calls != 1 {
				t.Fatal("recharge mismatch", err)
			}
			if (got.PayURL != "") != (tc.method == "B2B" || tc.method == "B2C") || (got.RemitComment != "") != (tc.method == "BANK_TRANSFER") {
				t.Fatal("wrong launch material")
			}
		})
	}
}

func TestRechargePreflight(t *testing.T) {
	m, p := testKeys(t)
	c := signedYOPFixture(t, m, p, "{}")
	c.SetHttpClient(&http.Client{Transport: yeepayRoundTripFunc(func(*http.Request) (*http.Response, error) { t.Fatal("invalid request dispatched"); return nil, nil })})
	base := RechargeRequest{RequestNo: "REQ", Amount: "1.20", PayType: RechargeBankTransfer}
	if err := base.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		method string
		extra  map[string]string
	}{
		{"BANK_TRANSFER_AUTO", nil}, {"BANK_TRANSFER", map[string]string{"bankCode": "BOL"}},
		{"B2C", nil}, {"B2B", map[string]string{"bankCode": "BOL", "redirectUrl": "http://wrong.invalid"}},
		{"B2C", map[string]string{"bankCode": "BOL", "redirectUrl": "https://return.invalid", "requestNo": "X"}},
		{"BANK_PAY", map[string]string{"bankCode": "BOL", "bankAccountNo": "A"}},
		{"BANK_PAY", map[string]string{"bankCode": "BOL", "bankPayCertificate": "S", "userRequestIP": "invalid"}},
		{"BANK_PAY", map[string]string{"bankCode": "BOL", "bankPayCertificate": "S", "userRequestIP": "192.0.2.1", "bankUsage": "PAY"}},
		{"BANK_PAY", map[string]string{"bankCode": "XIB"}}, {"BANK_PAY", map[string]string{"bankCode": "OTHER", "bankAccountNo": "A"}},
		{"QUICK_PUBLIC", nil}, {"QUICK_PUBLIC", map[string]string{"bankCode": "WEBANK"}}, {"QUICK_PUBLIC", map[string]string{"bankCardNo": strings.Repeat("0", 65)}},
		{"QUICK_PUBLIC", map[string]string{"bankCode bankCardNo": "BOL"}},
	} {
		r := base
		r.PayType, r.Extra = tc.method, tc.extra
		if got, err := c.Recharge(t.Context(), r); got != nil || !errors.Is(err, ErrInput) {
			t.Error("invalid bank parameters", tc.method)
		}
	}
	for _, edit := range []func(*RechargeRequest){
		func(r *RechargeRequest) { r.Amount = "0.00" }, func(r *RechargeRequest) { r.Amount = "0.001" }, func(r *RechargeRequest) { r.Amount = "01.00" },
		func(r *RechargeRequest) { r.Amount = "1e2" }, func(r *RechargeRequest) { r.RequestNo = strings.Repeat("A", 33) }, func(r *RechargeRequest) { r.AccountType = "UNKNOWN" },
		func(r *RechargeRequest) { r.FeeType = "WRONG" }, func(r *RechargeRequest) { r.NotifyURL = "http://notify.invalid" },
		func(r *RechargeRequest) { r.Remark = "a\nb" },
	} {
		r := base
		edit(&r)
		if err := r.Validate(); !errors.Is(err, ErrInput) {
			t.Error("invalid recharge field")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if v, err := c.Recharge(ctx, base); v != nil || !errors.Is(err, context.Canceled) {
		t.Error("cancellation ignored")
	}
	if v, err := (*Client)(nil).Recharge(t.Context(), base); v != nil || !errors.Is(err, ErrConfig) {
		t.Error("nil client")
	}
}

func TestRechargeSignedStatusAndIdentity(t *testing.T) {
	m, p := testKeys(t)
	req := RechargeRequest{RequestNo: "REQ", Amount: "1.20", PayType: RechargeBankTransfer}
	query := strings.Replace(rechargeFixture, "{", `{"payType":"BANK_TRANSFER","fee":"0.10","creditAmount":1.10,`, 1)
	for _, tc := range []struct {
		state         string
		submit, query bool
	}{
		{"INIT", true, true}, {"SUCCESS", true, true}, {"FAIL", true, true}, {"PAY_SUCCESS", true, false}, {"ACCOUNTING", false, true}, {"ACCOUNTING_EXCEPTION", false, true}, {"CANCELED", false, true}, {"REQUEST_ACCEPT", false, false}, {"", false, false},
	} {
		c := signedYOPFixture(t, m, p, `{"result":`+strings.Replace(rechargeFixture, "INIT", tc.state, 1)+"}")
		r, err := c.Recharge(t.Context(), req)
		if (err == nil) != tc.submit || (r != nil) != tc.submit {
			t.Error("unexpected submission state", tc.state, err)
		}
		c = signedYOPFixture(t, m, p, `{"result":`+strings.Replace(query, "INIT", tc.state, 1)+"}")
		r, err = c.QueryRechargeDetail(t.Context(), req.original())
		if (err == nil) != tc.query || (r != nil) != tc.query {
			t.Error("unexpected query state", tc.state, err)
		}
		if r != nil && (r.Fee != "0.10" || r.CreditAmount != "1.10" || r.OrderAmount != "1.20") {
			t.Error("credit confused with order amount")
		}
	}
	for i, pair := range [][2]string{
		{"1.20", "1.21"}, {"UA00000", "UA000000"}, {"returnCode", "ReturnCode"}, {`"M"`, `"OTHER"`}, {"REQ", "OTHER"}, {"requestNo", "RequestNO"},
		{"orderAmount", "amount"}, {"orderNo", "OrderNo"}, {`"YP"`, `""`}, {"{", `{"isReversed":false,`}, {"{", `{"parentMerchantNo":"OTHER",`},
		{"{", `{"accountType":"FEE_ACCOUNT",`}, {"{", `{"payType":"B2B",`}, {"{", `{"payUrl":"https://cashier.invalid",`},
		{"{", `{"orderNo":"YP",`}, {"{", `{"fee":"1e2",`},
	} {
		raw := strings.Replace(rechargeFixture, pair[0], pair[1], 1)
		c := signedYOPFixture(t, m, p, `{"result":`+raw+"}")
		if v, err := c.Recharge(t.Context(), req); err == nil || v != nil {
			t.Error("wrong acknowledgement", i)
		}
	}
	for _, pair := range [][2]string{{"creditAmount", "CreditAmount"}, {"1.20", "1.21"}, {"1.10", "-0.10"}, {"BANK_TRANSFER", "B2C"}, {"YP", "OTHER"}, {"payType", "ignored"}} {
		c := signedYOPFixture(t, m, p, `{"result":`+strings.Replace(query, pair[0], pair[1], 1)+"}")
		expected := req.original()
		expected.OrderNo = "YP"
		if v, err := c.QueryRechargeDetail(t.Context(), expected); v != nil || err == nil {
			t.Error("wrong signed query", pair[0])
		}
	}
	for _, known := range []bool{true, false} {
		expected := req.original()
		expected.OrderNo = "YP"
		if !known {
			expected.RequestNo = ""
		}
		c := signedYOPFixture(t, m, p, `{"result":`+query+"}")
		base := c.httpClient.Transport
		c.SetHttpClient(&http.Client{Transport: yeepayRoundTripFunc(func(r *http.Request) (*http.Response, error) {
			q := r.URL.Query()
			if r.Method != "GET" || r.URL.Path != "/yop-center/rest/v1.0/account/recharge/query" || len(q) != 3 || q.Get("merchantNo") != "M" || q.Get("parentMerchantNo") != "P" ||
				known && q.Get("requestNo") != "REQ" || !known && q.Get("orderNo") != "YP" {
				t.Fatal("wrong query locator")
			}
			return base.RoundTrip(r)
		})})
		if _, err := c.QueryRechargeDetail(t.Context(), expected); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRechargeNotification(t *testing.T) {
	m, p := testKeys(t)
	c := signedYOPFixture(t, m, p, "{}")
	v := RechargeOrder{RequestNo: "REQ", OrderNo: "YP", Amount: "1.20", PayType: "B2B", AccountType: "FEE_ACCOUNT"}
	const data = `{"merchantNo":"M","requestNo":"REQ","orderNo":"YP","amount":"1.20","accountType":"FEE_ACCOUNT","fee":"0.10","payType":"B2B","status":"SUCCESS"}`
	wire := func(body string) []byte {
		return []byte(url.Values{"customerIdentification": {"app_demo"}, "response": {notice(t, &m.PublicKey, p, body, "")}}.Encode())
	}
	for _, state := range []string{"SUCCESS", "FAIL", "ACCOUNTING_EXCEPTION", "PAY_SUCCESS", "INIT", "CANCELED", "ACCOUNTING", "UNKNOWN"} {
		form := wire(strings.Replace(data, "SUCCESS", state, 1))
		got, err := c.VerifyRechargeNotify(t.Context(), form, v)
		valid := state == "SUCCESS" || state == "FAIL" || state == "ACCOUNTING_EXCEPTION"
		if (err == nil) != valid || (got != nil) != valid {
			t.Error("notification state", state, err)
		}
		if _, err := c.VerifyPayoutNotify(t.Context(), form); err == nil {
			t.Fatal("recharge confused with payout")
		}
	}
	for _, pair := range [][2]string{{"REQ", "OTHER"}, {"YP", "OTHER"}, {"1.20", "1.10"}, {"B2B", "B2C"}, {"FEE_ACCOUNT", "FUND_ACCOUNT"}, {"amount", "Amount"}, {"amount", "orderAmount"}, {"{", `{"orderAmount":"1.20",`}, {"{", `{"receiveAmount":"1.20",`}} {
		if got, err := c.VerifyRechargeNotify(t.Context(), wire(strings.Replace(data, pair[0], pair[1], 1)), v); err == nil || got != nil {
			t.Error("foreign recharge notice", pair[0])
		}
	}
	for _, invalid := range []RechargeOrder{{Amount: "1.00"}, {OrderNo: "x y", Amount: "1.00"}, {RequestNo: "A", Amount: "0"}, {OrderNo: "X", Amount: "1", PayType: "OTHER"}, {RequestNo: "A", Amount: "1", AccountType: "UNKNOWN"}} {
		if _, err := c.VerifyRechargeNotify(t.Context(), nil, invalid); !errors.Is(err, ErrInput) {
			t.Fatal("invalid notification expectation")
		}
		if _, err := c.QueryRechargeDetail(t.Context(), invalid); !errors.Is(err, ErrInput) {
			t.Fatal("invalid query expectation")
		}
	}
}

func TestRechargeInvalidJSONAmount(t *testing.T) {
	signer := &offlineService{}
	c, err := NewClientWithSecurity(Config{AppKey: "a", MerchantNo: "m"}, signer)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"01.23", "00.10", "0.00", "1.200", "1e2", "-1.00"} {
		order := RechargeRequest{RequestNo: "R", Amount: value, PayType: RechargeBankTransfer}
		if !errors.Is(order.Validate(), ErrInput) {
			t.Fatal("invalid recharge number accepted")
		}
		if got, err := c.BuildRechargeRequest(t.Context(), order); got != nil || !errors.Is(err, ErrInput) {
			t.Fatal("signed invalid amount", err)
		}
	}
	if signer.called != 0 {
		t.Fatal("signed an invalid amount")
	}
}
