package shouxinyi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/go-pay/gopay"
	"github.com/go-pay/gopay/internal/paywire"
)

func TestClientConfigurationAndRequestBoundaries(t *testing.T) {
	f := newMerchantFixture(t)
	ctx, c := t.Context(), f.client
	if v, err := NewClient("M", "P", nil, &f.platform.PublicKey, ""); v != nil || err == nil {
		t.Fatal("missing key accepted")
	}
	if copy, err := c.WithHTTPClient(nil); copy != nil || err == nil {
		t.Fatal("nil transport accepted")
	}
	if (*Client)(nil).BaseURL() != BaseUrl || (&Client{}).BaseURL() != BaseUrl {
		t.Fatal("wrong default gateway")
	}
	c.SetBaseURL("https://other.invalid/")
	if c.BaseURL() != "https://other.invalid" || c.GetPrivateKey() != f.merchant || c.GetPublicKey() != &f.platform.PublicKey {
		t.Fatal("client configuration changed")
	}
	if _, err := c.Pay(ctx, &PayOrder{}); !errors.Is(err, ErrInput) {
		t.Fatal("empty payment accepted", err)
	}
	if _, err := c.BuildRequest(ctx, Pay, nil); !errors.Is(err, ErrInput) {
		t.Fatal("missing request accepted")
	}
	for _, tc := range []struct {
		id    string
		input any
		want  error
	}{
		{"R", nil, ErrInput},
		{"", map[string]string{}, ErrInput},
		{"R", make(chan string), ErrInput},
		{"R", []string{"R"}, ErrInput},
		{"R", map[string]string{"RequestId": "R"}, ErrInput},
		{"R", map[string]any{"requestId": "R", "amount": json.Number("1e3")}, gopay.SignatureErr},
		{"R", map[string]string{"requestId": "R", "remark": strings.Repeat("a", maxResponseBody-45)}, ErrInput},
	} {
		if req, err := c.buildEnvelope(ctx, Pay, tc.id, tc.input); req != nil || !errors.Is(err, tc.want) {
			t.Fatal("unexpected envelope result", err)
		}
	}
	if !errors.Is(c.VerifyResponse(nil, "", "", nil), ErrInput) {
		t.Fatal("invalid destination accepted")
	}
	if _, err := c.signJSON([]byte("[]")); err == nil {
		t.Fatal("non-object signed")
	}
	if _, err := decryptResponseData("data", "short"); !errors.Is(err, paywire.ErrMessage) {
		t.Fatal(err)
	}
	if _, err := (*Client)(nil).openEnvelope(nil, ""); !errors.Is(err, ErrInput) {
		t.Fatal(err)
	}
	if _, err := c.openEnvelope(nil, ""); err == nil {
		t.Fatal("missing envelope key")
	}
	body, key := f.reply(t, `{"merchantId":"M"}`, "")
	if _, err := c.openEnvelope([]byte(`{"data":"invalid"}`), key); !errors.Is(err, gopay.VerifySignatureErr) {
		t.Fatal("invalid data accepted", err)
	}
	if err := c.authenticate([]byte(`{"hmac":1}`), false); !errors.Is(err, paywire.ErrMessage) {
		t.Fatal("non-string signature accepted", err)
	}
	if len(body) == 0 {
		t.Fatal("missing test envelope")
	}
}

