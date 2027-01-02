package shouxinyi

import (
	"errors"
	"strings"
	"testing"

	"github.com/go-pay/gopay"
)

const transferReturnFixture = `{"merchantId":"M","partnerId":"P","requestId":"R","serialNumber":"TX","amount":"100","currency":"CNY","status":"SUCCESS","reason":"returned"}`
const transferReturnSource = "100#CNY#M#P#returned#R#TX#SUCCESS#"

func TestTransferReturnIsNotSuccess(t *testing.T) {
	f := newMerchantFixture(t)
	body, key := f.reply(t, transferReturnFixture, transferReturnSource)
	var query TransferQueryResponse
	if err := f.client.VerifyResponse(body, key, "R", &query); !errors.Is(err, ErrIdentity) {
		t.Error("bank return accepted as transfer query")
	}
	var refund RefundResponse
	if err := f.client.VerifyResponse(body, key, "R", &refund); !errors.Is(err, ErrIdentity) {
		t.Error("bank return accepted as refund query")
	}
	if _, err := f.client.VerifyTransferCallback(body, key); err == nil {
		t.Error("bank return accepted as successful payout")
	}
	if _, err := f.client.VerifyRefundCallback(body, key, "R", "100"); err == nil {
		t.Error("bank return accepted as successful order refund")
	}
}

const withdrawReturnFixture = `{"merchantId":"M","partnerId":"P","requestId":"R","orderId":"TX","amount":"100","currency":"CNY","status":"SUCCESS","reason":"returned"}`
const withdrawReturnSource = "100#CNY#M#TX#P#returned#R#SUCCESS#"

func TestReturnCallbacks(t *testing.T) {
	f := newMerchantFixture(t)
	transfer := f.client.VerifyTransferReturnCallback
	withdraw := f.client.VerifyWithdrawReturnCallback
	for _, withdrawal := range []bool{true, false} {
		raw, src, check, other := transferReturnFixture, transferReturnSource, transfer, withdraw
		if withdrawal {
			raw, src, check, other = withdrawReturnFixture, withdrawReturnSource, withdraw, transfer
		}
		body, key := f.reply(t, raw, src)
		n, err := check(body, key, "R", "TX", "100")
		if err != nil || n.Status != "SUCCESS" || n.Amount != "100" || n.Reason != "returned" || (n.OrderId == "TX") != withdrawal || (n.SerialNumber == "TX") == withdrawal {
			t.Fatal("valid return rejected", err)
		}
		if n, err := other(body, key, "R", "TX", "100"); n != nil || !errors.Is(err, ErrIdentity) {
			t.Error("other product accepted")
		}
		for _, expected := range [][3]string{{"OTHER", "TX", "100"}, {"R", "OTHER", "100"}, {"R", "TX", "101"}, {"", "TX", "100"}, {"R", "", "100"}, {"R", "TX", "1.00"}} {
			if data, err := check(body, key, expected[0], expected[1], expected[2]); data != nil || err == nil {
				t.Error("wrong original accepted")
			}
		}
		for _, tc := range [][2]string{{"returned", ""}, {"CNY", "USD"}, {"SUCCESS", "FAIL"}, {"P", "Q"}, {"M", "X"}} {
			newPart := tc[1]
			if newPart != "" {
				newPart += "#"
			}
			b, k := f.reply(t, strings.Replace(raw, `"`+tc[0]+`"`, `"`+tc[1]+`"`, 1), strings.Replace(src, tc[0]+"#", newPart, 1))
			if n, err := check(b, k, "R", "TX", "100"); n != nil || !errors.Is(err, ErrIdentity) {
				t.Error("signed contradictory return accepted", tc[0], err)
			}
		}
		b, k := f.reply(t, raw, "")
		if n, err := check(b, k, "R", "TX", "100"); n != nil || !errors.Is(err, gopay.VerifySignatureErr) {
			t.Error("unsigned return")
		}
		b, k = f.reply(t, strings.Replace(raw, "100", "101", 1), src)
		if n, err := check(b, k, "R", "TX", "101"); n != nil || !errors.Is(err, gopay.VerifySignatureErr) {
			t.Error("modified signed amount")
		}
		b, k = f.reply(t, strings.Replace(raw, "reason", "Reason", 1), src)
		if n, err := f.client.VerifyTransferCallback(b, k); n != nil || err == nil {
			t.Error("case alias accepted")
		}
	}
	const plain = `{"merchantId":"M","partnerId":"P","requestId":"R","serialNumber":"TX","amount":"100","currency":"CNY","status":"SUCCESS"}`
	b, k := f.reply(t, plain, "100#CNY#M#P#R#TX#SUCCESS#")
	if n, err := transfer(b, k, "R", "TX", "100"); n != nil || !errors.Is(err, ErrIdentity) {
		t.Error("ordinary payout reported as returned")
	}
	if n, err := f.client.VerifyTransferCallback(b, k); n == nil || err != nil {
		t.Error("valid payout no longer accepted")
	}
	b, k = f.reply(t, strings.Replace(transferReturnFixture, "{", `{"orderId":"TX",`, 1), "100#CNY#M#TX#P#returned#R#TX#SUCCESS#")
	for _, check := range []func([]byte, string, string, string, string) (*BankReturn, error){transfer, withdraw} {
		if n, err := check(b, k, "R", "TX", "100"); n != nil || !errors.Is(err, ErrIdentity) {
			t.Error("mixed product return")
		}
	}
}
