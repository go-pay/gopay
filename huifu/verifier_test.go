package huifu

import (
	"net/url"
	"testing"

	"github.com/huifurepo/bspay-go-sdk/BsPaySdk"
)

func TestVerifierOnlyUsesPublicKey(t *testing.T) {
	f := newResponseFixture(t)
	f.config.RsaMerchantPrivateKey = ""
	f.config.HuifuID = "STORE"
	sm, err := BsPaySdk.GenerateSm2KeyPair()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		cfg    Config
		signer *BsPaySdk.MerchSysConfig
	}{
		{f.config, f.signer},
		{Config{SysID: "SYSTEM", ProductID: "PRODUCT", HuifuID: "STORE", SignType: SignTypeSM2, Sm2HuifuPublicKey: sm.PublicKey}, &BsPaySdk.MerchSysConfig{SignType: SignTypeSM2, Sm2MerchPrivateKey: sm.PrivateKey}},
	} {
		if c, err := NewClient(tc.cfg); c != nil || err == nil {
			t.Fatal("signing client accepted missing private key")
		}
		v, err := NewVerifier(tc.cfg)
		if err != nil {
			t.Fatal(err)
		}
		if v.client.keys.private != nil || v.client.keys.sm2Private != nil || v.client.httpClient != nil {
			t.Fatal("verifier retained signing or transport state")
		}
		const body = `{"huifu_id":"STORE","req_seq_id":"PAY","resp_code":"00000000","trans_stat":"S"}`
		sign, err := BsPaySdk.Sign(body, tc.signer)
		if err != nil {
			t.Fatal(err)
		}
		if err := v.VerifyDataSignature([]byte(body), sign); err != nil {
			t.Fatal(err)
		}
		raw := []byte(`{"sign":"` + sign + `","data":` + body + `}`)
		if r, err := v.VerifyResponse(raw); err != nil || !r.IsAccepted() {
			t.Fatal(err)
		}
		if r, err := v.VerifyResponseFor(map[string]string{"req_seq_id": "OTHER"}, raw); r != nil || err == nil {
			t.Error("wrong order accepted")
		}
		notify := []byte(`{"sign":"` + sign + `","resp_data":` + body + `}`)
		if n, err := v.VerifyCallback(notify); err != nil || !n.IsPaySuccess() {
			t.Fatal(err)
		}
		form := url.Values{"sign": {sign}, "resp_data": {body}}
		if n, err := v.VerifyFormCallback([]byte(form.Encode())); err != nil || !n.IsPaySuccess() {
			t.Fatal(err)
		}
	}
	for _, cfg := range []Config{{}, {SysID: "S", ProductID: "P"}, {SysID: "S", ProductID: "P", SignType: SignTypeSM2, Sm2HuifuPublicKey: "invalid"}} {
		if v, err := NewVerifier(cfg); v != nil || err == nil {
			t.Fatal("invalid verifier config accepted")
		}
	}
}

func TestNilVerifierRefusesAllEnvelopes(t *testing.T) {
	var v *Verifier
	if err := v.VerifyDataSignature([]byte("{}"), ""); err != ErrIdentity {
		t.Fatal(err)
	}
	if r, err := v.VerifyResponse(nil); r != nil || err != ErrIdentity {
		t.Fatal(err)
	}
	if r, err := v.VerifyResponseFor(nil, nil); r != nil || err != ErrIdentity {
		t.Fatal(err)
	}
	if n, err := v.VerifyCallback(nil); n != nil || err != ErrIdentity {
		t.Fatal(err)
	}
	if n, err := v.VerifyFormCallback(nil); n != nil || err != ErrIdentity {
		t.Fatal(err)
	}
}