func TestProductTypeIsolation(t *testing.T) {
	for _, tc := range []struct {
		raw string
		dst Response
	}{
		{`{"accountList":[]}`, &OrderResponse{}},
		{`{"queryStatus":"SUCCESS"}`, &TransferOrderResponse{}},
		{`{"availableTransferBalance":"1"}`, &WithdrawResponse{}},
		{`{"withdrawStatus":"SUCCESS"}`, &withdrawResponse{}},
		{`{"amount":"1","withdrawAmount":"1"}`, &withdrawResponse{}},
		{`{"orderAmount":null}`, &PayOrderBacks{}},
		{`{"orderCurrency":""}`, &OrderResponse{}},
		{`{"orderId":"T"}`, &TransferQueryResponse{}},
		{`{"orderAmount":"1"}`, &CancelOrderResponse{}},
	} {
		if !errors.Is(checkResponseKind([]byte(tc.raw), tc.dst), ErrIdentity) {
			t.Errorf("unexpected product accepted: %T", tc.dst)
		}
	}
	if !errors.Is(checkResponseKind([]byte("invalid"), &OrderResponse{}), paywire.ErrMessage) {
		t.Fatal("invalid response kind")
	}
	if err := bindResponseIdentity(`{"merchantId":1}`, "M", "P", "R"); err == nil {
		t.Fatal("non-string merchant")
	}
	if err := businessResponseError(`{"code":[]}`, "M", "P", "R"); err == nil {
		t.Fatal("non-string error code")
	}
	if validAccountLimit(strings.Repeat("x", 201)) {
		t.Fatal("oversized account limit accepted")
	}
	order := PayOrder{OrderAmount: "101", ProductDetails: []ProductDetail{{Quantity: 2, Amount: "50"}}}
	if !errors.Is(order.CheckProductAmount(), ErrIdentity) {
		t.Fatal("accepted subtotal smaller than order")
	}
}

func TestRequestAndResponseFields(t *testing.T) {
	var common CommonReq
	var order PayOrder
	var refund RefundOrder
	var withdraw WithdrawOrder
	var transfer TransferOrder
	var query TransferQuery
	for _, r := range []Request{&common, &order, &refund, &withdraw, &transfer, &query} {
		r.SetHmac("signature")
	}
	for _, v := range []string{common.Hmac, order.Hmac, refund.Hmac, withdraw.Hmac, transfer.Hmac, query.Hmac} {
		if v != "signature" {
			t.Fatal("signature setter lost the supplied value")
		}
	}
	if (&ResponseObject{Hmac: "abc"}).GetHmac() != "abc" {
		t.Fatal("response signature lost")
	}
	if (*CallbackData)(nil).UpstreamTradeNo() != "" || (&CallbackData{RealBankRequestNumber: " B ", RealBankSerialNumber: "S"}).UpstreamTradeNo() != "B" {
		t.Fatal("bank order and serial confused")
	}
}

func TestInvalidSignedFieldTypes(t *testing.T) {
	f := newMerchantFixture(t)
	c := f.client
	body, key := f.reply(t, `{"merchantId":"M","orderAmount":100,"requestId":"R","status":"SUCCESS"}`, "M#100#R#SUCCESS#")
	if v, err := c.VerifyCallback(body, key); v != nil || !errors.Is(err, paywire.ErrMessage) {
		t.Fatal("payment amount type", err)
	}
	dst := &OrderResponse{OrderAmount: "before"}
	if err := c.VerifyResponse(body, key, "R", dst); !errors.Is(err, paywire.ErrMessage) || dst.OrderAmount != "before" {
		t.Fatal("destination partially updated", err)
	}
	body, key = f.reply(t, `{"amount":100,"merchantId":"M","requestId":"R","status":"SUCCESS"}`, "100#M#R#SUCCESS#")
	if v, err := c.VerifyTransferCallback(body, key); v != nil || !errors.Is(err, paywire.ErrMessage) {
		t.Fatal("transfer amount type", err)
	}
	if v, err := c.VerifyRefundCallback(body, key, "R", "100"); v != nil || !errors.Is(err, paywire.ErrMessage) {
		t.Fatal("refund amount type", err)
	}
	body, key = f.reply(t, `{"amount":100,"reason":"returned"}`, "100#returned#")
	if v, err := c.VerifyTransferReturnCallback(body, key, "R", "T", "100"); v != nil || !errors.Is(err, paywire.ErrMessage) {
		t.Fatal("bank return amount type", err)
	}
	body, key = f.reply(t, `{"withdrawAmount":100}`, "100#")
	if v, err := c.VerifyWithdrawCallback(body, key, WithdrawRecord{RequestId: "R", WithdrawAmount: "100"}); v != nil || !errors.Is(err, paywire.ErrMessage) {
		t.Fatal("withdraw amount type", err)
	}
}

