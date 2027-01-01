package huiju

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/go-pay/gopay"
	"github.com/go-pay/gopay/internal/paywire"
)

type interruptedAggregate struct {
	cancel context.CancelFunc
	fail   bool
}

func (s interruptedAggregate) SignAggregate(context.Context, string, string, string) (string, error) {
	if s.cancel != nil {
		s.cancel()
	}
	if s.fail {
		return "", errors.New("provider diagnostic")
	}
	return "fixture", nil
}

func (s interruptedAggregate) VerifyAggregate(context.Context, string, string, string, string) error {
	if s.cancel != nil {
		s.cancel()
	}
	if s.fail {
		return errors.New("provider diagnostic")
	}
	return nil
}

func TestAggregateSecurityCancellation(t *testing.T) {
	for _, fail := range []bool{true, false} {
		ctx, cancel := context.WithCancel(t.Context())
		client, err := NewAggregateClient("M", interruptedAggregate{cancel, fail}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = client.BuildAggregatePrepayRequest(ctx, prepayFixture(TradeType_Ali_H5)); !errors.Is(err, context.Canceled) {
			t.Fatal("sign ignored cancellation", err)
		}
		cancel()
		ctx, cancel = context.WithCancel(t.Context())
		client, err = NewAggregateClient("M", interruptedAggregate{cancel, fail}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if v, err := client.VerifyPaymentNotify(ctx, []byte("r1_MerchantNo=M&hmac=fixture")); v != nil || !errors.Is(err, context.Canceled) {
			t.Fatal("verify ignored cancellation", err)
		}
		cancel()
	}
	c, _ := NewAggregateClient("M", interruptedAggregate{fail: true}, nil)
	if _, err := c.BuildAggregatePrepayRequest(t.Context(), prepayFixture(TradeType_Ali_H5)); !errors.Is(err, gopay.SignatureErr) {
		t.Error(err)
	}
}

func TestAggregateSecurityConfiguration(t *testing.T) {
	if _, err := NewAggregateClient("M", nil, nil); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	if _, err := NewAggregateMD5(" "); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	if _, err := (md5Security{}).SignAggregate(t.Context(), "M", "query", ""); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	if _, err := NewAggregateRSA("bad", "bad"); err == nil {
		t.Fatal("bad private key accepted")
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	private := base64.StdEncoding.EncodeToString(x509.MarshalPKCS1PrivateKey(key))
	if _, err := NewAggregateRSA(private, "bad"); err == nil {
		t.Error("bad platform key accepted")
	}
	security, err := NewAggregateRSA(private, base64.StdEncoding.EncodeToString(x509.MarshalPKCS1PublicKey(&key.PublicKey)))
	if err != nil {
		t.Fatal(err)
	}
	if err = security.VerifyAggregate(t.Context(), "M", "query", "message", "bad"); !errors.Is(err, gopay.VerifySignatureErr) {
		t.Error(err)
	}
}

func TestAggregateBoundaryBeforeDispatch(t *testing.T) {
	c := New("M", "fixture-secret", true)
	if _, err := c.queryOrderVerifiedWithClient(nil, "O"); err == nil {
		t.Error("nil transport accepted")
	}
	c.SetBaseURL("https://fixture.invalid/path")
	if _, err := c.BuildAggregatePrepayRequest(t.Context(), prepayFixture(TradeType_Ali_H5)); !errors.Is(err, paywire.ErrEndpoint) {
		t.Error(err)
	}
	c.SetBaseURL("https://fixture.invalid/")
	r, err := c.BuildAggregatePrepayRequest(t.Context(), prepayFixture(TradeType_Ali_H5))
	if err != nil || r.URL.Host != "fixture.invalid" || r.URL.Path != "/tradeRt/uniPay" {
		t.Fatal("wrong endpoint", err)
	}
	r.Body.Close()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = c.AggregatePrepay(ctx, nil); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	if _, err = c.AggregatePrepay(nil, nil); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	if err = c.AggregateCloseWithTrade(ctx, "O", TradeType_Ali_H5, "TRX"); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	if _, err = c.AggregateQuery(t.Context(), "bad order"); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	if _, err = c.BuildAggregatePrepayRequest(t.Context(), nil); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	if _, err = c.VerifyAggregatePrepayResponse(t.Context(), nil, nil); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	for _, form := range []url.Values{{"x": {"a", "b"}}, {"x": nil}} {
		if _, err := c.buildAggregatePost(t.Context(), "https://fixture.invalid", "query", form, []string{"x"}); !errors.Is(err, paywire.ErrMessage) || form.Has("hmac") {
			t.Fatal("ambiguous signed values", err)
		}
	}
	if _, err := c.buildAggregatePost(t.Context(), "bad%xx", "query", url.Values{}, nil); !errors.Is(err, paywire.ErrEndpoint) {
		t.Error(err)
	}
	if _, err := c.buildAggregatePost(t.Context(), "https://fixture.invalid", "query", url.Values{"x": {strings.Repeat("a", 2<<20)}}, []string{"x"}); !errors.Is(err, paywire.ErrTooLarge) {
		t.Error(err)
	}
	c.SetBaseURL("http://untrusted.invalid")
	if _, err := c.LegacyClose(t.Context(), "O", TradeType_Ali_H5, ""); !errors.Is(err, paywire.ErrEndpoint) {
		t.Error(err)
	}
	if _, err := c.verifiedAggregatePost(t.Context(), ":invalid", "close", url.Values{}, nil, nil); !errors.Is(err, paywire.ErrEndpoint) {
		t.Error(err)
	}
	// A canceled request exercises the default transport without dialing a payment endpoint.
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://fixture.invalid", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.sendAggregate(req, "query", nil); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
}

func TestAggregateNotificationOriginalFields(t *testing.T) {
	c := New("M", "fixture-secret", true)
	if _, err := c.VerifyPaymentNotify(t.Context(), make([]byte, paywire.Limit+1)); !errors.Is(err, paywire.ErrTooLarge) {
		t.Error(err)
	}
	raw := url.Values{"r1_MerchantNo": {"M"}, "r2_OrderNo": {"bad order"}, "hmac": {unionFixtureSign("Mbad order")}}
	if _, err := c.VerifyPaymentNotify(t.Context(), []byte(raw.Encode())); !errors.Is(err, ErrIdentity) {
		t.Error(err)
	}
	if _, err := c.VerifyPaymentNotify(nil, []byte(raw.Encode())); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.VerifyPaymentNotify(ctx, []byte(raw.Encode())); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
}
