package shouxinyi

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/go-pay/gopay"
	"github.com/go-pay/gopay/internal/paywire"
	"github.com/go-pay/gopay/shouxinyi/utils"
)

type merchantFixture struct {
	client             *Client
	merchant, platform *rsa.PrivateKey
}

func newMerchantFixture(t testing.TB) *merchantFixture {
	t.Helper()
	m, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	p, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	c, err := NewClient("M", "P", m, &p.PublicKey, "https://fixture.invalid")
	if err != nil {
		t.Fatal(err)
	}
	c.SetHTTPClient(&http.Client{Transport: shouxinyiRoundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("unexpected network request")
		return nil, ErrInput
	})})
	return &merchantFixture{c, m, p}
}

// source 由测试用例按接口表独立写出，不调用生产排序函数。
func (f *merchantFixture) reply(t testing.TB, raw, source string) ([]byte, string) {
	t.Helper()
	if source != "" {
		sig, err := utils.Sign(utils.Sha1(source), f.platform)
		if err != nil {
			t.Fatal(err)
		}
		raw = strings.TrimSuffix(raw, "}") + `,"hmac":"` + sig + `"}`
	}
	const session = "demoSessionKeyAA"
	key, err := utils.PublicEncrypt(session, &f.merchant.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	data, err := utils.AesECBEncrypt(raw, session)
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(CallbackEnvelope{Data: data})
	if err != nil {
		t.Fatal(err)
	}
	return body, key
}

func TestBuildRequestDoesNotModifySharedInput(t *testing.T) {
	f := newMerchantFixture(t)
	var req = QueryOrder{RequestId: "Q", MerchantId: "M", PartnerId: "P", Hmac: "stale"}
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			r, err := f.client.BuildRequest(t.Context(), Query, &req)
			if err != nil {
				t.Error(err)
				return
			}
			defer r.Body.Close()
			key, e := utils.PrivateDecrypt(r.Header.Get("encryptKey"), f.platform)
			data, e2 := io.ReadAll(r.Body)
			plain, e3 := utils.AesECBDecrypt(string(data), key)
			var parsed QueryOrder
			if e != nil || e2 != nil || e3 != nil || json.Unmarshal([]byte(plain), &parsed) != nil || parsed.RequestId != "Q" ||
				r.Header.Get("requestId") != "Q" || r.Header.Get("merchantId") != "M" || r.Header.Get("partnerId") != "P" ||
				utils.VerifySign(utils.Sha1("M#P#Q#"), &f.merchant.PublicKey, parsed.Hmac) != nil {
				t.Error("encrypted request or signature mismatch")
			}
		})
	}
	group.Wait()
	if req.Hmac != "stale" {
		t.Error("input modified")
	}
	for _, bad := range []QueryOrder{{RequestId: "Q", MerchantId: "other"}, {RequestId: "Q", MerchantId: "M", PartnerId: "other"}, {RequestId: "Q\nR", MerchantId: "M"}, {RequestId: strings.Repeat("Q", 51), MerchantId: "M"}} {
		if r, err := f.client.BuildRequest(t.Context(), Query, &bad); err == nil || r != nil {
			t.Fatal("invalid identity")
		}
	}
	f.client.SetBaseURL("http://untrusted.invalid")
	if r, err := f.client.BuildRequest(t.Context(), Query, &req); r != nil || !errors.Is(err, paywire.ErrEndpoint) {
		t.Fatal("invalid origin fell back to production")
	}
}

func TestVerifyResponseDoesNotExposeUnverifiedFields(t *testing.T) {
	f := newMerchantFixture(t)
	const raw = `{"status":"SUCCESS","requestId":"Q","merchantId":"M","partnerId":"P"}`
	const source = "M#P#Q#SUCCESS#"
	var out = OrderResponse{SerialNumber: "prior"}
	for _, tc := range []struct {
		raw, source string
		want        error
	}{
		{raw, "", gopay.VerifySignatureErr}, {raw, source + "X", gopay.VerifySignatureErr},
		{strings.Replace(raw, `"Q"`, `"R"`, 1), "M#P#R#SUCCESS#", ErrIdentity},
		{strings.Replace(raw, `"P"`, `"X"`, 1), "M#X#Q#SUCCESS#", ErrIdentity},
		{strings.Replace(raw, "requestId", "RequestId", 1), source, paywire.ErrMessage},
	} {
		body, key := f.reply(t, tc.raw, tc.source)
		if err := f.client.VerifyResponse(body, key, "Q", &out); !errors.Is(err, tc.want) || out.SerialNumber != "prior" || out.Status != "" || out.Hmac != "" {
			t.Errorf("wrong result: %v", err)
		}
	}
	body, key := f.reply(t, raw, source)
	if err := f.client.VerifyResponse(body, key, "Q", &out); err != nil || out.Status != "SUCCESS" || out.RequestId != "Q" || out.SerialNumber != "" {
		t.Fatal("verification or stale output", err)
	}
	for _, s := range []string{"", "E001#M#ERROR#"} {
		body, key = f.reply(t, `{"merchantId":"M","status":"ERROR","code":"E001"}`, s)
		err := f.client.VerifyResponse(body, key, "Q", &out)
		var biz *BusinessError
		if !errors.As(err, &biz) || biz.Verified != (s != "") || biz.Code != "E001" {
			t.Fatal("wrong rejection", err)
		}
	}
}

func TestExecuteRequestRejectsDuplicateKeyHeader(t *testing.T) {
	f := newMerchantFixture(t)
	body, key := f.reply(t, `{"status":"SUCCESS","requestId":"Q","merchantId":"M"}`, "M#Q#SUCCESS#")
	f.client.SetHTTPClient(&http.Client{Transport: shouxinyiRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		var hdr = http.Header{}
		hdr.Add("encryptKey", key)
		hdr.Add("encryptKey", key)
		return &http.Response{StatusCode: 200, Header: hdr, Body: io.NopCloser(strings.NewReader(string(body))), Request: r}, nil
	})})
	var dst ResponseObject
	if err := f.client.ExecuteRequest(Query, &QueryOrder{RequestId: "Q", MerchantId: "M", PartnerId: "P"}, &dst); err == nil || dst.Status != "" {
		t.Fatal("multiple envelope keys accepted")
	}
}
