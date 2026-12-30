package huiju

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"strings"
	"testing"

	"github.com/go-pay/gopay"
)

func TestAlipayH5SignedForm(t *testing.T) {
	c := New("M", "fixture-secret", true)
	c.SetHTTPClient(&http.Client{Transport: queryFixtureTransport(func(*http.Request) (*http.Response, error) { t.Fatal("unexpected dispatch"); return nil, nil })})
	bm := prepayFixture("ALIPAY_H5").Set("q9_TransactionModel", "MODEL2").Set("p7_Mp", "hello + world")
	before := maps.Clone(bm)
	if err := ValidateAlipayH5Form("M", bm); err != nil {
		t.Fatal(err)
	}
	if ValidateAggregatePrepay("M", bm) == nil {
		t.Error("direct jump signed as synchronous operation")
	}
	form, err := c.AlipayH5Form(t.Context(), bm)
	if err != nil || !maps.Equal(bm, before) || form.GatewayURL != "https://trade.joinpay.com/tradeRt/uniPay" ||
		form.Params["p0_Version"] != "2.6" || form.Params["p1_MerchantNo"] != "M" || form.Params["p7_Mp"] != "hello + world" ||
		!strings.EqualFold(form.Params["hmac"], unionFixtureSign("2.6MORDER1.001商品hello + worldALIPAY_H5MODEL2REPORT")) {
		t.Fatal("bad form", err)
	}
	if _, err := c.AggregatePrepay(t.Context(), bm); !errors.Is(err, ErrInput) {
		t.Fatal("MODEL2 sent")
	}
	if _, err := c.BuildAggregatePrepayRequest(t.Context(), bm); !errors.Is(err, ErrInput) {
		t.Fatal("MODEL2 accepted as a normal POST")
	}
	if _, err := c.VerifyAggregatePrepayResponse(t.Context(), nil, bm); !errors.Is(err, ErrInput) {
		t.Fatal("attempted MODEL2 verification")
	}
	for _, bad := range []BodyMap{prepayFixture("ALIPAY_NATIVE"), prepayFixture("ALIPAY_H5"), maps.Clone(bm).Set("q9_TransactionModel", "MODEL3"), maps.Clone(bm).Set("q1_FrpCode", "WEIXIN_NATIVE")} {
		if v, err := c.AlipayH5Form(t.Context(), bad); v != nil || !errors.Is(err, ErrInput) {
			t.Fatal("wrong form accepted")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.AlipayH5Form(ctx, bm); !errors.Is(err, context.Canceled) {
		t.Error("context cancellation lost")
	}
	if _, err := New("M", "key", false).AlipayH5Form(t.Context(), bm); err == nil {
		t.Error("non-production client used production gateway")
	}
}

func TestAggregateSplitRequestAndResponse(t *testing.T) {
	c := New("M", "fixture-secret", true)
	c.SetHTTPClient(&http.Client{Transport: queryFixtureTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("split operation initiated transport")
		return nil, nil
	})})
	bm := prepayFixture("ALIPAY_H5").Set("q9_TransactionModel", "MODEL3").Set("p7_Mp", "memo")
	req, err := c.BuildAggregatePrepayRequest(t.Context(), bm)
	if err != nil {
		t.Fatal(err)
	}
	defer req.Body.Close()
	if req.URL.String() != "https://trade.joinpay.com/tradeRt/uniPay" || req.Method != "POST" || req.ParseForm() != nil ||
		req.PostForm.Get("q9_TransactionModel") != "MODEL3" || !strings.EqualFold(req.PostForm.Get("hmac"), unionFixtureSign("2.6MORDER1.001商品memoALIPAY_H5MODEL3REPORT")) {
		t.Fatal("wrong H5 signed post")
	}
	wire := func(product, memo, launch, version string) []byte {
		b, err := json.Marshal(map[string]string{"r0_Version": version, "r1_MerchantNo": "M", "r2_OrderNo": "ORDER", "r3_Amount": "1.00", "r4_Cur": "1", "r5_Mp": memo, "r6_FrpCode": product, "r7_TrxNo": "TX", "ra_Code": "100", "rc_Result": launch,
			"hmac": unionFixtureSign(version + "MORDER1.001" + memo + product + "TX100" + launch)})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	for _, tc := range []struct {
		model, launch string
		ok            bool
	}{
		{"MODEL3", "https://pay.invalid/redirect?token=" + strings.Repeat("x", 352), true}, {"MODEL3", "http://pay.invalid/", false},
		{"MODEL3", "https://login@pay.invalid/", false}, {"MODEL3", "<form>token</form>", false}, {"MODEL3", "", false},
		{"MODEL1", "<form>token</form>", true}, {"MODEL1", "", false},
	} {
		original := maps.Clone(bm).Set("q9_TransactionModel", tc.model)
		b := wire("ALIPAY_H5", "memo", tc.launch, "2.6")
		v, err := c.VerifyAggregatePrepayResponse(t.Context(), b, original)
		if (v != nil) != tc.ok || (err == nil) != tc.ok {
			t.Error("unexpected launch response", tc.model, err)
		}
	}
	for _, raw := range [][]byte{wire("WEIXIN_NATIVE", "memo", "https://pay.invalid", "2.6"), wire("ALIPAY_H5", "other", "https://pay.invalid", "2.6"), wire("ALIPAY_H5", "memo", "https://pay.invalid", "1.0")} {
		if v, err := c.VerifyAggregatePrepayResponse(t.Context(), raw, bm); v != nil || !errors.Is(err, ErrIdentity) {
			t.Error("wrong result")
		}
	}
	union := prepayFixture("UNIONPAY_SYT")
	for _, version := range []string{"1.0", "2.6"} {
		raw := wire("UNIONPAY_SYT", "", "00123", version)
		if v, err := c.VerifyAggregatePrepayResponse(t.Context(), raw, union); err != nil || v["rc_Result"] != "00123" {
			t.Error("invalid UnionPay launch", err)
		}
		changed := strings.Replace(string(raw), "00123", "00124", 1)
		if v, err := c.VerifyAggregatePrepayResponse(t.Context(), []byte(changed), union); v != nil || !errors.Is(err, gopay.VerifySignatureErr) {
			t.Error("changed TN accepted")
		}
	}
}
