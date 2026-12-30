package gopaycli

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/go-pay/gopay/huifu"
	"github.com/huifurepo/bspay-go-sdk/BsPaySdk"
)

const (
	hfV4Create          = `{"huifu_id":"STORE","req_date":"20261201","req_seq_id":"PAY","trade_type":"T_MINIAPP","method_expand":{"sub_openid":"private-account"},"trans_amt":"1.23","goods_desc":"商品"}`
	hfV4Refund          = `{"huifu_id":"STORE","req_date":"20261202","req_seq_id":"REF","org_req_date":"20261201","org_req_seq_id":"PAY","ord_amt":"0.02"}`
	hfV2Close           = `{"huifu_id":"STORE","req_date":"20261202","req_seq_id":"CLOSE","org_req_date":"20261201","org_req_seq_id":"PAY"}`
	hfV4QueryArgs       = "v4-query --request-date 20261201 --request-no PAY --amount 1.23 --transaction HP"
	hfV4RefundQueryArgs = "v4-refund-query --request-date 20261202 --request-no REF --amount 0.02 --transaction HR"
	hfV4QueryData       = `{"huifu_id":"STORE","req_date":"20261201","req_seq_id":"PAY","hf_seq_id":"HP","trans_stat":"S","trans_amt":"1.23","resp_code":"00000000"}`
	hfV4RefundQueryData = `{"huifu_id":"STORE","org_req_date":"20261202","org_req_seq_id":"REF","org_hf_seq_id":"HR","ord_amt":"0.02","actual_ref_amt":"0.01","trans_stat":"P","resp_code":"00000000"}`
	hfV2CloseData       = `{"huifu_id":"STORE","req_date":"20261202","req_seq_id":"CLOSE","org_req_date":"20261201","org_req_seq_id":"PAY","org_hf_seq_id":"HP","trans_stat":"S","org_trans_stat":"F","resp_code":"00000000"}`
)

func hfTradeArgs(name string) []string {
	return strings.Fields("huifu " + name + " --sys-id SYSTEM --product-id PROD --merchant-no STORE")
}

func TestHuifuTradeGateway(t *testing.T) {
	_, platform := gatewayKeys(t, "HUIFU")
	for _, tc := range []struct {
		command, body, path, wantField, reply, state string
		exit                                         int
	}{
		{"v4-create --request-file -", hfV4Create, huifu.V4TradePaymentCreatePath, `"method_expand":"{`, `{"huifu_id":"STORE","req_date":"20261201","req_seq_id":"PAY","trans_stat":"P","resp_code":"00000100","pay_info":"private-token"}`, "accepted", 0},
		{hfV4QueryArgs, "", huifu.V4ScanpayQueryPath, `"req_seq_id":"PAY"`, hfV4QueryData, "succeeded", 0},
		{"v4-refund --request-file -", hfV4Refund, huifu.V4ScanpayRefundPath, `"ord_amt":"0.02"`, `{"huifu_id":"STORE","req_date":"20261202","req_seq_id":"REF","trans_stat":"P","resp_code":"00000100","ord_amt":"0.02"}`, "accepted", 0},
		{hfV4RefundQueryArgs, "", huifu.V4ScanpayRefundQueryPath, `"org_req_seq_id":"REF"`, hfV4RefundQueryData, "pending", 0},
		{hfV4RefundQueryArgs, "", huifu.V4ScanpayRefundQueryPath, `"org_req_seq_id":"REF"`, strings.Replace(hfV4RefundQueryData, `"P"`, `"F"`, 1), "failed", 3},
		{"v2-close --request-file -", hfV2Close, huifu.ScanpayClosePath, `"org_req_date":"20261201"`, hfV2CloseData, "accepted", 0},
		{"v2-close-query --request-file -", hfV2Close, huifu.V2ScanpayCloseQueryPath, `"org_req_seq_id":"PAY"`, hfV2CloseData, "closed", 0},
		{"v2-close-query --request-file -", hfV2Close, huifu.V2ScanpayCloseQueryPath, `"org_req_seq_id":"PAY"`, strings.Replace(hfV2CloseData, `"org_req_seq_id":"PAY",`, "", 1), "unknown", 4},
		{hfV4QueryArgs, "", huifu.V4ScanpayQueryPath, "", strings.Replace(hfV4QueryData, "20261201", "20261203", 1), "unknown", 4},
		{hfV4QueryArgs, "", huifu.V4ScanpayQueryPath, "", strings.Replace(hfV4QueryData, "1.23", "1.24", 1), "unknown", 4},
		{hfV4QueryArgs, "", huifu.V4ScanpayQueryPath, "", strings.Replace(hfV4QueryData, "HP", "HQ", 1), "unknown", 4},
		{hfV4RefundQueryArgs, "", huifu.V4ScanpayRefundQueryPath, "", strings.Replace(hfV4RefundQueryData, "REF", "PAY", 1), "unknown", 4},
		{hfV4RefundQueryArgs, "", huifu.V4ScanpayRefundQueryPath, "", strings.Replace(hfV4RefundQueryData, "ord_amt", "trans_amt", 1), "unknown", 4},
	} {
		t.Run(strings.Fields(tc.command)[0]+"/"+tc.state, func(t *testing.T) {
			result := online(t, hfTradeArgs(tc.command), tc.body, func(r *http.Request) *http.Response {
				var req struct {
					Data  json.RawMessage
					SysID string `json:"sys_id"`
				}
				if r.URL.String() != huifu.TestBaseURL+tc.path || json.NewDecoder(r.Body).Decode(&req) != nil || req.SysID != "SYSTEM" || !strings.Contains(string(req.Data), tc.wantField) {
					t.Fatal("wrong version, system or outgoing data")
				}
				return reply(r, `{"sys_id":"SYSTEM","product_id":"PROD","sign":"`+sign256(t, platform, tc.reply, base64.StdEncoding)+`","data":`+tc.reply+`}`)
			}, tc.exit)
			if result.Outcome != tc.state || result.Accepted != (tc.state == "accepted") {
				t.Fatal("unexpected outcome", result.Outcome)
			}
		})
	}
}

