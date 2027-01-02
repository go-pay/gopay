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

func TestBalanceQuery(t *testing.T) {
	c := New("M", "fixture-secret", true)
	var endpoint, raw string
	calls := 0
	c.SetHTTPClient(&http.Client{Transport: queryFixtureTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		var request map[string]string
		if r.Method != "POST" || r.URL.String() != "https://www.joinpay.com/payment/pay/"+endpoint ||
			r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(r.Body).Decode(&request) != nil ||
			len(request) != 2 || request["userNo"] != "M" || request["hmac"] != strings.ToUpper(unionFixtureSign("M")) {
			t.Fatal("unexpected balance request")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(raw)), Request: r}, nil
	})})
	const settlement = `"useAbleSettAmount":10.00,"availableSettAmountFrozen":"0.10"`
	const receipt = `"useAbleAdvanceAmount":"9.50","currentAdvanceAmount":0.00,"usedAdvanceAmount":"0","advanceFrozenAmount":1.2`
	makeReply := func(code, merchant, currency, name, fields, source string, quoted bool) string {
		data := `{"userNo":"` + merchant + `","userName":"` + name + `","currency":` + currency + `,` + fields + `,"hmac":"` + unionFixtureSign(code+"ok"+merchant+name+currency+source) + `"}`
		if quoted {
			b, _ := json.Marshal(data)
			data = string(b)
		}
		return `{"statusCode":"` + code + `","message":"ok","data":` + data + `}`
	}
	for _, quoted := range []bool{true, false} {
		endpoint = "accountBalanceQuery"
		raw = makeReply("2001", "M", "201", "Name", settlement, "10.000.10", quoted)
		a, err := c.QueryAccountBalance(t.Context())
		if err != nil || a.Currency != "201" || a.UserNo != "M" || a.UseAbleSettAmount != "10.00" || a.AvailableSettAmountFrozen != "0.10" || a.StatusCode != 2001 {
			t.Fatal("wrong settlement balance", err)
		}
		raw = strings.Replace(raw, "10.00", "10.01", 1)
		if v, err := c.QueryAccountBalance(t.Context()); v != nil || !errors.Is(err, gopay.VerifySignatureErr) {
			t.Error("changed settlement balance accepted")
		}
		endpoint = "advanceAccountBalanceResultQuery"
		raw = makeReply("2001", "M", "201", "Name", receipt, "9.500.0001.2", quoted)
		raw = strings.Replace(raw, `"2001"`, "2001", 1)
		adv, err := c.QueryAdvanceBalance(t.Context())
		if err != nil || adv.Currency != "201" || adv.UserNo != "M" || adv.UseAbleAdvanceAmount != "9.50" || adv.AdvanceFrozenAmount != "1.2" || adv.CurrentAdvanceAmount != "0.00" || adv.UsedAdvanceAmount != "0" {
			t.Fatal("wrong collection balance", err)
		}
		raw = makeReply("2001", "M", "201", "Name", settlement, "10.000.10", quoted)
		if v, err := c.QueryAdvanceBalance(t.Context()); v != nil || err == nil {
			t.Error("wrong account type")
		}
	}
	endpoint = "accountBalanceQuery"
	for i, body := range []string{
		makeReply("2002", "M", "201", "Name", settlement, "10.000.10", false),
		makeReply("2001", "M", "201", "", settlement, "10.000.10", false),
		makeReply("2001", "OTHER", "201", "Name", settlement, "10.000.10", true),
		makeReply("2001", "M", "202", "Name", settlement, "10.000.10", false),
		makeReply("2001", "M", "201", "Name", settlement+`,"errorCode":"REJECTED"`, "10.000.10REJECTED", true),
		makeReply("2001", "M", "201", "Name", settlement+`,"usedAdvanceAmount":42`, "10.000.10", false),
		makeReply("2001", "M", "201", "Name", `"useAbleSettAmount":0`, "0", false),
		makeReply("2001", "M", "201", "Name", `"useAbleSettAmount":null,"availableSettAmountFrozen":0`, "0", false),
		makeReply("2001", "M", "201", "Name", `"useAbleSettAmount":10.001,"availableSettAmountFrozen":0`, "10.0010", false),
		makeReply("2001", "M", "201", "Name", `"useAbleSettAmount":1e1,"availableSettAmountFrozen":0`, "1e10", true),
	} {
		raw = body
		if v, err := c.QueryAccountBalance(t.Context()); v != nil || err == nil {
			t.Error("inconsistent account accepted", i)
		}
	}
	before := calls
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.QueryAdvanceBalance(ctx); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	if _, err := c.QueryAccountBalance(nil); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	if _, err := (*JoinClient)(nil).QueryAdvanceBalance(t.Context()); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	if calls != before {
		t.Fatal("invalid requests dispatched")
	}
}
