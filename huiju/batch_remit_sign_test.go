package huiju

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/go-pay/gopay"
)

type batchSigner struct {
	FastpaySecurity
	change func(map[string]string)
	err    error
}

func (s batchSigner) SealBatchRemit(ctx context.Context, req BatchRemitRequest) (map[string]string, error) {
	if s.err != nil {
		return nil, s.err
	}
	params, err := s.FastpaySecurity.(BatchRemitSigner).SealBatchRemit(ctx, req)
	req.Details[0].PaidAmount = "999.00"
	if err == nil && s.change != nil {
		s.change(params)
	}
	return params, err
}

func TestBatchRemitSignerAndDetachedReceipt(t *testing.T) {
	f := newFixtureGateway(t)
	req := batchFixture()
	gateway := f.client.security
	f.client.security = batchSigner{FastpaySecurity: gateway}
	if f.client.priv != nil || f.client.platformPub != nil {
		t.Fatal("IO holds local signing keys")
	}
	ack := f.sign(t, batchAck, map[string]string{"resp_code": "SUCCESS"})
	c := batchTransport(t, f, MethodBatchRemit, ack)
	result, err := c.SubmitBatchRemit(t.Context(), req)
	if err != nil || result.SubmitStatus != "201" || req.Details[0].PaidAmount != "1.00" {
		t.Fatal("batch signing boundary", err)
	}
	if r, err := c.VerifyBatchRemitAcknowledgement(t.Context(), ack, req); err != nil || r.RequestAmount != "3.00" {
		t.Fatal("independent acknowledgement", err)
	}
	for _, bad := range [][]byte{batchReply(t, f, true, nil), batchReply(t, f, false, nil), f.sign(t, batchAck, map[string]string{"resp_code": "UNKNOWN"}), []byte(strings.Replace(string(ack), "BATCH_1", "BATCH_2", 1))} {
		if r, err := c.VerifyBatchRemitAcknowledgement(t.Context(), bad, req); r != nil || err == nil {
			t.Error("invalid acknowledgement")
		}
	}
	for _, key := range []string{"", "demoSessionKeyAA"} {
		if _, err := c.DoRequestContext(t.Context(), remitPath, MethodBatchRemit, "2.0", map[string]any{"details": req.Details}, key); !errors.Is(err, ErrInput) {
			t.Fatal("generic signing accepted sensitive batch details")
		}
	}
	if _, err := gateway.SealFastpay(t.Context(), MethodBatchRemit, "2.0", map[string]any{"details": req.Details}, nil); !errors.Is(err, ErrInput) {
		t.Fatal("top-level signer accepted nested recipients")
	}
}

func TestBatchSignerCannotAlterInstruction(t *testing.T) {
	f := newFixtureGateway(t)
	c, err := f.client.WithTransport(queryFixtureTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("dispatched invalid signed instruction")
		return nil, ErrInput
	}))
	if err != nil {
		t.Fatal(err)
	}
	req := batchFixture()
	for name, change := range map[string]func(map[string]string){
		"method":       func(m map[string]string) { m["method"] = MethodRemit },
		"version":      func(m map[string]string) { m["version"] = "1.0" },
		"merchant":     func(m map[string]string) { m["mch_no"] = "other" },
		"sign-type":    func(m map[string]string) { m["sign_type"] = "3" },
		"random":       func(m map[string]string) { m["rand_str"] = strings.Repeat("!", 32) },
		"sign":         func(m map[string]string) { m["sign"] = "" },
		"key":          func(m map[string]string) { delete(m, "sec_key") },
		"extra":        func(m map[string]string) { m["private"] = "private-account" },
		"method-data":  func(m map[string]string) { m["data"] = `{"details":[]}` },
		"invalid-data": func(m map[string]string) { m["data"] = "[" },
		"batch-number": func(m map[string]string) { m["data"] = strings.Replace(m["data"], "BATCH_1", "BATCH_2", 1) },
		"review": func(m map[string]string) {
			m["data"] = strings.Replace(m["data"], `"is_checked":"201"`, `"is_checked":"202"`, 1)
		},
		"order":  func(m map[string]string) { m["data"] = strings.Replace(m["data"], "ORDER1", "ORDER9", 1) },
		"amount": func(m map[string]string) { m["data"] = strings.Replace(m["data"], "1.00", "2.00", 1) },
		"plain-account": func(m map[string]string) {
			m["data"] = strings.Replace(m["data"], `"receiver_account_no":"`, `"receiver_account_no":"plain text `, 1)
		},
		"duplicate": func(m map[string]string) { m["data"] = strings.Replace(m["data"], "{", `{"details":[],`, 1) },
	} {
		t.Run(name, func(t *testing.T) {
			c.security = batchSigner{FastpaySecurity: f.client.security, change: change}
			if r, err := c.SubmitBatchRemit(t.Context(), req); r != nil || !errors.Is(err, ErrIdentity) {
				t.Fatal("unexpected boundary", err)
			}
		})
	}
	c.security = batchSigner{FastpaySecurity: f.client.security, err: errors.New("private-account")}
	if _, err := c.BuildBatchRemitRequest(t.Context(), req); !errors.Is(err, gopay.SignatureErr) || strings.Contains(err.Error(), "private-account") {
		t.Fatal("signer leaked error")
	}
	ctx, cancel := context.WithCancel(t.Context())
	c.security = batchSigner{FastpaySecurity: f.client.security, change: func(map[string]string) { cancel() }}
	if _, err := c.BuildBatchRemitRequest(ctx, req); !errors.Is(err, context.Canceled) {
		t.Fatal("ignored cancellation")
	}
}

func TestBatchRemitRSA2BuildRequest(t *testing.T) {
	f := newFixtureGateway(t)
	signer := localSecurity{&FastpayClient{MchNo: "M", priv: f.m, platformPub: &f.p.PublicKey, signType: "3"}}
	c, err := NewFastpayWithSecurity("M", "3", "https://gateway.invalid", signer, nil)
	if err != nil {
		t.Fatal(err)
	}
	req := batchFixture()
	req.ProductCode = ProductCodeComposeOrder
	req.FirstProductCode = ProductCodeMatEndowmentOrder
	var previous string
	for range 2 {
		out, err := c.BuildBatchRemitRequest(t.Context(), req)
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(out.Body)
		out.Body.Close()
		if err != nil || out.URL.Path != "/remit" || out.Method != "POST" || strings.Contains(string(b), "holder-A") || strings.Contains(string(b), "account-A") {
			t.Fatal("unsafe payment request")
		}
		var env map[string]string
		if err := json.Unmarshal(b, &env); err != nil || env["sign_type"] != "3" || !strings.Contains(env["data"], req.FirstProductCode) {
			t.Fatal("wrong RSA2 or product")
		}
		digest := sha512.Sum512([]byte(FastpaySignString(env)))
		sig, err := base64.StdEncoding.DecodeString(env["sign"])
		if err != nil || rsa.VerifyPKCS1v15(&f.m.PublicKey, crypto.SHA512, digest[:], sig) != nil {
			t.Fatal("RSA2 signature rejected")
		}
		if previous == env["sec_key"] {
			t.Fatal("reused protected session")
		}
		previous = env["sec_key"]
	}
}