func TestHuifuTradeDryRun(t *testing.T) {
	args := hfTradeArgs("v4-create --request-file -")
	res := invoke(t, runner{}, args, hfV4Create, 0)
	if res.Action != submit || res.Reference != "PAY" || res.Amount != "1.23" || res.Confirmation == "" || res.Sent || res.Accepted {
		t.Fatal("incomplete dry run")
	}
	for _, tc := range []struct{ command, body string }{
		{"v4-create --request-file - --amount 1.22", hfV4Create},
		{"v4-create --request-file -", strings.Replace(hfV4Create, "sub_openid", "wrong", 1)},
		{"v4-create --request-file -", strings.Replace(hfV4Create, "STORE", "SYSTEM", 1)},
		{"v4-create --request-file -", strings.Replace(hfV4Create, `"goods_desc"`, `"notify_url":"http://bad.invalid","goods_desc"`, 1)},
		{"v4-create --request-file -", strings.Replace(hfV4Create, "20261201", "20261232", 1)},
		{"v4-refund --request-file -", strings.Replace(hfV4Refund, "ord_amt", "trans_amt", 1)},
		{"v2-close --request-file -", strings.Replace(hfV2Close, "PAY", "BAD ID", 1)},
		{"v4-query --request-date 20261201 --request-no PAY", ""},
		{"v4-query --request-date 20261201 --request-no PAY --amount 1.23 --transaction BAD!", ""},
		{"v4-create --operation query --request-file -", hfV4Create},
		{"v2-close-query --request-file - --confirm test", hfV2Close},
		{"request --operation query --path " + huifu.V4TradePaymentCreatePath + " --request-file -", hfV4Create},
	} {
		invoke(t, runner{}, hfTradeArgs(tc.command), tc.body, 2)
	}
	changed := strings.Replace(hfV4Create, "private-account", "another", 1)
	invoke(t, runner{}, append(args, "--live", "--confirm", res.Confirmation), changed, 2)
}

func TestHuifuSM2PaymentQuery(t *testing.T) {
	merchant, err := BsPaySdk.GenerateSm2KeyPair()
	if err != nil {
		t.Fatal(err)
	}
	platform, err := BsPaySdk.GenerateSm2KeyPair()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOPAY_HUIFU_MERCHANT_PRIVATE_KEY", merchant.PrivateKey)
	t.Setenv("GOPAY_HUIFU_PLATFORM_PUBLIC_KEY", platform.PublicKey)
	cfg := &BsPaySdk.MerchSysConfig{SignType: "SM2", Sm2MerchPrivateKey: platform.PrivateKey, Sm2HuifuPublicKey: merchant.PublicKey}
	result := online(t, hfTradeArgs(hfV4QueryArgs+" --sign-type SM2"), "", func(r *http.Request) *http.Response {
		var req struct {
			Data json.RawMessage
			Sign string
		}
		if r.Header.Get("signType") != "SM2" || json.NewDecoder(r.Body).Decode(&req) != nil {
			t.Fatal("SM2 configuration missing")
		}
		if ok, err := BsPaySdk.SignVerify(req.Sign, string(req.Data), cfg); !ok || err != nil {
			t.Fatal("invalid SM2 request")
		}
		sig, err := BsPaySdk.Sign(hfV4QueryData, cfg)
		if err != nil {
			t.Fatal(err)
		}
		return reply(r, `{"sign":"`+sig+`","data":`+hfV4QueryData+`}`)
	}, 0)
	if result.Outcome != "succeeded" {
		t.Fatal("not verified")
	}
}
