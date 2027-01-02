package gopaycli

import (
	"crypto"
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/go-pay/gopay/huiju"
)

func joinReply(t *testing.T, raw, canonical string) string {
	t.Helper()
	sum := md5.Sum([]byte(canonical + "fixture-secret"))
	return strings.TrimSuffix(raw, "}") + `,"hmac":"` + hex.EncodeToString(sum[:]) + `"}`
}

func TestAggregateGateway(t *testing.T) {
	t.Setenv("GOPAY_HUIJU_API_KEY", "fixture-secret")
	for _, tc := range []struct {
		args, path, body, canonical, outcome string
		code                                 int
	}{
		{"aggregate-prepay --order-no O --amount 1.00 --product-name demo --trade-merchant-no T", "uniPay", `{"r0_Version":"2.6","r1_MerchantNo":"M","r2_OrderNo":"O","r3_Amount":1.00,"r4_Cur":"1","r6_FrpCode":"WEIXIN_NATIVE","r7_TrxNo":"X","ra_Code":"100","rc_Result":"private-token"}`, "2.6MO1.001WEIXIN_NATIVEX100private-token", "accepted", 0},
		{"aggregate-query --order-no O --amount 1.00 --transaction X --product WEIXIN_NATIVE", "queryOrder", `{"r0_Version":"2.6","r1_MerchantNo":"M","r2_OrderNo":"O","r3_Amount":1.00,"r5_TrxNo":"X","r8_FrpCode":"WEIXIN_NATIVE","ra_Status":100,"rb_Code":"100"}`, "2.6MO1.00XWEIXIN_NATIVE100100", "succeeded", 0},
		{"aggregate-query --order-no O --amount 1.00", "queryOrder", `{"r0_Version":"2.6","r1_MerchantNo":"M","r2_OrderNo":"O","r3_Amount":2.00,"r5_TrxNo":"X","ra_Status":100,"rb_Code":"100"}`, "2.6MO2.00X100100", "unknown", 4},
		{"aggregate-close --order-no O --product WEIXIN_NATIVE", "closeOrder", `{"r0_Version":"1.0","r1_MerchantNo":"M","r2_OrderNo":"O","r3_FrpCode":"WEIXIN_NATIVE","ra_Code":"100"}`, "1.0MOWEIXIN_NATIVE100", "accepted", 0},
		{"refund-submit --order-no O --refund-no R --amount 1.00 --version 2.3 --notify-url https://notify.invalid/refund", "refund", `{"r0_Version":"2.3","r1_MerchantNo":"M","r2_OrderNo":"O","r3_RefundOrderNo":"R","r4_RefundAmount":1.00,"r5_RefundTrxNo":"Y","ra_Status":"100","rb_Code":"100"}`, "2.3MOR1.00Y100100", "accepted", 0},
		{"refund-submit --order-no O --refund-no R --amount 1.00", "refund", `{"r0_Version":"2.3","r1_MerchantNo":"M","r2_OrderNo":"O","r3_RefundOrderNo":"R","r4_RefundAmount":1.00,"r5_RefundTrxNo":"Y","ra_Status":"100","rb_Code":"100"}`, "2.3MOR1.00Y100100", "accepted", 0},
		{"refund-query --refund-no R --amount 1.00 --version 2.3", "queryRefund", `{"r0_Version":"2.3","r1_MerchantNo":"M","r2_RefundOrderNo":"R","r3_RefundAmount":1.00,"r4_RefundTrxNo":"Y","ra_Status":"102","rb_Code":"100"}`, "2.3MR1.00Y102100", "pending", 0},
		{"refund-query --refund-no R --amount 1.00", "queryRefund", `{"r0_Version":"2.4","r1_MerchantNo":"M","r2_RefundOrderNo":"R","r3_RefundAmount":1.00,"r4_RefundTrxNo":"Y","ra_Status":"100","rb_Code":"100","rf_RefundDiscountAmount":"0.05"}`, "2.4MR1.00Y1001000.05", "succeeded", 0},
		{"refund-info --order-no O --amount 1.00", "queryRefundInfo", `{"r0_Version":"2.3","r1_MerchantNo":"M","r2_OrderNo":"O","r3_OrderAmount":1.00,"r5_RemainOrderAmount":"1.00","r7_RefundInfo":"[]","rb_Code":"100"}`, "2.3MO1.001.00[]100", "observed", 0},
		{"refund-info --order-no O --amount 1.00 --version none", "queryRefundInfo", `{"r1_MerchantNo":"M","r2_OrderNo":"O","r3_OrderAmount":1.00,"r5_RemainOrderAmount":"1.00","r7_RefundInfo":"[]","rb_Code":"100"}`, "MO1.001.00[]100", "observed", 0},
	} {
		t.Run(tc.args, func(t *testing.T) {
			args := strings.Fields("huiju " + tc.args + " --merchant-no M")
			path := filepath.Join(privateDir(t), "qr.json")
			if tc.path == "uniPay" {
				args = append(args, "--launch-file", path)
			}
			res := online(t, args, "", func(r *http.Request) *http.Response {
				if r.URL.String() != "https://trade.joinpay.com/tradeRt/"+tc.path || r.ParseForm() != nil || r.PostForm.Get("p1_MerchantNo") != "M" || r.PostForm.Get("hmac") == "" {
					t.Fatal("invalid aggregate call")
				}
				if tc.path == "queryRefundInfo" && (r.PostForm.Get("p0_Version") == "") != strings.Contains(tc.args, "none") {
					t.Fatal("implicit version switch")
				}
				return reply(r, joinReply(t, tc.body, tc.canonical))
			}, tc.code)
			if res.Outcome != tc.outcome {
				t.Fatal(res.Outcome)
			}
			if tc.path == "uniPay" {
				b, err := os.ReadFile(path)
				if err != nil || !res.LaunchSaved || !strings.Contains(string(b), "private-token") {
					t.Fatal("missing QR code")
				}
			}
			if tc.path == "queryRefundInfo" && (res.RecordCount == nil || *res.RecordCount != 0 || res.Accepted || res.Remaining != "1.00") {
				t.Error("wrong refund summary")
			}
		})
	}
}

