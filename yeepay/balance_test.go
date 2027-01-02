package yeepay

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestBalanceRequestContract(t *testing.T) {
	m, p := testKeys(t)
	const reply = `{"result":{"returnCode":"AM00000","merchantNo":"M","ypAccountBookNo":"B","accountBookType":"PERSON","balance":"10.00","freezeBalance":0.00}}`
	c := signedYOPFixture(t, m, p, reply)
	transport := c.httpClient.Transport
	c.SetHttpClient(&http.Client{Transport: yeepayRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		expected := url.Values{"merchantNo": {"M"}, "parentMerchantNo": {"P"}, "ypAccountBookNo": {"B"}}
		if r.Method != "GET" || r.URL.Path != "/yop-center/rest/v1.0/account/account-manage/account/query" || r.URL.RawQuery != expected.Encode() {
			t.Error("account book query must identify merchant, parent and book")
		}
		return transport.RoundTrip(r)
	})})
	if _, err := c.AccountPreparationContext(t.Context(), "accountBook", map[string]string{"ypAccountBookNo": "B"}); err != nil {
		t.Fatal(err)
	}
}

func TestBalanceIdentityAndAmount(t *testing.T) {
	m, p := testKeys(t)
	const fund = `{"returnCode":"UA00000","merchantNo":"M","accountStatus":"FROZEN_DEBIT","balance":10.00,"accountNo":"A"}`
	const all = `{"returnCode":"UA00000","merchantNo":"M","initiateMerchantNo":"P","totalAccountBalance":"10.10","accountInfoList":[{"accountType":"FUND_ACCOUNT","accountStatus":"AVAILABLE","balance":10.00},{"accountType":"FEE_ACCOUNT","balance":"0.10"}]}`
	const book = `{"returnCode":"AM00000","merchantNo":"M","ypAccountBookNo":"B","merchantAccountBookNo":"ABC","accountBookType":"PERSON","balance":"1.01","freezeBalance":0.00,"certificateNo":"private-id","bindCardList":[{"bankCardNo":"private-card"}]}`
	fixture := func(raw string) *Client { return signedYOPFixture(t, m, p, `{"result":`+raw+"}") }
	for _, tc := range []struct{ raw, method, path string }{
		{fund, "accountBalance", "/rest/v1.0/account/balance/query"},
		{all, "allBalances", "/rest/v1.0/account/accountinfos/query"},
	} {
		c := fixture(tc.raw)
		transport := c.httpClient.Transport
		c.SetHttpClient(&http.Client{Transport: yeepayRoundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.URL.String() != "https://gateway.invalid/yop-center"+tc.path+"?merchantNo=M" || r.Method != "GET" {
				t.Fatal("unexpected request")
			}
			return transport.RoundTrip(r)
		})})
		if tc.method == "accountBalance" {
			v, err := c.QueryAccountBalance(t.Context())
			if err != nil || v.Balance != "10.00" || v.AccountStatus != "FROZEN_DEBIT" {
				t.Fatal("fund balance", err)
			}
		} else {
			v, err := c.QueryAccountBalances(t.Context())
			if err != nil || len(v.AccountInfoList) != 2 || v.TotalAccountBalance != "10.10" || v.AccountInfoList[0].Balance != "10.00" || v.AccountInfoList[1].Balance != "0.10" || v.AccountInfoList[1].AccountStatus != "" {
				t.Fatal("all balances", err)
			}
		}
	}
	b, err := fixture(book).QueryAccountBookBalance(t.Context(), "B")
	if err != nil || b.Balance != "1.01" || b.FreezeBalance != "0.00" || b.YPAccountBookNo != "B" {
		t.Fatal("book balance", err)
	}
	data, err := json.Marshal(b)
	if err != nil || strings.Contains(string(data), "private-") {
		t.Error("account result includes identity or card information")
	}
	large := strings.Repeat("9", 18) + ".01"
	largeFund, err := fixture(strings.Replace(fund, "10.00", large, 1)).QueryAccountBalance(t.Context())
	if err != nil || largeFund.Balance.String() != large {
		t.Fatal("balance rounded through a floating point number")
	}
	for _, tc := range [][2]string{{"UA00000", "AM00000"}, {"FROZEN_DEBIT", "BAD"}, {"10.00", "1e1"}, {"balance", "Balance"}, {`"M"`, `"X"`}, {"10.00", "null"}, {"{", `{"parentMerchantNo":"OTHER",`}, {"{", `{"balance":10.00,`}} {
		if r, err := fixture(strings.Replace(fund, tc[0], tc[1], 1)).QueryAccountBalance(t.Context()); err == nil || r != nil {
			t.Error("wrong fund response", tc[0])
		}
	}
	for _, tc := range [][2]string{{"UA00000", "BAC001"}, {"initiateMerchantNo", "InitiateMerchantNo"}, {`"P"`, `"Q"`}, {"FEE_ACCOUNT", "FUND_ACCOUNT"}, {"FEE_ACCOUNT", "UNKNOWN"}, {"10.10", "0.100"}, {"accountType", "AccountType"}, {"AVAILABLE", "OTHER"}, {"accountInfoList", "otherList"}, {"10.00", "null"}, {"10.00", "1.234"}, {`"balance":"0.10"`, `"status":"0.10"`}} {
		if r, err := fixture(strings.Replace(all, tc[0], tc[1], 1)).QueryAccountBalances(t.Context()); err == nil || r != nil {
			t.Error("wrong account list", tc[0])
		}
	}
	for _, tc := range [][2]string{{"AM00000", "UA00000"}, {`"B"`, `"WRONG"`}, {"ypAccountBookNo", "bookNo"}, {"PERSON", "OTHER"}, {"freezeBalance", "none"}, {"0.00", "null"}, {"1.01", "01.01"}} {
		if r, err := fixture(strings.Replace(book, tc[0], tc[1], 1)).QueryAccountBookBalance(t.Context(), "B"); err == nil || r != nil {
			t.Error("wrong book response", tc[0])
		}
	}
	c := fixture(strings.Replace(fund, "UA00000", "UA00001", 1))
	var business *BusinessError
	if r, err := c.QueryAccountBalance(t.Context()); r != nil || !errors.As(err, &business) || business.Code != "UA00001" {
		t.Error("error code classification")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.QueryAccountBalances(ctx); !errors.Is(err, context.Canceled) {
		t.Error("unexpected cancellation")
	}
	if _, err := c.QueryAccountBookBalance(t.Context(), ""); !errors.Is(err, ErrInput) {
		t.Error("blank account book")
	}
	var blank *Client
	if _, err := blank.QueryAccountBalance(t.Context()); !errors.Is(err, ErrConfig) {
		t.Error("nil fund client")
	}
	if _, err := blank.QueryAccountBookBalance(t.Context(), "B"); !errors.Is(err, ErrConfig) {
		t.Error("nil book client")
	}
	if _, err := blank.QueryAccountBalances(t.Context()); !errors.Is(err, ErrConfig) {
		t.Error("nil list client")
	}
}
