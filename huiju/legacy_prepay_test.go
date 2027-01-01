package huiju

import (
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/go-pay/gopay"
)

func TestLegacyAlipayH5ProductText(t *testing.T) {
	const memo = "token+A%2B"
	const notify = "https://merchant.invalid/notify?ref=A+B"
	const ticket = "https://pay.invalid/launch?token=A+B"
	for _, tc := range []struct {
		name, product, title, desc, wantTitle, wantDesc string
	}{
		{"both", "ALIPAY_H5", "组合 A+B", "小件+配件", "组合 A＋B", "小件＋配件"},
		{"description only", "ALIPAY_H5", "文具", "A++B+", "文具", "A＋＋B＋"},
		{"optional description", "ALIPAY_H5", "C++", "", "C＋＋", ""},
		{"already full width", "ALIPAY_H5", "A＋B", " 甲 乙 ", "A＋B", " 甲 乙 "},
		{"literal escape", "ALIPAY_H5", "A%2B&B", "x=y %2b+", "A%2B&B", "x=y %2b＋"},
		{"rune limits", "ALIPAY_H5", strings.Repeat("+", 60), strings.Repeat("+", 300), strings.Repeat("＋", 60), strings.Repeat("＋", 300)},
		{"another Alipay product", "ALIPAY_NATIVE", "A+B", "+", "A+B", "+"},
		{"another channel", "WEIXIN_NATIVE", "A+B", "A+B", "A+B", "A+B"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := prepayFixture(tc.product).Set("p5_ProductName", tc.title).Set("p7_Mp", memo).Set("p9_NotifyUrl", notify)
			if tc.desc != "" {
				input.Set("p6_ProductDesc", tc.desc)
			}
			before := maps.Clone(input)
			client := New("M", "fixture-secret", true)
			var calls int
			client.SetHTTPClient(&http.Client{Transport: queryFixtureTransport(func(req *http.Request) (*http.Response, error) {
				calls++
				if req.URL.Path != "/trade/uniPayApi.action" || req.Method != http.MethodPost || req.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
					t.Fatal("unexpected legacy payment request")
				}
				raw, err := io.ReadAll(req.Body)
				if err != nil {
					t.Fatal(err)
				}
				form, err := url.ParseQuery(string(raw))
				if err != nil || form.Get("p5_ProductName") != tc.wantTitle || form.Get("p6_ProductDesc") != tc.wantDesc ||
					form.Has("p6_ProductDesc") != (tc.desc != "") || form.Get("p7_Mp") != memo || form.Get("p9_NotifyUrl") != notify {
					t.Fatal("incorrect wire values or double encoding")
				}
				want := "2.6MORDER1.001" + tc.wantTitle + tc.wantDesc + memo + notify + tc.product + "REPORT"
				if !strings.EqualFold(form.Get("hmac"), unionFixtureSign(want)) {
					t.Fatal("signature and transmitted text differ")
				}
				// Reproduce a second form decode only on the product text.
				if tc.name == "both" {
					if original, _ := url.QueryUnescape(tc.title); original != "组合 A B" {
						t.Fatal("invalid control case")
					}
					title, _ := url.QueryUnescape(form.Get("p5_ProductName"))
					desc, _ := url.QueryUnescape(form.Get("p6_ProductDesc"))
					if !strings.EqualFold(form.Get("hmac"), unionFixtureSign("2.6MORDER1.001"+title+desc+memo+notify+tc.product+"REPORT")) {
						t.Fatal("second form decode changed signed display text")
					}
				}
				body := legacyResponseBody(unionPrepayFields, map[string]string{
					"r0_Version": "2.6", "r1_MerchantNo": "M", "r2_OrderNo": "ORDER", "r3_Amount": "1.00", "r4_Cur": "1",
					"r5_Mp": memo, "r6_FrpCode": tc.product, "r7_TrxNo": "JP", "ra_Code": "100", "rc_Result": ticket,
				})
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
			})})
			result, err := client.UniPayApi(input)
			if err != nil || calls != 1 || result == nil || result.R5Mp != memo || result.RcResult != ticket || !maps.Equal(input, before) {
				t.Fatal("lost the original input or signed response", err)
			}
		})
	}
}

