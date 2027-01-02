package yeepay

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"strings"
	"testing"
)

func TestPayoutBusinessResponseDoesNotAssumePaid(t *testing.T) {
	var pending = json.RawMessage(`{"returnCode":"UA00000","status":"REQUEST_ACCEPT","requestNo":"PAYOUTTEST_1"}`)
	var data, err = parsePayoutResponse(pending, nil)
	if err != nil || string(data) != string(pending) {
		t.Fatalf("accepted result lost: %s %v", data, err)
	}
	var rejected = json.RawMessage(`{"returnCode":"UA30045","returnMsg":"风控拦截","requestNo":"PAYOUTTEST_1"}`)
	data, err = parsePayoutResponse(rejected, nil)
	if err == nil || string(data) != string(rejected) {
		t.Fatalf("provider rejection must retain evidence: %s %v", data, err)
	}
	var transportErr = errors.New("request timed out")
	if _, err := parsePayoutResponse(nil, transportErr); !errors.Is(err, transportErr) {
		t.Fatal("transport failure must remain uncertain")
	}
	if _, err := parsePayoutResponse(json.RawMessage(`{"status":"SUCCESS"}`), nil); err == nil {
		t.Fatal("missing business code must not be accepted")
	}
}

func TestPayoutParamsBindMerchantWithoutMutatingInput(t *testing.T) {
	var input = map[string]string{
		"requestNo": "PAYOUTTEST_1", "orderAmount": "0.01",
		"receiveType": "REAL_TIME", "receiverAccountNo": "FIXTURE_ACCOUNT",
		"receiverAccountName": "测试账号", "bankAccountType": "DEBIT_CARD",
		"receiverBankCode": "ICBC",
	}
	var params, err = buildPayoutParams("merchant", "", input)
	if err != nil || params["merchantNo"] != "merchant" || params["parentMerchantNo"] != "merchant" {
		t.Fatalf("merchant binding failed: %v", err)
	}
	if _, found := input["merchantNo"]; found {
		t.Fatal("input was mutated")
	}
	input["merchantNo"] = "another-merchant"
	if _, err := buildPayoutParams("merchant", "", input); err == nil {
		t.Fatal("request must not override configured merchant")
	}
	delete(input, "merchantNo")
	delete(input, "receiverBankCode")
	if _, err := buildPayoutParams("merchant", "", input); err == nil {
		t.Fatal("missing bank identification must be rejected before dispatch")
	}
}

func TestPayoutNilClient(t *testing.T) {
	var client *Client
	if _, err := client.CreatePayout(nil); err == nil {
		t.Fatal("nil client must fail before I/O")
	}
	if _, err := client.QueryPayout("PAYOUTTEST_1"); err == nil {
		t.Fatal("nil client must fail before I/O")
	}
}

func TestValidatePayoutParams(t *testing.T) {
	var input = map[string]string{
		"requestNo": "REQUEST", "orderAmount": "0.01", "receiveType": "REAL_TIME",
		"receiverAccountNo": "demo", "receiverAccountName": "holder",
		"bankAccountType": "DEBIT_CARD", "receiverBankCode": "BANK",
	}
	for _, account := range []string{"DEBIT_CARD", "CREDIT_CARD", "QUASI_CREDIT_CARD", "PASSBOOK", "UNIT_SETTLE_CARD", "PUBLIC_CARD"} {
		for _, how := range []string{"REAL_TIME", "TWO_HOUR", "NEXT_DAY"} {
			v := maps.Clone(input)
			v["bankAccountType"], v["receiveType"] = account, how
			if err := ValidatePayoutParams("merchant", "", v); err != nil {
				t.Fatal(account, how, err)
			}
		}
	}
	for key, value := range map[string]string{
		"receiveType": "PAY_NOW", "bankAccountType": "X", "terminalType": "DEVICE", "feeChargeSide": "OTHER",
		"receiverAccountNo": strings.Repeat("A", 33), "receiverAccountName": strings.Repeat("某", 65),
		"branchBankCode": strings.Repeat("x", 33), "comments": "a\nname", "remark": "\xff",
		"requestNo": strings.Repeat("X", 33), "orderAmount": "0", "merchantNo": "M",
		"notifyUrl": "https://notify.invalid/" + strings.Repeat("x", 120),
	} {
		v := maps.Clone(input)
		v[key] = value
		if err := ValidatePayoutParams("M", "P", v); err == nil {
			t.Errorf("accepted invalid %s", key)
		}
	}
	for _, id := range []string{"", " X", "X\nY", strings.Repeat("X", 33)} {
		if ValidatePayoutParams(id, "", input) == nil {
			t.Error("invalid merchant accepted")
		}
	}
}

func TestQueryPayoutDetail(t *testing.T) {
	m, p := testKeys(t)
	const body = `{"result":{"returnCode":"UA00000","requestNo":"Q","merchantNo":"M","orderNo":"Y","status":"SUCCESS","orderAmount":"1.20","receiveAmount":1.10,"debitAmount":"1.30","fee":0.10,"bankOrderNo":"B","isReversed":true}}`
	c := signedYOPFixture(t, m, p, body)
	v, err := c.QueryPayoutDetail(t.Context(), "Q", "1.2")
	if err != nil || !v.IsReversed || v.OrderAmount != "1.20" || v.ReceiveAmount != "1.10" || v.DebitAmount != "1.30" || v.Fee != "0.10" || v.BankOrderNo != "B" {
		t.Fatal("payout fields lost", err)
	}
	for _, status := range []string{"REQUEST_ACCEPT", "REQUEST_RECEIVE", "REMITING", "SUCCESS", "FAIL", "CANCELED"} {
		raw := strings.NewReplacer("SUCCESS", status, "true", "false").Replace(body)
		v, err := signedYOPFixture(t, m, p, raw).QueryPayoutDetail(t.Context(), "Q", "1.20")
		if err != nil || v.Status != status || v.IsReversed {
			t.Error(status, err)
		}
	}
	for _, pair := range [][2]string{{"1.20", "120"}, {"1.20", "1.10"}, {"1.30", "-1"}, {"0.10", "1e1"}, {"SUCCESS", "REMITING"}, {"SUCCESS", "OTHER"}, {`"Q"`, `"other"`}, {`"Y"`, `""`}, {`"M"`, `"OTHER"`}, {"UA00000", "UA30001"}} {
		raw := strings.Replace(body, pair[0], pair[1], 1)
		if got, err := signedYOPFixture(t, m, p, raw).QueryPayoutDetail(t.Context(), "Q", "1.20"); got != nil || err == nil {
			t.Errorf("accepted changed %s", pair[0])
		}
	}
	if v, err := c.QueryPayoutDetail(t.Context(), "Q", "0"); !errors.Is(err, ErrInput) || v != nil {
		t.Error("invalid amount")
	}
}

func TestPayoutQueryContextCancellation(t *testing.T) {
	var service offlineService
	c, err := NewClientWithSecurity(Config{AppKey: "a", MerchantNo: "m"}, &service)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.QueryPayoutContext(ctx, "PAYOUTTEST_1"); !errors.Is(err, context.Canceled) {
		t.Fatalf("payout query cancellation lost: %v", err)
	}
}