func TestTransferAndWithdrawalFailures(t *testing.T) {
	f := newMerchantFixture(t)
	c := f.client
	req := &TransferOrder{RequestId: "R", Amount: "100", Currency: "CNY", NotifyUrl: "https://merchant.invalid/notify", Payee: TransferPayee{Name: "demo", BankCardNum: "SYNTHETIC"}}
	if _, err := c.SingleTransfer(nil); err == nil {
		t.Fatal("nil transfer accepted")
	}
	if _, err := c.SingleTransferContext(nil, req); !errors.Is(err, ErrInput) {
		t.Fatal(err)
	}
	if _, err := c.SingleTransferQuery(""); !errors.Is(err, ErrInput) {
		t.Fatal(err)
	}
	if _, err := c.QueryTransferDetail(t.Context(), "R", "0"); !errors.Is(err, ErrInput) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.QueryTransferDetail(ctx, "R", "100"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	x := WithdrawRecord{RequestId: "R", WithdrawAmount: "100"}
	if _, err := c.QueryWithdrawDetail(ctx, x); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	const raw = `{"merchantId":"M","requestId":"R","status":"UNKNOWN"}`
	const source = "M#R#UNKNOWN#"
	if v, err := f.withReply(t, TransferSingleOrder, raw, source, nil).SingleTransfer(req); v != nil || !errors.Is(err, ErrIdentity) {
		t.Fatal("unconfirmed submission", err)
	}
	if v, err := f.withReply(t, TransferSingleQuery, raw, source, nil).SingleTransferQuery("R"); v != nil || !errors.Is(err, ErrIdentity) {
		t.Fatal("unconfirmed inquiry", err)
	}
	c = f.withReply(t, WithdrawQuery, `{"merchantId":"M","requestId":"R","status":"FAIL","withdrawAmount":"100","withdrawStatus":"SUCCESS"}`, "M#R#FAIL#100#SUCCESS#", nil)
	if v, err := c.QueryWithdrawDetail(t.Context(), x); v != nil || !errors.Is(err, ErrIdentity) {
		t.Fatal("contradictory withdrawal result", err)
	}
}

func TestBalanceUnknownAndMalformed(t *testing.T) {
	f := newMerchantFixture(t)
	c := f.client
	req := BalanceRequest{Currency: "CNY", DateTime: balanceWhen}
	if _, err := c.VerifyBalanceResponse(nil, "", BalanceRequest{}); !errors.Is(err, ErrInput) {
		t.Fatal("invalid original accepted", err)
	}
	b, k := f.reply(t, balanceJSON, balanceSource)
	if r, err := c.VerifyBalanceResponse(b, k, req); r == nil || err != nil {
		t.Fatal("allAccount default failed", err)
	}
	b, k = f.reply(t, `{"accountList":"bad"}`, "bad#")
	if _, err := c.VerifyBalanceResponse(b, k, req); !errors.Is(err, paywire.ErrMessage) {
		t.Fatal(err)
	}
	snapshot := AccountSnapshotRequest{Currency: "CNY", SnapshotDate: "2026-11-04", RequestTime: balanceWhen}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if v, err := c.QueryAccountSnapshot(ctx, snapshot); v != nil || !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	c.SetHTTPClient(&http.Client{Transport: shouxinyiRoundTripFunc(func(*http.Request) (*http.Response, error) { return nil, errors.New("private") })})
	if v, err := c.QueryAccountSnapshot(t.Context(), snapshot); v != nil || !errors.Is(err, paywire.ErrTransport) {
		t.Fatal(err)
	}
	if v, err := c.QueryBalance(t.Context(), req); v != nil || !errors.Is(err, paywire.ErrTransport) {
		t.Fatal(err)
	}
}
