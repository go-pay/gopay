package huiju

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

type basicFastpaySecurity struct{ FastpaySecurity }

type batchVerifier struct {
	FastpaySecurity
	calls int
	err   error
}

func (v *batchVerifier) VerifyBatchRemitRecipients(ctx context.Context, raw []byte, expected BatchRemitRequest) error {
	v.calls++
	if v.err != nil {
		return v.err
	}
	err := v.FastpaySecurity.(BatchRemitVerifier).VerifyBatchRemitRecipients(ctx, raw, expected)
	expected.Details[0].ReceiverName = "service changed its input"
	return err
}

func TestBatchRemitDetailOriginalInstruction(t *testing.T) {
	f := newFixtureGateway(t)
	req := batchFixture()
	verifier := &batchVerifier{FastpaySecurity: f.client.security}
	f.client.security = verifier
	query := batchReply(t, f, false, nil)
	notify := batchReply(t, f, true, nil)
	c := batchTransport(t, f, MethodBatchRemitQuery, query)
	if r, err := c.QueryBatchRemitDetail(t.Context(), req); err != nil || r.Status != "203" || r.Details[0].MerchantOrderNo != "ORDER2" || r.Details[0].ReceiverAccountNo == req.Details[1].ReceiverAccountNo {
		t.Fatal("failed to bind reordered batch rows", err)
	}
	if r, err := c.VerifyBatchRemitNotifyDetail(t.Context(), notify, req); err != nil || r.SuccessAmount != "1.00" || r.FailAmount != "2.00" {
		t.Fatal("wrong receipt", err)
	}
	if verifier.calls != 2 || req.Details[0].ReceiverName != "holder-A" {
		t.Fatal("bad verifier invocation or caller mutated")
	}
	if r, err := c.VerifyBatchRemitNotifyDetail(t.Context(), query, req); r != nil || err == nil {
		t.Error("query accepted as callback")
	}
	if verifier.calls != 2 {
		t.Fatal("bad envelope passed on to verifier")
	}

	for _, mutate := range []func(*BatchRemitRequest){
		func(x *BatchRemitRequest) { x.Details[0].ReceiverAccountNo = "other-account" },
		func(x *BatchRemitRequest) { x.Details[0].ReceiverName = "other-holder" },
		func(x *BatchRemitRequest) { x.Details[0].MerchantOrderNo = "ORDER3" },
		func(x *BatchRemitRequest) { x.Details[0].TradeMerchantNo = "OTHER" },
		func(x *BatchRemitRequest) { x.Details[0].PaidAmount = "1.01" },
		func(x *BatchRemitRequest) { x.Details[0].PaidAmount = "2.00"; x.Details[1].PaidAmount = "1.00" },
		func(x *BatchRemitRequest) { x.Details = x.Details[:1] },
		func(x *BatchRemitRequest) { x.MerchantBatchNo = "OTHER" },
	} {
		expected := batchFixture()
		mutate(&expected)
		if r, err := c.VerifyBatchRemitNotifyDetail(t.Context(), notify, expected); r != nil || !errors.Is(err, ErrIdentity) {
			t.Error("receipt for different batch accepted", err)
		}
	}

	// 签名正确、合计不变，只交换加密的收款账户或姓名。
	for _, field := range []string{"receiver_account_no", "receiver_name"} {
		raw := batchReply(t, f, true, func(_ map[string]any, d []map[string]any) { d[0][field], d[1][field] = d[1][field], d[0][field] })
		if _, err := c.VerifyBatchRemitNotify(t.Context(), raw, "BATCH_1"); err != nil {
			t.Fatal("must pass signature and summary checks", err)
		}
		if r, err := c.VerifyBatchRemitNotifyDetail(t.Context(), raw, req); r != nil || !errors.Is(err, ErrIdentity) {
			t.Fatal("wrong recipient accepted")
		}
	}
	verifier.err = errors.New("private-account")
	if r, err := c.VerifyBatchRemitNotifyDetail(t.Context(), notify, req); r != nil || err == nil || strings.Contains(err.Error(), "private-account") {
		t.Error("leaked verifier error")
	}
}

func TestBatchRecipientVerificationRequiresSignedEnvelope(t *testing.T) {
	f := newFixtureGateway(t)
	req := batchFixture()
	raw := batchReply(t, f, true, nil)
	v := f.client.security.(BatchRemitVerifier)
	var fields map[string]string
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	fields["sign"] = "untrusted"
	unsigned, _ := json.Marshal(fields)
	if err := v.VerifyBatchRemitRecipients(t.Context(), unsigned, req); err == nil {
		t.Error("security boundary trusted an unverified body")
	}
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	wrong, err := RsaEncryptPKCS1("wrong_session_aa", &f.m.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	fields["sec_key"] = wrong
	changed, _ := json.Marshal(fields)
	if r, err := f.client.VerifyBatchRemitNotifyDetail(t.Context(), changed, req); r != nil || err == nil {
		t.Error("wrong session key accepted")
	}
	f.client.security = basicFastpaySecurity{f.client.security}
	if r, err := f.client.QueryBatchRemitDetail(t.Context(), req); r != nil || !errors.Is(err, ErrInput) {
		t.Error("missing verifier capability")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if r, err := f.client.VerifyBatchRemitNotifyDetail(ctx, raw, req); r != nil || !errors.Is(err, context.Canceled) {
		t.Error("cancel not preserved")
	}
}

func TestBatchDetailPartialAcceptance(t *testing.T) {
	f := newFixtureGateway(t)
	req := batchFixture()
	raw := batchReply(t, f, false, func(m map[string]any, rows []map[string]any) {
		m["accept_count"] = 1
		m["accept_amount"] = "1.00"
		m["fail_count"] = 0
		m["fail_amount"] = "0.00"
		m["fee_sum"] = "0.10"
		m["details"] = rows[1:]
	})
	c := batchTransport(t, f, MethodBatchRemitQuery, raw)
	if r, err := c.QueryBatchRemitDetail(t.Context(), req); err != nil || len(r.Details) != 1 || r.RequestCount != "2" {
		t.Error("partial receipt", err)
	}
	none := f.sign(t, `{"merchant_batch_no":"BATCH_1","batch_status":"204"}`, map[string]string{"resp_code": "SUCCESS"})
	c = batchTransport(t, f, MethodBatchRemitQuery, none)
	if r, err := c.QueryBatchRemitDetail(t.Context(), req); err != nil || r.Status != "204" {
		t.Error("signed not-found receipt", err)
	}
}
