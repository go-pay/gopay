package huiju

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/go-pay/gopay/internal/paywire"
)

func TestAgreementReceiptBoundaries(t *testing.T) {
	f := newFixtureGateway(t)
	c := f.client
	ctx := t.Context()
	sms := AgreementSignSmsReq{OrderNo: "O", ReqTime: "2026-01-02 03:04:05", PayerName: "fixture", IDType: "1", IDNo: "fixture-id", BankCardNo: "fixture-card", MobileNo: "fixture-phone"}
	wire := f.sign(t, `{"mch_order_no":"O","jp_order_no":"JP","order_status":"P1000"}`, map[string]string{"resp_code": "SUCCESS"})
	gateway := fastpayGateway(t, f, MethodAgreementSignSms, "/fastpay", "1.0", wire, func(v map[string]string) {
		if _, exists := v["order_amount"]; exists {
			t.Fatal("empty sign amount sent")
		}
	})
	if r, err := gateway.AgreementSignSms(sms); err != nil || !r.AcceptOK() {
		t.Error(err)
	}
	if _, err := c.withAgreement(MethodAgreementPay, nil, "signed", "card"); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	denied := f.sign(t, `{}`, map[string]string{"resp_code": "FAIL", "biz_code": "DECLINED"})
	if _, err := fastpayGateway(t, f, MethodAgreementQrySign, "/fastpay", "1.0", denied, nil).QueryAgreementDetail(ctx, "O", "01"); err == nil {
		t.Error("declined signing query accepted")
	}
	if _, err := c.VerifyAgreementNotifyDetail(ctx, []byte("{}"), "O", "JP"); err == nil {
		t.Error("unsigned agreement accepted")
	}
	a := &FastpayAgreement{OrderNo: "O", PlatformNo: "JP", CreatedAt: "2026-01-02 03:04:05", Operation: "03", Status: "02"}
	if a.valid(true) {
		t.Error("invalid signing operation")
	}
	for _, raw := range []string{`{"mch_order_no":"O","jp_order_no":"JP"}`, `{"mch_order_no":"O","jp_order_no":"JP","order_status":"P1000","product_type":"NET_B2B"}`} {
		response, err := c.verified(ctx, f.sign(t, raw, map[string]string{"resp_code": "SUCCESS"}))
		if err != nil {
			t.Fatal(err)
		}
		if err = validateFastpayReceipt(MethodDirectSmsPay, map[string]any{"mch_order_no": "O"}, response); err == nil {
			t.Error("mixed product accepted")
		}
	}
	if _, err := (*FastpayClient)(nil).DirectPaySms(DirectPaySmsReq{}); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	for _, expected := range []FastpaySMSReceipt{{}, {Method: MethodDirectPaySms, OrderNo: "O", PlatformNo: "JP", Amount: "0.00"}} {
		if err := c.VerifySMSReceipt(ctx, wire, expected); !errors.Is(err, ErrInput) {
			t.Error(err)
		}
	}
}

func TestFastpayResultErrors(t *testing.T) {
	f := newFixtureGateway(t)
	c := f.client
	ctx := t.Context()
	var p FastpayPayment
	if err := fastpayResult(nil, "1.1", "order_status", &p); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	bad := &FastpayResp{RespCode: "SUCCESS", BizCode: "JS000000", Raw: "invalid"}
	if err := fastpayResult(bad, "1.1", "order_status", &p); !errors.Is(err, paywire.ErrMessage) {
		t.Error(err)
	}
	bad.Data = map[string]any{"order_status": "P1000", "Extra": "x"}
	if err := decodeFastpayData(bad, "order_status", &p); !errors.Is(err, ErrIdentity) {
		t.Error(err)
	}
	delete(bad.Data, "Extra")
	bad.DataRaw = `{"order_status":false}`
	if err := decodeFastpayData(bad, "order_status", &p); !errors.Is(err, paywire.ErrMessage) {
		t.Error(err)
	}
	if _, err := c.QueryFastpayDetail(nil, FastpayQueryReq{}, "1.00"); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	refund := FastpayRefundReq{RefundOrderNo: "R", OrgOrderNo: "O", OrgReqTime: "2026-01-02 03:04:05", RefundAmount: "0.40", CallbackURL: "https://shop.invalid/refund"}
	if _, err := c.SubmitFastpayRefund(nil, refund, "1.00"); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	if _, err := c.SubmitFastpayRefund(ctx, refund, "0.39"); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	denied := f.sign(t, `{}`, map[string]string{"resp_code": "FAIL", "biz_code": "DECLINED"})
	if _, err := fastpayGateway(t, f, MethodFastpayRefund, "/refund", "1.0", denied, nil).SubmitFastpayRefund(ctx, refund, "1.00"); err == nil {
		t.Error("declined refund accepted")
	}
	if _, err := fastpayGateway(t, f, MethodFastpayRefundQuery, "/refund", "1.0", denied, nil).QueryFastpayRefundDetail(ctx, "R", "0.40"); err == nil {
		t.Error("declined refund inquiry accepted")
	}
	if _, err := c.QueryFastpayRefundDetail(ctx, "", "1.00"); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := c.QueryFastpayRefundDetail(canceled, "R", "0.40"); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
}

