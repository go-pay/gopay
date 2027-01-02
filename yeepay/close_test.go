package yeepay

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
)

func TestCloseProductResponseCodes(t *testing.T) {
	m, p := testKeys(t)
	for _, tc := range []struct {
		trade bool
		code  string
		ok    bool
	}{
		{true, "OPR00000", true}, {true, "00000", false}, {false, "00000", true}, {false, "OPR00000", false},
	} {
		c := signedYOPFixture(t, m, p, `{"result":{"code":"`+tc.code+`","message":"ok","orderId":"O","merchantNo":"M","parentMerchantNo":"P"}}`)
		var err error
		if tc.trade {
			_, err = c.CloseTrade(t.Context(), "O", "")
		} else {
			_, err = c.CloseAggregate(t.Context(), "O")
		}
		if (err == nil) != tc.ok {
			t.Errorf("trade=%v code=%s wrong receipt classification", tc.trade, tc.code)
		}
	}
	c := signedYOPFixture(t, m, p, `{"result":{"code":"OPR00000","message":"ok","orderId":"O","merchantNo":"M"}}`)
	if _, err := c.CloseTrade(t.Context(), "", strings.Repeat("Y", 33)); err == nil {
		t.Fatal("long YOP trade order accepted")
	}
}

func TestCloseEndpointIdentityAndLimits(t *testing.T) {
	m, p := testKeys(t)
	const trade = `{"result":{"code":"OPR00000","parentMerchantNo":"P","orderId":"ORDER"}}`
	const aggregate = `{"result":{"code":"00000","message":"ok","parentMerchantNo":"P","merchantNo":"M","orderId":"ORDER"}}`
	for _, tc := range []struct {
		body, path, merchant, id, transaction string
		execute                               func(*Client) (json.RawMessage, error)
	}{
		{trade, tradeClosePath, "M", "ORDER", "", func(c *Client) (json.RawMessage, error) { return c.CloseTrade(t.Context(), "ORDER", "") }},
		{trade, tradeClosePath, "", "ORDER", "", func(c *Client) (json.RawMessage, error) { return c.CloseCombinedTrade(t.Context(), "ORDER", "") }},
		{trade, tradeClosePath, "", "", "PLATFORM", func(c *Client) (json.RawMessage, error) { return c.CloseCombinedTrade(t.Context(), "", "PLATFORM") }},
		{aggregate, aggregateClosePath, "M", "ORDER", "", func(c *Client) (json.RawMessage, error) { return c.CloseAggregate(t.Context(), "ORDER") }},
		{aggregate, aggregateClosePath, "M", "", "PLATFORM", func(c *Client) (json.RawMessage, error) {
			return c.CloseAggregateByUniqueOrderNo(t.Context(), "PLATFORM")
		}},
		{`{"result":{"code":"00000","message":"ok"}}`, aggregateClosePath, "M", "ORDER", "", func(c *Client) (json.RawMessage, error) { return c.CloseAggregate(t.Context(), "ORDER") }},
	} {
		c := signedYOPFixture(t, m, p, tc.body)
		next := c.httpClient.Transport
		calls := 0
		c.SetHttpClient(&http.Client{Transport: yeepayRoundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls++
			if r.URL.Path != "/yop-center"+tc.path || r.Method != "POST" || r.ParseForm() != nil || r.Form.Get("parentMerchantNo") != "P" || r.Form.Get("merchantNo") != tc.merchant || r.Form.Has("merchantNo") != (tc.merchant != "") ||
				r.Form.Get("orderId") != tc.id || r.Form.Get("uniqueOrderNo") != tc.transaction || r.Form.Has("orderId") == r.Form.Has("uniqueOrderNo") {
				t.Error("invalid close identifiers")
			}
			return next.RoundTrip(r)
		})})
		if v, err := tc.execute(c); err != nil || len(v) == 0 || calls != 1 {
			t.Error("close failed", err)
		}
	}
	for _, n := range []int{0, 1, 32, 33, 64, 65} {
		id := strings.Repeat("O", n)
		tradeOK, aggregateOK := n > 0 && n <= 32, n > 0 && n <= 64
		if (ValidateTradeClose(id, "") == nil) != tradeOK || (ValidateTradeClose("", id) == nil) != tradeOK ||
			(ValidateAggregateClose(id, "") == nil) != aggregateOK || (ValidateAggregateClose("", id) == nil) != aggregateOK {
			t.Error("wrong identifier limit", n)
		}
	}
	if ValidateAggregateClose("ORDER", "PLATFORM") == nil || ValidateTradeClose("bad order", "") == nil || ValidateAggregateClose("", "bad!") == nil {
		t.Error("invalid locator accepted")
	}
	var empty *Client
	if _, err := empty.CloseTrade(t.Context(), "ID", ""); !errors.Is(err, ErrConfig) {
		t.Fatal("nil client")
	}
	tooLong := signedYOPFixture(t, m, p, trade)
	tooLong.ParentMerchantNo = strings.Repeat("P", 12)
	if _, err := tooLong.CloseTrade(t.Context(), "ORDER", ""); !errors.Is(err, ErrInput) {
		t.Fatal("invalid merchant size")
	}
}

func TestCloseRejectsSignedContradictions(t *testing.T) {
	m, p := testKeys(t)
	for _, bad := range []string{`"merchantNo":"OTHER"`, `"parentMerchantNo":"OTHER"`, `"orderId":"OTHER"`, `"orderId":null`, `"orderId":""`, `"OrderId":"ORDER"`, `"uniqueOrderNo":"!"`, `"merchantNo":123`} {
		c := signedYOPFixture(t, m, p, `{"result":{"code":"00000","message":"ok",`+bad+`}}`)
		if v, err := c.CloseAggregate(t.Context(), "ORDER"); err == nil || v != nil {
			t.Error("wrong signed aggregate response accepted", bad)
		}
	}
	c := signedYOPFixture(t, m, p, `{"result":{"code":"OPR00000","message":"ok","uniqueOrderNo":"OTHER"}}`)
	if v, err := c.CloseTrade(t.Context(), "", "PLATFORM"); !errors.Is(err, ErrIdentity) || v != nil {
		t.Error("mismatched platform transaction")
	}
}
