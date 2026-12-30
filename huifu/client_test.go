package huifu

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/huifurepo/bspay-go-sdk/BsPaySdk"
)

type huifuRoundTripFunc func(*http.Request) (*http.Response, error)

func (f huifuRoundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func huifuFixtureKeys(t testing.TB) (merchant, platform *rsa.PrivateKey, merchantPriv, merchantPub, platformPriv, platformPub string) {
	t.Helper()
	var err error
	merchant, err = rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	platform, err = rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	merchantDER, err := x509.MarshalPKCS8PrivateKey(merchant)
	if err != nil {
		t.Fatal(err)
	}
	merchantPubDER, err := x509.MarshalPKIXPublicKey(&merchant.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	platformDER, err := x509.MarshalPKCS8PrivateKey(platform)
	if err != nil {
		t.Fatal(err)
	}
	platformPubDER, err := x509.MarshalPKIXPublicKey(&platform.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return merchant, platform,
		base64.StdEncoding.EncodeToString(merchantDER),
		base64.StdEncoding.EncodeToString(merchantPubDER),
		base64.StdEncoding.EncodeToString(platformDER),
		base64.StdEncoding.EncodeToString(platformPubDER)
}

func TestExecuteUsesInjectedTransportAndVerifiesExactData(t *testing.T) {
	_, _, merchantPriv, merchantPub, platformPriv, platformPub := huifuFixtureKeys(t)
	platformSigner := &BsPaySdk.MerchSysConfig{RsaMerchPrivateKey: platformPriv, RsaHuifuPublicKey: merchantPub}
	var calls atomic.Int32
	client, err := NewClient(Config{
		IsProd:                true,
		ProductID:             "PRODUCT",
		SysID:                 "MERCHANT",
		RsaMerchantPrivateKey: merchantPriv,
		RsaHuifuPublicKey:     platformPub,
		BaseURL:               "https://fixture.invalid",
		HTTPClient: &http.Client{Transport: huifuRoundTripFunc(func(req *http.Request) (*http.Response, error) {
			calls.Add(1)
			if req.URL.Path != JSPayPath || req.Method != http.MethodPost {
				t.Fatalf("unexpected request: %s %s", req.Method, req.URL)
			}
			body, readErr := io.ReadAll(req.Body)
			if readErr != nil {
				t.Fatal(readErr)
			}
			var requestEnvelope map[string]json.RawMessage
			if err := json.Unmarshal(body, &requestEnvelope); err != nil {
				t.Fatal(err)
			}
			var requestData map[string]json.RawMessage
			if err := json.Unmarshal(requestEnvelope["data"], &requestData); err != nil {
				t.Fatal(err)
			}
			if string(requestData["req_seq_id"]) != `"REQ-1"` || string(requestData["huifu_id"]) != `"MERCHANT"` {
				t.Fatalf("request data lost identity: %s", requestEnvelope["data"])
			}
			var requestSign string
			if err := json.Unmarshal(requestEnvelope["sign"], &requestSign); err != nil {
				t.Fatal(err)
			}
			verified, verifyErr := BsPaySdk.SignVerify(requestSign, string(requestEnvelope["data"]), platformSigner)
			if verifyErr != nil || !verified {
				t.Fatalf("request signature invalid: %v", verifyErr)
			}

			data := `{"resp_code":"00000000","resp_desc":"成功","req_seq_id":"REQ-1","trans_amt":1.230}`
			responseSign, signErr := BsPaySdk.Sign(data, platformSigner)
			if signErr != nil {
				t.Fatal(signErr)
			}
			response := `{"sign":"` + responseSign + `","sys_id":"MERCHANT","product_id":"PRODUCT","data":` + data + `}`
			return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(response)), Request: req}, nil
		})},
	})
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.JSPay(context.Background(), JSPayRequest{
		ReqDate: "20261228", ReqSeqId: "REQ-1", HuifuId: "MERCHANT", GoodsDesc: "商品", TradeType: "ALIPAY", TransAmt: "1.23",
		ExtendInfos: map[string]interface{}{"notify_url": "https://merchant.invalid/notify"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !response.IsAccepted() || response.DataString("trans_amt") != "1.230" || calls.Load() != 1 {
		t.Fatalf("unexpected response: accepted=%v amount=%q calls=%d", response.IsAccepted(), response.DataString("trans_amt"), calls.Load())
	}
}

func TestExecuteRejectsTamperedResponse(t *testing.T) {
	_, platform, merchantPriv, _, platformPriv, platformPub := huifuFixtureKeys(t)
	platformSigner := &BsPaySdk.MerchSysConfig{RsaMerchPrivateKey: platformPriv, RsaHuifuPublicKey: platformPub}
	data := `{"resp_code":"00000000","req_seq_id":"REQ-1"}`
	sign, err := BsPaySdk.Sign(data, platformSigner)
	if err != nil {
		t.Fatal(err)
	}
	client, err := NewClient(Config{
		ProductID:             "PRODUCT",
		SysID:                 "MERCHANT",
		RsaMerchantPrivateKey: merchantPriv,
		RsaHuifuPublicKey:     platformPub,
		BaseURL:               "https://fixture.invalid",
		HTTPClient: &http.Client{Transport: huifuRoundTripFunc(func(req *http.Request) (*http.Response, error) {
			body := `{"sign":"` + sign + `","sys_id":"MERCHANT","product_id":"PRODUCT","data":` + data + `}`
			body = strings.Replace(body, "REQ-1", "REQ-2", 1)
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
		})},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.JSPay(context.Background(), JSPayRequest{ReqSeqId: "REQ-1"}); err == nil {
		t.Fatal("tampered response was accepted")
	} else {
		var signatureErr *SignatureError
		if !errors.As(err, &signatureErr) {
			t.Fatalf("wrong error type: %v", err)
		}
	}
	_ = platform
}

func TestCanceledContextDoesNotReachTransport(t *testing.T) {
	_, _, merchantPriv, _, _, platformPub := huifuFixtureKeys(t)
	var calls atomic.Int32
	client, err := NewClient(Config{
		ProductID:             "PRODUCT",
		SysID:                 "MERCHANT",
		RsaMerchantPrivateKey: merchantPriv,
		RsaHuifuPublicKey:     platformPub,
		BaseURL:               "https://fixture.invalid",
		HTTPClient: &http.Client{Transport: huifuRoundTripFunc(func(*http.Request) (*http.Response, error) {
			calls.Add(1)
			return nil, errors.New("unexpected transport")
		})},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := client.JSPay(ctx, JSPayRequest{ReqSeqId: "REQ-1"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("unexpected cancellation error: %v", err)
	}
	if calls.Load() != 0 {
		t.Fatalf("canceled request reached transport: %d", calls.Load())
	}
}

func TestVerifyDataSignatureKeepsRawJSON(t *testing.T) {
	_, platform, merchantPriv, _, platformPriv, platformPub := huifuFixtureKeys(t)
	platformSigner := &BsPaySdk.MerchSysConfig{RsaMerchPrivateKey: platformPriv, RsaHuifuPublicKey: platformPub}
	const raw = `{"amount":1.230,"description":"<&"}`
	sign, err := BsPaySdk.Sign(raw, platformSigner)
	if err != nil {
		t.Fatal(err)
	}
	client, err := NewClient(Config{ProductID: "PRODUCT", SysID: "MERCHANT", RsaMerchantPrivateKey: merchantPriv, RsaHuifuPublicKey: platformPub})
	if err != nil {
		t.Fatal(err)
	}
	if err := client.VerifyDataSignature([]byte(raw), sign); err != nil {
		t.Fatal(err)
	}
	_ = platform
}

func TestVerifyCallbackUsesExactRespDataAndBindsMerchant(t *testing.T) {
	_, _, merchantPriv, _, platformPriv, platformPub := huifuFixtureKeys(t)
	platformSigner := &BsPaySdk.MerchSysConfig{RsaMerchPrivateKey: platformPriv, RsaHuifuPublicKey: platformPub}
	client, err := NewClient(Config{ProductID: "PRODUCT", SysID: "MERCHANT", RsaMerchantPrivateKey: merchantPriv, RsaHuifuPublicKey: platformPub})
	if err != nil {
		t.Fatal(err)
	}
	const data = `{"resp_code":"00000000","huifu_id":"MERCHANT","trans_stat":"S","trans_amt":1.230}`
	sign, err := BsPaySdk.Sign(data, platformSigner)
	if err != nil {
		t.Fatal(err)
	}
	raw := `{"resp_code":"00000000","resp_desc":"ok","sign":"` + sign + `","resp_data":` + mustJSONQuote(t, data) + `}`
	notify, err := client.VerifyCallback([]byte(raw))
	if err != nil || !notify.IsPaySuccess() || notify.DataString("trans_amt") != "1.230" {
		t.Fatalf("callback verification failed: %v %#v", err, notify)
	}
	bad := strings.Replace(raw, `\"MERCHANT\"`, `\"OTHER\"`, 1)
	if _, err := client.VerifyCallback([]byte(bad)); err == nil {
		t.Fatal("callback with changed signed data was accepted")
	}
}

func TestVerifyCallbackRejectsDuplicateFieldsInsideRespData(t *testing.T) {
	_, _, merchantPriv, _, platformPriv, platformPub := huifuFixtureKeys(t)
	platformSigner := &BsPaySdk.MerchSysConfig{RsaMerchPrivateKey: platformPriv, RsaHuifuPublicKey: platformPub}
	client, err := NewClient(Config{ProductID: "PRODUCT", SysID: "MERCHANT", RsaMerchantPrivateKey: merchantPriv, RsaHuifuPublicKey: platformPub})
	if err != nil {
		t.Fatal(err)
	}
	const data = `{"huifu_id":"MERCHANT","huifu_id":"OTHER","trans_stat":"S"}`
	sign, err := BsPaySdk.Sign(data, platformSigner)
	if err != nil {
		t.Fatal(err)
	}
	raw := `{"resp_code":"00000000","sign":"` + sign + `","resp_data":` + mustJSONQuote(t, data) + `}`
	if _, err := client.VerifyCallback([]byte(raw)); err == nil {
		t.Fatal("duplicate callback data field was accepted")
	}
}

func mustJSONQuote(t *testing.T, value string) string {
	t.Helper()
	b, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