func TestNetbankOrderScopeFailures(t *testing.T) {
	ctx := t.Context()
	f := newFixtureGateway(t)
	c := f.client
	req := NetbankQueryReq{OrderNo: strings.Repeat("O", 32), JpOrderNo: "JP", OrgReqTime: "2026-12-01 10:11:12"}
	var absent *FastpayClient
	if _, err := absent.NetbankPrePayParams(NetbankPrePayReq{}); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	if _, err := absent.NetbankQuery(req); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	if _, err := c.NetbankQueryV10(NetbankQueryReq{}); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := c.QueryNetbankDetail(canceled, req, "1.20", NetbankB2C); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	if _, err := c.QueryNetbankDetail(ctx, req, "1.20", "invalid"); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	good := f.sign(t, paymentDetail, map[string]string{"resp_code": "SUCCESS"})
	// 1.1 不上送过长商户单号。不能只凭一致的平台单号接受另一张商户订单。
	if r, err := fastpayGateway(t, f, MethodNetbankQuery, "/query", "1.1", good, nil).NetbankQuery(req); r != nil || !errors.Is(err, ErrIdentity) {
		t.Error(err)
	}
	denied := f.sign(t, `{}`, map[string]string{"resp_code": "FAIL", "biz_code": "DECLINED"})
	if r, err := fastpayGateway(t, f, MethodNetbankQuery, "/query", "1.1", denied, nil).QueryNetbankDetail(ctx, req, "1.20", NetbankB2C); r != nil || err == nil {
		t.Error("rejected order accepted")
	}
	if _, err := c.VerifyNetbankPaymentNotify(ctx, nil, "other"); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	if _, err := c.VerifyNetbankPaymentNotify(ctx, []byte("{}"), NetbankB2C); err == nil {
		t.Error("unsigned netbank payment accepted")
	}
	if _, err := absent.VerifyNetbankRefundNotify(ctx, nil); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	if _, err := c.VerifyNetbankRefundNotify(ctx, []byte("{}")); err == nil {
		t.Error("unsigned netbank refund accepted")
	}
}

func TestFaceOriginalOrderAndURL(t *testing.T) {
	f := newFixtureGateway(t)
	c := f.client
	ctx := t.Context()
	x := FaceApplyRequest{OrderNo: "FACE_1", Name: "fixture", IDNo: strings.Repeat("0", 18), ReturnURL: "https://shop.invalid/return"}
	if _, err := c.FaceApply(ctx, FaceApplyRequest{}); err == nil {
		t.Fatal("empty face request")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := c.FaceApply(canceled, x); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	for _, code := range []string{"FAIL", "SUCCESS"} {
		reply := f.sign(t, `{"mch_order_no":"FACE_1","face_url":"http://not-secure.invalid/"}`, map[string]string{"resp_code": code})
		if v, err := fastpayGateway(t, f, MethodFaceApply, "/user", "1.0", reply, nil).FaceApply(ctx, x); err == nil || v != nil {
			t.Error("unsafe redirect accepted")
		}
	}
	if _, err := c.FaceQuery(ctx, "invalid order"); err == nil {
		t.Error("invalid face order")
	}
	if _, err := c.FaceQuery(canceled, x.OrderNo); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	if _, err := c.VerifyFaceCallbackDetail(ctx, nil, "", "face"); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	// encoding/json also recognizes folded field names. A field outside the signed product schema must not bind a different order.
	reply := f.sign(t, `{"MCH_ORDER_NO":"OTHER","face_trx_no":"face","status":"100","used_status":"0"}`, map[string]string{"resp_code": "SUCCESS"})
	if v, err := fastpayGateway(t, f, MethodFaceQuery, "/user", "1.0", reply, nil).FaceQuery(ctx, x.OrderNo); err == nil || v != nil {
		t.Error("different face order accepted")
	}
}
