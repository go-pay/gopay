package huifu

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/go-pay/gopay/internal/paywire"
	"github.com/huifurepo/bspay-go-sdk/BsPaySdk"
)

func TestInjectedHTTPClientDisablesRedirects(t *testing.T) {
	_, _, merchantPriv, _, _, platformPub := huifuFixtureKeys(t)
	client, err := NewClient(Config{
		ProductID: "PRODUCT", SysID: "MERCHANT", RsaMerchantPrivateKey: merchantPriv,
		RsaHuifuPublicKey: platformPub, BaseURL: "https://fixture.invalid",
		HTTPClient: &http.Client{Timeout: 90 * time.Second},
	})
	if err != nil {
		t.Fatal(err)
	}
	if client.httpClient.CheckRedirect(nil, nil) != http.ErrUseLastResponse || client.httpClient.Timeout != 60*time.Second {
		t.Fatal("injected HTTP policy was not restricted")
	}
	copyClient, err := client.WithHttpClient(&http.Client{Timeout: time.Second})
	if err != nil || copyClient.httpClient.CheckRedirect(nil, nil) != http.ErrUseLastResponse {
		t.Fatal("copied HTTP policy was not restricted")
	}
}

func TestNewClientRejectsUnsafeGatewayAddress(t *testing.T) {
	_, _, merchantPriv, _, _, platformPub := huifuFixtureKeys(t)
	for _, baseURL := range []string{
		"http://gateway.example",
		"https://gateway.example/?next=https://other.example",
		"https://gateway.example/../other",
		"https://gateway.example/path#fragment",
	} {
		if client, err := NewClient(Config{ProductID: "PRODUCT", SysID: "MERCHANT", RsaMerchantPrivateKey: merchantPriv, RsaHuifuPublicKey: platformPub, BaseURL: baseURL}); client != nil || err == nil {
			t.Fatalf("unsafe Huifu gateway was accepted: %q", baseURL)
		}
	}
}

func TestNewClientRejectsUnknownSignType(t *testing.T) {
	_, _, merchantPriv, _, _, platformPub := huifuFixtureKeys(t)
	if client, err := NewClient(Config{ProductID: "PRODUCT", SysID: "MERCHANT", SignType: "UNKNOWN", RsaMerchantPrivateKey: merchantPriv, RsaHuifuPublicKey: platformPub}); client != nil || err == nil {
		t.Fatal("unknown Huifu sign type was accepted")
	}
}

func TestExecuteRejectsUnsafePathBeforeTransport(t *testing.T) {
	_, _, merchantPriv, _, _, platformPub := huifuFixtureKeys(t)
	var calls int
	client, err := NewClient(Config{
		ProductID: "PRODUCT", SysID: "MERCHANT", RsaMerchantPrivateKey: merchantPriv, RsaHuifuPublicKey: platformPub,
		BaseURL: "https://fixture.invalid",
		HTTPClient: &http.Client{Transport: huifuRoundTripFunc(func(*http.Request) (*http.Response, error) {
			calls++
			return nil, errors.New("unexpected transport")
		})},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"", "foo", "/path?query=1", "/path/../other", "/路径"} {
		if _, err := client.Execute(t.Context(), path, map[string]any{}); err == nil {
			t.Fatalf("unsafe Huifu path was accepted: %q", path)
		}
	}
	if calls != 0 {
		t.Fatalf("unsafe path reached transport %d times", calls)
	}
}

func TestExecuteDoesNotExposeHTTPBody(t *testing.T) {
	_, _, merchantPriv, _, _, platformPub := huifuFixtureKeys(t)
	client, err := NewClient(Config{
		ProductID: "PRODUCT", SysID: "MERCHANT", RsaMerchantPrivateKey: merchantPriv,
		RsaHuifuPublicKey: platformPub, BaseURL: "https://fixture.invalid",
		HTTPClient: &http.Client{Transport: huifuRoundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusBadGateway, Body: io.NopCloser(strings.NewReader("private-provider-body")), Request: req}, nil
		})},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Execute(t.Context(), JSPayPath, JSPayRequest{ReqSeqId: "REQ-1"}); err == nil || strings.Contains(err.Error(), "private-provider-body") {
		t.Fatal("HTTP error exposed provider body")
	} else {
		var httpErr *HTTPError
		if !errors.As(err, &httpErr) || httpErr.StatusCode != http.StatusBadGateway {
			t.Fatalf("wrong HTTP error: %v", err)
		}
	}
}

