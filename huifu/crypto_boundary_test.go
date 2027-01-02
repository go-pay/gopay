package huifu

import (
	"crypto"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/base64"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/huifurepo/bspay-go-sdk/BsPaySdk"
)

type failingSigner struct{ crypto.Signer }

func (failingSigner) Sign(io.Reader, []byte, crypto.SignerOpts) ([]byte, error) {
	return nil, errors.New("private signer detail")
}

func TestSigningFailureDoesNotSendOrLeak(t *testing.T) {
	f := newResponseFixture(t)
	for _, keys := range []*signKeys{{}, {private: failingSigner{}}, {sm2Private: failingSigner{}}} {
		c := *f.Client
		c.keys = keys
		if req, err := c.BuildRequest(t.Context(), JSPayPath, map[string]any{"req_seq_id": "R"}); req != nil || err == nil || strings.Contains(err.Error(), "private signer detail") {
			t.Fatal("signing failure leaked detail or created request")
		}
	}
	invalid := *f.keys.public
	invalid.E = 0
	c := Client{keys: &signKeys{encryption: &invalid}}
	if out, err := c.encryptAccountField("fixture"); out != "" || !errors.Is(err, errSettlement) {
		t.Fatal("invalid platform key did not stop encryption")
	}
	if f.verifyContent(strings.Repeat("!", base64.StdEncoding.EncodedLen(f.keys.public.Size())), "{}") {
		t.Fatal("invalid base64 accepted")
	}
}

func TestSM2InvalidContainers(t *testing.T) {
	keys, err := BsPaySdk.GenerateSm2KeyPair()
	if err != nil {
		t.Fatal(err)
	}
	huge := strings.Repeat("x", 64<<10+1)
	if _, err := newSM2Keys(huge, keys.PublicKey); !errors.Is(err, errSM2Key) {
		t.Fatal("oversized private key")
	}
	if _, err := sm2PublicKey(huge); !errors.Is(err, errSM2Key) {
		t.Fatal("oversized public key")
	}
	var private struct {
		Version    int
		Algorithm  pkix.AlgorithmIdentifier
		PrivateKey []byte
	}
	var public struct {
		Algorithm pkix.AlgorithmIdentifier
		PublicKey asn1.BitString
	}
	decode := func(text string, out any) {
		t.Helper()
		der, err := base64.StdEncoding.DecodeString(text)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := asn1.Unmarshal(der, out); err != nil {
			t.Fatal(err)
		}
	}
	encode := func(value any) string {
		t.Helper()
		der, err := asn1.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		return base64.StdEncoding.EncodeToString(der)
	}
	decode(keys.PrivateKey, &private)
	decode(keys.PublicKey, &public)
	private.PrivateKey = []byte("malformed")
	public.PublicKey = asn1.BitString{Bytes: []byte("malformed"), BitLength: 72}
	if _, err := newSM2Keys(encode(private), keys.PublicKey); !errors.Is(err, errSM2Key) {
		t.Fatal("malformed PKCS#8 accepted")
	}
	if _, err := sm2PublicKey(encode(public)); !errors.Is(err, errSM2Key) {
		t.Fatal("malformed PKIX accepted")
	}
	v, err := NewVerifier(Config{SysID: "S", ProductID: "P", SignType: SignTypeSM2, Sm2HuifuPublicKey: keys.PublicKey})
	if err != nil {
		t.Fatal(err)
	}
	if v.VerifyDataSignature([]byte("{}"), strings.Repeat("a", 162)) == nil {
		t.Fatal("oversized signature accepted")
	}
}
