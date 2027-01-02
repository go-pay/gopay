package huifu

import (
	"bytes"
	"net/url"
	"strings"
	"testing"

	"github.com/huifurepo/bspay-go-sdk/BsPaySdk"
)

func TestSyncSignatureMode(t *testing.T) {
	f := newResponseFixture(t)
	sm, err := BsPaySdk.GenerateSm2KeyPair()
	if err != nil {
		t.Fatal(err)
	}
	const wire = `{ "trans_amt":1.200, "resp_code":"00000000", "huifu_id":"SYSTEM","extension":"{ \"z\":2, \"a\":1 }","A":"中\u003c\u0026\u003e \\u0026","z":{"b":2,"a":1} }`
	const expected = `{"A":"中<&> \\u0026","extension":"{ \"z\":2, \"a\":1 }","huifu_id":"SYSTEM","resp_code":"00000000","trans_amt":1.200,"z":{"b":2,"a":1}}`
	got, err := sortedResponse([]byte(wire))
	if err != nil || string(got) != expected {
		t.Fatal("changed top-level order, embedded JSON, amount or escaping", err)
	}
	for _, tc := range []struct {
		cfg    Config
		signer *BsPaySdk.MerchSysConfig
	}{
		{f.config, f.signer},
		{Config{SysID: "SYSTEM", ProductID: "PRODUCT", SignType: SignTypeSM2, Sm2MerchantPrivateKey: sm.PrivateKey, Sm2HuifuPublicKey: sm.PublicKey}, &BsPaySdk.MerchSysConfig{SignType: SignTypeSM2, Sm2MerchPrivateKey: sm.PrivateKey}},
	} {
		for _, mode := range []string{"", ResponseSignRaw, ResponseSignSorted} {
			cfg := tc.cfg
			cfg.ResponseSignMode = mode
			full, err := NewClient(cfg)
			if err != nil {
				t.Fatal(err)
			}
			v, err := NewVerifier(cfg)
			if err != nil {
				t.Fatal(err)
			}
			for _, source := range []string{wire, expected} {
				sign, err := BsPaySdk.Sign(source, tc.signer)
				if err != nil {
					t.Fatal(err)
				}
				response := []byte(`{"sign":"` + sign + `","data":` + wire + "}")
				want := (mode == ResponseSignSorted) == (source == expected)
				for _, verify := range []func([]byte) (*Response, error){full.VerifyResponse, v.VerifyResponse} {
					r, err := verify(response)
					if (r != nil) != want || (err == nil) != want {
						t.Error("automatic mode change", mode, err)
					}
					if r != nil && (string(r.DataRaw) != wire || r.DataString("trans_amt") != "1.200" || !bytes.Equal(response, r.Raw)) {
						t.Error("original data changed")
					}
				}
				form := url.Values{"sign": {sign}, "resp_data": {wire}}
				note, err := v.VerifyFormCallback([]byte(form.Encode()))
				if (err == nil) != (source == wire) || (note != nil) != (source == wire) {
					t.Error("synchronous sorting applied to notification")
				}
				for _, mutation := range [][2]string{
					{"1.200", "1.20"}, {`\"z\":2, \"a\":1`, `\"a\":1, \"z\":2`},
					{`"resp_code"`, `"resp_code":"00000000","resp_code"`},
				} {
					changed := strings.Replace(string(response), mutation[0], mutation[1], 1)
					if changed == string(response) {
						t.Fatal("bad replacement")
					}
					if r, err := v.VerifyResponse([]byte(changed)); r != nil || err == nil {
						t.Fatal("changed signed data accepted")
					}
				}
			}
		}
	}
	invalid := f.config
	invalid.ResponseSignMode = "fallback"
	if _, err := NewClient(invalid); err == nil {
		t.Fatal("unknown mode accepted")
	}
	if _, err := NewVerifier(invalid); err == nil {
		t.Fatal("unknown verifier mode")
	}
	for _, raw := range []string{`{"a":1,"A":1}`, `{"a":1,"a":1}`, `{"x y":"v"}`, "[]", "{}{}", "null"} {
		if _, err := sortedResponse([]byte(raw)); err == nil {
			t.Error("invalid sorted data")
		}
	}
}