func TestAggregateNotifications(t *testing.T) {
	t.Setenv("GOPAY_HUIJU_API_KEY", "fixture-secret")
	for _, tc := range []struct{ cmd, body, signature string }{
		{"aggregate-notify", `{"r0_Version":"2.6","r1_MerchantNo":"M","r2_OrderNo":"O","r3_Amount":1.00,"r4_Cur":"1","r6_Status":"100","r7_TrxNo":"X"}`, "2.6MO1.001100X"},
		{"refund-notify --refund-no R --version 2.3", `{"r0_Version":"2.3","r1_MerchantNo":"M","r2_OrderNo":"O","r3_RefundOrderNo":"R","r4_RefundAmount":1.00,"r5_RefundTrxNo":"Y","ra_Status":"100","rb_Code":"100"}`, "2.3MOR1.00Y100100"},
		{"refund-notify --refund-no R", `{"r0_Version":"2.4","r1_MerchantNo":"M","r2_OrderNo":"O","r3_RefundOrderNo":"R","r4_RefundAmount":1.00,"r5_RefundTrxNo":"Y","ra_Status":"100","rb_Code":"100"}`, "2.4MOR1.00Y100100"},
	} {
		args := strings.Fields("huiju " + tc.cmd + " --order-no O --merchant-no M --amount 1.00 --request-file -")
		wire := joinReply(t, tc.body, tc.signature)
		res := invoke(t, runner{}, args, wire, 0)
		if res.Sent || res.Outcome != "succeeded" {
			t.Fatal("wrong verification state")
		}
		invoke(t, runner{}, args, strings.Replace(wire, "1.00", "2.00", 1), 4)
	}
}

func joinEnvelope(t *testing.T, key *rsa.PrivateKey, data string, sync bool, sec string) string {
	t.Helper()
	var m = map[string]string{"mch_no": "M", "sign_type": "2", "biz_code": "JS000000", "biz_msg": "ok", "rand_str": strings.Repeat("r", 32), "data": data}
	if sync {
		m["resp_code"] = "SUCCESS"
	}
	var pairs []string
	for k, v := range m {
		pairs = append(pairs, k+"="+v)
	}
	slices.Sort(pairs)
	digest := md5.Sum([]byte(strings.Join(pairs, "&")))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.MD5, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	m["sign"] = base64.StdEncoding.EncodeToString(sig)
	if sec != "" {
		m["sec_key"] = sec
	}
	return asJSON(t, m)
}

