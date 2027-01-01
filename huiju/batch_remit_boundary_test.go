package huiju

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/go-pay/gopay"
	"github.com/go-pay/gopay/internal/paywire"
)

type cancelBatchVerifier struct {
	FastpaySecurity
	cancel context.CancelFunc
	fail   bool
}

func (v cancelBatchVerifier) VerifyBatchRemitRecipients(context.Context, []byte, BatchRemitRequest) error {
	v.cancel()
	if v.fail {
		return io.ErrUnexpectedEOF
	}
	return nil
}

type cancelAfterRead struct{ cancel context.CancelFunc }

func (r cancelAfterRead) Read(b []byte) (int, error) {
	n, err := rand.Read(b)
	r.cancel()
	return n, err
}

func TestBatchRemitDispatchGuards(t *testing.T) {
	f := newFixtureGateway(t)
	c, err := f.client.WithTransport(queryFixtureTransport(func(*http.Request) (*http.Response, error) { return nil, io.ErrUnexpectedEOF }))
	if err != nil {
		t.Fatal(err)
	}
	req := batchFixture()
	if r, err := c.SubmitBatchRemit(t.Context(), req); r != nil || err == nil {
		t.Error("transport failed but batch accepted")
	}
	if r, err := c.QueryBatchRemit(t.Context(), req.MerchantBatchNo); r != nil || err == nil {
		t.Error("no proof for batch")
	}
	if _, err := c.QueryBatchRemit(t.Context(), "invalid id"); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	if _, err := c.VerifyBatchRemitNotify(t.Context(), nil, "invalid id"); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	if _, err := c.VerifyBatchRemitAcknowledgement(t.Context(), nil, BatchRemitRequest{}); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	if _, err := c.BuildBatchRemitRequest(t.Context(), BatchRemitRequest{}); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	if _, err := c.QueryBatchRemitDetail(nil, req); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	if _, err := c.QueryBatchRemitDetail(t.Context(), BatchRemitRequest{}); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	if _, err := c.VerifyBatchRemitNotifyDetail(t.Context(), []byte("{}"), req); err == nil {
		t.Error("unsigned notice accepted")
	}
	if _, err := batchRemitRequestAmount(BatchRemitRequest{}); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	invalid := batchFixture()
	invalid.Details[0].PaidAmount = "0.00"
	if _, err := batchRemitRequestAmount(invalid); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	if _, err := c.batchRemitData(req, "short"); err == nil {
		t.Error("missing key not checked")
	}
}

func TestBatchRemitSignedEnvelopeGuards(t *testing.T) {
	f := newFixtureGateway(t)
	c := f.client
	req := batchFixture()
	if _, err := parseBatchRemitResult(nil, "", ""); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	if _, err := parseBatchRemitResult(&FastpayResp{Raw: "bad"}, "", ""); !errors.Is(err, paywire.ErrMessage) {
		t.Error(err)
	}
	for _, extra := range []map[string]string{{"version": "1.0"}, {"method": MethodRemit}} {
		raw := f.sign(t, batchAck, extra)
		if n, err := c.VerifyBatchRemitAcknowledgement(t.Context(), raw, req); n != nil || !errors.Is(err, ErrIdentity) {
			t.Error(err)
		}
	}
	for _, change := range []func(map[string]any, []map[string]any){
		func(v map[string]any, _ []map[string]any) { v["otherField"] = "not signed as a typed field" },
		func(v map[string]any, _ []map[string]any) { v["details"] = []any{nil} },
		func(v map[string]any, _ []map[string]any) { v["request_amount"] = false },
		func(v map[string]any, _ []map[string]any) { v["fee_sum"] = nil },
	} {
		if r, err := c.VerifyBatchRemitNotify(t.Context(), batchReply(t, f, true, change), req.MerchantBatchNo); r != nil || err == nil {
			t.Error("unexpected signed payload accepted")
		}
	}
	for _, fail := range []bool{true, false} {
		ctx, cancel := context.WithCancel(t.Context())
		verifier := *c
		verifier.security = cancelBatchVerifier{c.security, cancel, fail}
		if r, err := verifier.VerifyBatchRemitNotifyDetail(ctx, batchReply(t, f, true, nil), req); r != nil || !errors.Is(err, context.Canceled) {
			t.Error("cancellation lost", err)
		}
		cancel()
	}
}

func TestBatchSigningAndRecipientFailures(t *testing.T) {
	f := newFixtureGateway(t)
	req := batchFixture()
	s := f.client.security.(localSecurity)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.SealBatchRemit(nil, req); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	if _, err := s.SealBatchRemit(ctx, req); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	if _, err := s.SealBatchRemit(t.Context(), BatchRemitRequest{}); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	cancelCtx, stop := context.WithCancel(t.Context())
	defer stop()
	client := *s.client
	client.entropy = cancelAfterRead{stop}
	if _, err := (localSecurity{&client}).SealBatchRemit(cancelCtx, req); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	tooLarge := batchFixture()
	tooLarge.Details[0].ReceiverName = strings.Repeat("n", maxGatewayBody+1)
	if _, err := s.SealBatchRemit(t.Context(), tooLarge); !errors.Is(err, gopay.SignatureErr) {
		t.Error("oversized field", err)
	}
	if err := verifyBatchRecipients(ctx, []BatchRemitDetailResult{{}}, nil, ""); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	raw := batchReply(t, f, true, nil)
	if err := s.VerifyBatchRemitRecipients(t.Context(), raw, BatchRemitRequest{}); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	alias := batchFixture()
	alias.Details[0].MerchantOrderNo = "ANOTHER"
	if err := s.VerifyBatchRemitRecipients(t.Context(), raw, alias); !errors.Is(err, ErrIdentity) {
		t.Error("changed original", err)
	}
	var fields map[string]string
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"", base64.StdEncoding.EncodeToString(make([]byte, 16))} {
		fields["sec_key"] = key
		corrupted, _ := json.Marshal(fields)
		if err := s.VerifyBatchRemitRecipients(t.Context(), corrupted, req); !errors.Is(err, ErrIdentity) {
			t.Error("invalid envelope key", err)
		}
	}
	badBatch := batchReply(t, f, true, func(v map[string]any, _ []map[string]any) { v["batch_status"] = "bad" })
	if err := s.VerifyBatchRemitRecipients(t.Context(), badBatch, req); !errors.Is(err, ErrIdentity) {
		t.Error(err)
	}
	for _, tc := range []struct {
		change func(map[string]string)
		want   error
	}{
		{func(p map[string]string) { p["sign"] = base64.StdEncoding.EncodeToString(make([]byte, maxGatewayBody)) }, ErrInput},
		{func(p map[string]string) {
			d := req.header()
			d["details"] = []any{nil, nil}
			b, _ := json.Marshal(d)
			p["data"] = string(b)
		}, ErrIdentity},
	} {
		copyClient := *f.client
		copyClient.security = batchSigner{FastpaySecurity: s, change: tc.change}
		if r, err := copyClient.BuildBatchRemitRequest(t.Context(), req); r != nil || !errors.Is(err, tc.want) {
			t.Error("bad signer", err)
		}
	}
}
