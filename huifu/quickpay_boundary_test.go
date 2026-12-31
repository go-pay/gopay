package huifu

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/go-pay/gopay"
)

func TestQuickbuckleRejectsInvalidTypedInput(t *testing.T) {
	// 先校验必填字段。无效输入必须在试图签名或发送前返回。
	var c *Client
	ctx := t.Context()
	check := func(r *Response, err error) {
		t.Helper()
		if r != nil || !errors.Is(err, errQuickbuckleRequest) {
			t.Fatal("invalid request passed preflight", err)
		}
	}
	check(c.OnekeyCardbind(ctx, OnekeyCardbindRequest{}))
	check(c.WithholdApply(ctx, WithholdApplyRequest{}))
	check(c.WithholdPageGet(ctx, WithholdPageGetRequest{}))
	check(c.WithholdQuery(ctx, WithholdQueryRequest{}))
	check(c.BindCardinfoQuery(ctx, BindCardinfoQueryRequest{}))
	check(c.BankQuery(ctx, BankQueryRequest{}))
	check(c.QuickbuckleUnbind(ctx, QuickbuckleUnbindRequest{}))
	check(c.QuickbuckleQuery(ctx, QuickbuckleQueryRequest{}))
	check(c.QuickbuckleApply(ctx, QuickbuckleApplyRequest{}))
	check(c.QuickbuckleConfirm(ctx, QuickbuckleConfirmRequest{}))
	req := WithholdPayRequest{ReqDate: "20261202", ReqSeqId: "PAY", HuifuId: "M", UserHuifuId: "U", CardBindId: "B", TransAmt: "0.01", GoodsDesc: "BOOK\nTITLE", WithholdType: "D0", NotifyUrl: "https://test.invalid/pay", ExtendPayData: "{}", RiskCheckData: "{}", TerminalDeviceData: "{}"}
	if r, err := c.WithholdPay(ctx, req); r != nil || !errors.Is(err, errWithholdPayRequest) {
		t.Fatal("control character accepted")
	}
}

func TestQuickbuckleMapBoundaries(t *testing.T) {
	for _, tc := range []struct {
		key   string
		value any
	}{
		{"req_date", "20260229"}, {"req_seq_id", 123}, {"order_id", " "}, {"order_date", "20260431"}, {"return_url", "http://test.invalid/unsafe"},
	} {
		bm := gopay.BodyMap{"huifu_id": "M", "req_date": "20261001", "req_seq_id": "R", "return_url": "https://test.invalid/ok", "out_cust_id": "C", "order_id": "O", "order_date": "20261001", "card_id": "C", "card_name": "N", "cert_type": "00", "cert_id": "ID", "card_mp": "M", "cert_validity_type": "1", "cert_begin_date": "20240101", "dc_type": "D"}
		if err := ValidateQuickbuckleRequest(WithholdApplyPath, bm); err != nil {
			t.Fatal(err)
		}
		bm[tc.key] = tc.value
		if ValidateQuickbuckleRequest(WithholdApplyPath, bm) == nil {
			t.Error("invalid", tc.key)
		}
	}
	if quickbucklePathFields("/unknown") != nil || quickbuckleRequiredFields("/unknown") != nil {
		t.Fatal("unknown path received a field set")
	}
}

func TestQuickpayRejectsInvalidEvidence(t *testing.T) {
	f := newResponseFixture(t)
	bm := quickpayFixture()
	bm["acct_split_bunch"] = gopay.BodyMap{"example": "fixture"}
	order, err := ValidateQuickpaySmsSend(bm)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateQuickpaySmsSend(gopay.BodyMap{"notify_url": func() {}}); err == nil {
		t.Fatal("non-JSON request accepted")
	}
	if validQuickpayRisk(map[string]any{"base_station": strings.Repeat("x", 33)}) {
		t.Fatal("oversized base station")
	}
	if order.matches(map[string]any{"trans_amt": 1.2}) || order.matches(map[string]any{"hf_seq_id": strings.Repeat("H", 129)}) {
		t.Fatal("invalid echoed field")
	}
	var n *AsyncNotify
	if n.CheckQuickpaySMS(QuickpayOrder{}) == nil || n.CheckQuickpay(order, " ") == nil {
		t.Fatal("invalid notification input")
	}
	if r, err := f.VerifyQuickpaySMS(nil, QuickpayOrder{}); r != nil || err == nil {
		t.Fatal("empty order accepted")
	}
	if r, err := (*Verifier)(nil).VerifyQuickpaySMS(nil, order); r != nil || !errors.Is(err, ErrIdentity) {
		t.Fatal("empty verifier accepted")
	}
	if r, err := f.V3QuickpayPay(nil, order, nil, "123456", ""); r != nil || !errors.Is(err, errQuickpayInput) {
		t.Fatal("nil context accepted")
	}
	if r, err := f.V3QuickpaySmsSend(t.Context(), nil); r != nil || err == nil {
		t.Fatal("missing SMS fields")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if r, err := f.V3QuickpaySmsSend(ctx, bm); r != nil || !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled request sent")
	}
	invalid := strings.Replace(quickSMSData, `"CARD"`, `"OTHER"`, 1)
	c := f.withGateway(t, QuickpaySmsSendPath, invalid, nil)
	if r, err := c.V3QuickpaySmsSend(t.Context(), bm); r != nil || !errors.Is(err, ErrIdentity) {
		t.Fatal("different binding accepted")
	}
	q := QuickpayQuery{HuifuID: order.HuifuID, ReqDate: order.ReqDate, ReqSeqID: order.ReqSeqID, Amount: order.Amount, OrderType: "P"}
	c = f.withGateway(t, OnlinePaymentQueryPath, strings.Replace(quickQueryData, `"PAY"`, `""`, 1), nil)
	if r, err := c.V2QuickpayQueryDetail(t.Context(), q); r != nil || !errors.Is(err, ErrIdentity) {
		t.Fatal("blank transaction accepted")
	}
}