func TestProductNameInQueryUsesSignedValue(t *testing.T) {
	client := New("M", "fixture-secret", true)
	var title string
	client.SetHTTPClient(&http.Client{Transport: queryFixtureTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/tradeRt/queryOrder" {
			t.Fatal("unexpected query path")
		}
		raw, err := json.Marshal(map[string]string{
			"r0_Version": "2.6", "r1_MerchantNo": "M", "r2_OrderNo": "ORDER", "r3_Amount": "1.00",
			"r4_ProductName": title, "r5_TrxNo": "JP", "r8_FrpCode": "ALIPAY_H5", "ra_Status": "100", "rb_Code": "100",
			"hmac": unionFixtureSign("2.6MORDER1.00A+BJPALIPAY_H5100100"),
		})
		if err != nil {
			t.Fatal(err)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(string(raw))), Request: r}, nil
	})})
	title = "A+B"
	if v, err := client.AggregateQuery(t.Context(), "ORDER"); err != nil || v["r4_ProductName"] != title {
		t.Fatal("query text did not round trip", err)
	}
	title = "A＋B"
	if v, err := client.AggregateQuery(t.Context(), "ORDER"); v != nil || !errors.Is(err, gopay.VerifySignatureErr) {
		t.Fatal("changed product name accepted")
	}
}

func TestLegacyAlipayH5RejectsInvalidProductText(t *testing.T) {
	c := New("M", "fixture-secret", true)
	c.SetHTTPClient(&http.Client{Transport: queryFixtureTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("invalid display text reached transport")
		return nil, nil
	})})
	for _, tc := range []struct{ field, value string }{
		{"p5_ProductName", strings.Repeat("+", 61)}, {"p6_ProductDesc", strings.Repeat("+", 301)},
		{"p5_ProductName", "A+\xff"}, {"p6_ProductDesc", "\xfe+B"},
	} {
		if got, err := c.UniPayApi(prepayFixture("ALIPAY_H5").Set(tc.field, tc.value)); got != nil || !errors.Is(err, ErrInput) {
			t.Fatal("accepted invalid display text")
		}
	}
}

func TestLegacyProductTextDoesNotAffectOtherSignatures(t *testing.T) {
	c := New("M", "fixture-secret", true)
	input := prepayFixture("ALIPAY_H5").Set("p5_ProductName", "A+B").Set("p6_ProductDesc", "C+D")
	req, err := c.BuildAggregatePrepayRequest(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	defer req.Body.Close()
	if req.ParseForm() != nil || req.PostForm.Get("p5_ProductName") != "A+B" || req.PostForm.Get("p6_ProductDesc") != "C+D" ||
		!strings.EqualFold(req.PostForm.Get("hmac"), unionFixtureSign("2.6MORDER1.001A+BC+DALIPAY_H5REPORT")) {
		t.Fatal("tradeRt signature was changed")
	}
	model2, err := c.AlipayH5Form(t.Context(), input.Set("q9_TransactionModel", "MODEL2"))
	if err != nil || model2.Params["p5_ProductName"] != "A+B" || !strings.EqualFold(model2.Params["hmac"], unionFixtureSign("2.6MORDER1.001A+BC+DALIPAY_H5MODEL2REPORT")) {
		t.Fatal("MODEL2 signature was changed")
	}

	n := url.Values{"r0_Version": {"2.6"}, "r1_MerchantNo": {"M"}, "r2_OrderNo": {"ORDER"}, "r3_Amount": {"1.00"},
		"r4_Cur": {"1"}, "r5_Mp": {"A+B"}, "r6_Status": {"100"}, "r7_TrxNo": {"JP"}, "rk_FrpCode": {"ALIPAY_H5"}}
	n.Set("hmac", unionFixtureSign("2.6MORDER1.001A+B100JPALIPAY_H5"))
	v, err := c.VerifyPaymentNotify(t.Context(), []byte(n.Encode()))
	if err != nil || v["r5_Mp"] != "A+B" {
		t.Fatal("lost original notification", err)
	}
	for _, changed := range []string{"A＋B", "A B", "A%2BB"} {
		n.Set("r5_Mp", changed)
		if v, err := c.VerifyPaymentNotify(t.Context(), []byte(n.Encode())); v != nil || !errors.Is(err, gopay.VerifySignatureErr) {
			t.Fatal("accepted rewritten signed data")
		}
	}
}