func TestHuifuRejectsDuplicateEnvelopeFields(t *testing.T) {
	_, _, merchantPriv, _, _, platformPub := huifuFixtureKeys(t)
	client, err := NewClient(Config{ProductID: "PRODUCT", SysID: "MERCHANT", RsaMerchantPrivateKey: merchantPriv, RsaHuifuPublicKey: platformPub})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.decodeResponse(http.StatusOK, []byte(`{"sign":"a","sign":"b","data":{"resp_code":"00000000"}}`)); err == nil {
		t.Fatal("duplicate response field accepted")
	}
	if _, err := client.VerifyCallback([]byte(`{"sign":"a","sign":"b","resp_data":"{}"}`)); err == nil {
		t.Fatal("duplicate callback field accepted")
	}
}

func TestHuifuRejectsSignedResponseFromAnotherProduct(t *testing.T) {
	_, _, merchantPriv, _, platformPriv, platformPub := huifuFixtureKeys(t)
	platformSigner := &BsPaySdk.MerchSysConfig{RsaMerchPrivateKey: platformPriv, RsaHuifuPublicKey: platformPub}
	client, err := NewClient(Config{ProductID: "PRODUCT", SysID: "MERCHANT", RsaMerchantPrivateKey: merchantPriv, RsaHuifuPublicKey: platformPub})
	if err != nil {
		t.Fatal(err)
	}
	const data = `{"resp_code":"00000000","huifu_id":"MERCHANT"}`
	sign, err := BsPaySdk.Sign(data, platformSigner)
	if err != nil {
		t.Fatal(err)
	}
	raw := `{"sign":"` + sign + `","sys_id":"MERCHANT","product_id":"OTHER","data":` + data + `}`
	if _, err := client.decodeResponse(http.StatusOK, []byte(raw)); err == nil {
		t.Fatal("response from another product was accepted")
	}
}

func TestHuifuRejectsNonStringIdentityFields(t *testing.T) {
	_, _, merchantPriv, _, _, platformPub := huifuFixtureKeys(t)
	client, err := NewClient(Config{ProductID: "PRODUCT", SysID: "MERCHANT", RsaMerchantPrivateKey: merchantPriv, RsaHuifuPublicKey: platformPub})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.decodeResponse(http.StatusOK, []byte(`{"sign":"a","sys_id":123,"data":{"resp_code":"00000000"}}`)); err == nil {
		t.Fatal("numeric sys_id was accepted")
	}
	if _, err := client.decodeResponse(http.StatusOK, []byte(`{"sign":"a","sys_id":"","data":{"resp_code":"00000000"}}`)); err == nil {
		t.Fatal("empty sys_id was accepted")
	}
	if _, err := client.VerifyCallback([]byte(`{"sign":"a","product_id":123,"resp_data":"{}"}`)); err == nil {
		t.Fatal("numeric callback product_id was accepted")
	}
}

func TestDecodeResponseRequiresInitializedClient(t *testing.T) {
	if response, err := (&Client{}).decodeResponse(http.StatusOK, []byte(`{"sign":"x","data":{}}`)); response != nil || err == nil {
		t.Fatal("uninitialized response decoder did not return an error")
	}
}

type readFailure struct{}

func (readFailure) Read([]byte) (int, error) { return 0, errors.New("private-read-body") }

func TestExecuteProtectsTransportErrors(t *testing.T) {
	_, _, private, _, _, public := huifuFixtureKeys(t)
	client, err := NewClient(Config{SysID: "SYS", ProductID: "PRODUCT", RsaMerchantPrivateKey: private, RsaHuifuPublicKey: public})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		err  error
		body io.Reader
		want error
	}{
		{"network", errors.New("private-dial-error"), nil, paywire.ErrTransport},
		{"read", nil, readFailure{}, paywire.ErrTransport},
		{"timeout", context.DeadlineExceeded, nil, context.DeadlineExceeded},
		{"canceled", context.Canceled, nil, context.Canceled},
		{"oversize", nil, strings.NewReader(strings.Repeat("a", MaxResponseBody+1)), paywire.ErrTooLarge},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			c, err := client.WithHttpClient(&http.Client{Transport: huifuRoundTripFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				if tc.err != nil {
					return nil, tc.err
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(tc.body), Request: r}, nil
			})})
			if err != nil {
				t.Fatal(err)
			}
			result, err := c.Execute(t.Context(), JSPayPath, map[string]any{"req_seq_id": "DEMO"})
			if result != nil || !errors.Is(err, tc.want) || calls != 1 || strings.Contains(err.Error(), "private-") || strings.Contains(err.Error(), JSPayPath) {
				t.Fatal("missing limit, leaked source error or request retried")
			}
		})
	}
}
