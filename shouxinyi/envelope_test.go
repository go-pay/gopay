package shouxinyi

import (
	"errors"
	"strings"
	"testing"

	"github.com/go-pay/gopay"
	"github.com/go-pay/gopay/internal/paywire"
)

func TestRequestEncryptionFailureHasNoPartialOutput(t *testing.T) {
	f := newMerchantFixture(t)
	for _, tc := range []struct {
		name, session string
		err           error
	}{
		{"generator error", "", errors.New("private entropy diagnostic")},
		{"empty key", "", nil},
		{"invalid key length", "short", nil},
		{"wrong protocol key length", strings.Repeat("a", 24), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			header, body, err := f.client.encryptRequest([]byte("{}"), func(n int) (string, error) {
				if n != AesKeyLength {
					t.Fatal("wrong session size")
				}
				return tc.session, tc.err
			})
			if header != "" || body != "" || !errors.Is(err, gopay.SignatureErr) {
				t.Fatal("partial encrypted request or diagnostic returned", err)
			}
		})
	}
	// A client created using the legacy initializer may have an invalid public key.
	key := f.platform.PublicKey
	key.E = 4
	c := *f.client
	c.publicKey = &key
	if req, err := c.BuildRequest(t.Context(), Query, &CommonReq{RequestId: "R"}); req != nil || !errors.Is(err, gopay.SignatureErr) {
		t.Fatal("invalid platform key reached the wire", err)
	}
}

func TestBankFieldNamesAreExact(t *testing.T) {
	f := newMerchantFixture(t)
	for _, name := range []string{"RealBankSerialNumber", "REALBANKREQUESTNUMBER"} {
		if err := f.client.authenticate([]byte(`{"`+name+`":"X"}`), false); !errors.Is(err, paywire.ErrMessage) {
			t.Fatal("case alias accepted", name, err)
		}
	}
}
