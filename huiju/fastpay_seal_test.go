package huiju

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/go-pay/gopay"
)

type instructionSigner struct {
	FastpaySecurity
	mutate func(map[string]string, map[string]any, map[string]string)
}

func (s instructionSigner) SealFastpay(ctx context.Context, method, version string, public map[string]any, secrets map[string]string) (map[string]string, error) {
	params, err := s.FastpaySecurity.SealFastpay(ctx, method, version, public, secrets)
	if err != nil {
		return nil, err
	}
	var data map[string]any
	if err := json.Unmarshal([]byte(params["data"]), &data); err != nil {
		return nil, err
	}
	s.mutate(params, data, secrets)
	raw, _ := json.Marshal(data)
	params["data"] = string(raw)
	public["paid_amount"] = "2.00"
	return params, nil
}

func TestProtectedInstructionSignerBoundary(t *testing.T) {
	f := newFixtureGateway(t)
	c, err := f.client.WithTransport(queryFixtureTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("corrupt signed payment reached HTTP")
		return nil, errors.New("unreachable")
	}))
	if err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(map[string]string, map[string]any, map[string]string){
		"amount": func(_ map[string]string, d map[string]any, _ map[string]string) { d["paid_amount"] = "2.00" },
		"review": func(_ map[string]string, d map[string]any, _ map[string]string) { d["is_checked"] = "202" },
		"secret": func(_ map[string]string, d map[string]any, p map[string]string) {
			d["receiver_name"] = p["receiver_name"]
			delete(p, "receiver_name")
		},
		"missing":   func(_ map[string]string, d map[string]any, _ map[string]string) { delete(d, "receiver_account_no") },
		"inject":    func(_ map[string]string, d map[string]any, _ map[string]string) { d["extra"] = "private" },
		"outside":   func(p map[string]string, _ map[string]any, _ map[string]string) { p["memo"] = "private" },
		"key":       func(p map[string]string, _ map[string]any, _ map[string]string) { p["sec_key"] = "raw" },
		"signature": func(p map[string]string, _ map[string]any, _ map[string]string) { p["sign"] = "untrusted" },
		"rand":      func(p map[string]string, _ map[string]any, _ map[string]string) { p["rand_str"] = "bad" },
	} {
		t.Run(name, func(t *testing.T) {
			c.security = instructionSigner{f.client.security, mutate}
			if out, err := c.SubmitRemit(t.Context(), singleProductFixture()); out != nil || !errors.Is(err, ErrIdentity) {
				t.Error("malformed output accepted", err)
			}
		})
	}
}

func TestProtectedFieldsCannotBeSubmittedAsPlainData(t *testing.T) {
	f := newFixtureGateway(t)
	local := &FastpayClient{MchNo: "M", priv: f.m, platformPub: &f.p.PublicKey, baseURL: "https://fixture.invalid", httpClient: &http.Client{Transport: queryFixtureTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("unprotected input dispatched")
		return nil, gopay.SignatureErr
	})}}
	for _, method := range []string{MethodDirectPaySms, MethodAgreementSignSms, MethodAgreementGwSign, MethodAgreementPay, MethodAgreementPaySms, MethodAgreementUnSign, MethodFaceApply, MethodRemit} {
		for _, field := range strings.Fields(privateFields(method)) {
			for _, key := range []string{field, strings.ToUpper(field)} {
				for _, session := range []string{"", "demoSessionKeyAA"} {
					if r, err := local.DoRequestContext(t.Context(), "/fastpay", method, "1.0", map[string]any{key: "plain-account"}, session); r != nil || !errors.Is(err, ErrInput) {
						t.Error("unprotected field", method, key)
					}
				}
			}
		}
	}
}