func TestRemitCommands(t *testing.T) {
	merchant, platform := gatewayKeys(t, "HUIJU")
	session := rand.Text()[:16]
	enc, err := huiju.RsaEncryptPKCS1(session, &merchant.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	account, err := huiju.AesECBEncrypt("private-account", session)
	if err != nil {
		t.Fatal(err)
	}
	name, err := huiju.AesECBEncrypt("private-name", session)
	if err != nil {
		t.Fatal(err)
	}
	data := asJSON(t, map[string]string{"merchant_order_no": "O", "platform_serial_no": "T", "status": "205", "paid_amount": "1.00", "fee": "0.00", "complete_time": "2026-10-11 12:13:14", "receiver_account_no": account, "receiver_name": name})
	for _, cmd := range []string{"remit-submit", "remit-query", "remit-notify"} {
		args := remitArgs()
		args[1] = cmd
		if cmd == "remit-notify" {
			file := filepath.Join(privateDir(t), "notify")
			if err := os.WriteFile(file, []byte(joinEnvelope(t, platform, data, false, enc)), 0600); err != nil {
				t.Fatal(err)
			}
			args = append(args, "--notify-file", file)
			res := invoke(t, runner{}, args, remitBody, 0)
			if res.Outcome != "succeeded" || res.Sent {
				t.Fatal("wrong remit callback")
			}
			invoke(t, runner{}, args, strings.Replace(remitBody, "private-name", "other", 1), 4)
			continue
		}
		res := online(t, args, remitBody, func(r *http.Request) *http.Response {
			var env map[string]string
			if r.URL.Path != "/remit" || json.NewDecoder(r.Body).Decode(&env) != nil || strings.Contains(env["data"], "private-") {
				t.Fatal("plaintext remit or wrong gateway")
			}
			if cmd == "remit-submit" {
				if env["method"] != "pay.singlePay" || env["sec_key"] == "" {
					t.Fatal("invalid submit")
				}
				return reply(r, joinEnvelope(t, platform, `{"merchant_order_no":"O","status":"201"}`, true, ""))
			}
			if env["method"] != "pay.singlePayQuery" || env["data"] != `{"merchant_order_no":"O"}` {
				t.Fatal("query sent receiver")
			}
			return reply(r, joinEnvelope(t, platform, data, true, enc))
		}, 0)
		if res.Accepted != (cmd == "remit-submit") || res.Amount != "1.00" {
			t.Fatal("wrong remit outcome")
		}
	}
}

func TestRemitProductAndExplicitRejections(t *testing.T) {
	_, platform := gatewayKeys(t, "HUIJU")
	base := remitArgs()
	invoke(t, runner{}, append(base, "--product", huiju.ProductCodeComposeOrder), remitBody, 2)
	invoke(t, runner{}, append(base, "--first-product", huiju.ProductCodeDailyOrder), remitBody, 2)
	args := append(base, "--product", huiju.ProductCodeComposeOrder, "--first-product", huiju.ProductCodeMatEndowmentOrder)
	for _, status := range []string{"204", "214"} {
		if status == "214" {
			args[1] = "remit-query"
		}
		res := online(t, args, remitBody, func(r *http.Request) *http.Response {
			var env, data map[string]string
			if json.NewDecoder(r.Body).Decode(&env) != nil || json.Unmarshal([]byte(env["data"]), &data) != nil {
				t.Fatal("invalid outgoing data")
			}
			if status == "204" && (data["product_code"] != huiju.ProductCodeComposeOrder || data["first_product_code"] != huiju.ProductCodeMatEndowmentOrder || data["is_checked"] != "201") {
				t.Error("lost payment product or review requirement")
			}
			if status == "214" && len(data) != 1 {
				t.Error("unnecessary fields sent on query")
			}
			return reply(r, joinEnvelope(t, platform, `{"merchant_order_no":"O","status":"`+status+`"}`, true, ""))
		}, 3)
		if res.Outcome != "rejected" || res.Accepted || res.Unknown {
			t.Error("unexpected remit classification")
		}
	}
}

func TestLegacyCloseCommand(t *testing.T) {
	t.Setenv("GOPAY_HUIJU_API_KEY", "fixture-secret")
	args := strings.Fields("huiju legacy-close --merchant-no M --order-no O --product ALIPAY_NATIVE --transaction T")
	for _, tc := range []struct {
		code string
		exit int
	}{{"100", 0}, {"101", 4}, {"10083003", 4}} {
		res := online(t, args, "", func(r *http.Request) *http.Response {
			if r.URL.String() != "https://www.joinpay.com/trade/closeOrder.action" || r.ParseForm() != nil || r.PostForm.Has("p0_Version") || r.PostForm.Get("p4_TrxNo") != "T" {
				t.Fatal("mixed closing protocols")
			}
			return reply(r, joinReply(t, `{"r1_MerchantNo":"M","ra_Status":"100","rb_Code":"`+tc.code+`"}`, "M100"+tc.code))
		}, tc.exit)
		if res.Accepted != (tc.exit == 0) || res.Outcome == "closed" {
			t.Fatal("unverified closure")
		}
	}
	args[7] = "WEIXIN_APP3"
	invoke(t, runner{}, args, "", 2)
}

func TestNoFallbackAcrossCloseVersions(t *testing.T) {
	t.Setenv("GOPAY_HUIJU_API_KEY", "fixture-secret")
	calls := 0
	r := runner{stateDir: privateDir(t), transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		calls++
		return reply(req, "unverified"), nil
	})}
	for i, name := range []string{"legacy-close", "aggregate-close"} {
		args := strings.Fields("huiju " + name + " --merchant-no M --order-no O --product WEIXIN_NATIVE")
		p := invoke(t, r, args, "", 0)
		live := append(args, "--live", "--confirm", p.Confirmation)
		result := invoke(t, r, live, "", 4+i)
		if result.Sent != (i == 0) {
			t.Fatal("cross-product replay")
		}
	}
	if calls != 1 {
		t.Fatal("unexpected close retry")
	}
}
