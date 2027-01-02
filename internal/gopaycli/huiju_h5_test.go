package gopaycli

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestAlipayH5FormIssue(t *testing.T) {
	t.Setenv("GOPAY_HUIJU_API_KEY", "fixture-secret")
	dir := privateDir(t)
	file := filepath.Join(dir, "pay.json")
	args := append(strings.Fields("huiju alipay-h5-form --merchant-no M --order-no O --amount 1.00 --trade-merchant-no T --product-name demo --request-file -"), "--launch-file", file)
	const special = `{ "user_ip":"192.0.2.10" }`
	const dj = `{ "remark":"支付", "headline":"测试" }`
	const data = `{"qj_DJPlan":` + dj + `,"qn_SpecialInfo":` + special + `,"p7_Mp":"private-token"}`
	run := runner{stateDir: privateDir(t), transport: roundTrip(func(*http.Request) (*http.Response, error) { t.Fatal("signed form was sent"); return nil, nil })}
	plan := invoke(t, run, args, data, 0)
	if plan.Action != issue || plan.Product != "ALIPAY_H5" || plan.Confirmation == "" || plan.Sent || plan.Accepted || plan.LaunchSaved {
		t.Fatal("wrong issue plan")
	}
	if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("dry run wrote artifact")
	}
	invoke(t, run, append(slices.Clone(args), "--live", "--confirm", plan.Confirmation), data, 2)
	issueArgs := append(slices.Clone(args), "--issue", "--confirm", plan.Confirmation)
	invoke(t, run, issueArgs, strings.Replace(data, "192.0.2.10", "192.0.2.11", 1), 2)
	result := invoke(t, run, issueArgs, data, 0)
	if !result.LaunchSaved || result.Live || result.Sent || result.Accepted || result.Mode != "issue" || result.Outcome != "issued" {
		t.Fatal("issue promoted to dispatch")
	}
	var form struct {
		GatewayURL string
		Params     map[string]string
	}
	raw, err := os.ReadFile(file)
	want := md5.Sum([]byte("2.6MO1.001demoprivate-tokenALIPAY_H5MODEL2T" + dj + special + "fixture-secret"))
	if err != nil || json.Unmarshal(raw, &form) != nil || form.GatewayURL != "https://trade.joinpay.com/tradeRt/uniPay" ||
		form.Params["q9_TransactionModel"] != "MODEL2" || form.Params["q1_FrpCode"] != "ALIPAY_H5" || form.Params["qn_SpecialInfo"] != special || form.Params["qj_DJPlan"] != dj ||
		!strings.EqualFold(form.Params["hmac"], hex.EncodeToString(want[:])) {
		t.Fatal("form signature or object text changed")
	}
	next := slices.Clone(args)
	next[len(next)-1] = filepath.Join(dir, "new.json")
	p := invoke(t, run, next, data, 0)
	invoke(t, run, append(next, "--issue", "--confirm", p.Confirmation), data, 5)
	payment := aggregateArgs()
	p = invoke(t, run, payment, "", 0)
	blocked := invoke(t, run, append(payment, "--live", "--confirm", p.Confirmation), "", 5)
	if blocked.Sent {
		t.Error("issued order submitted on a different route")
	}
}

func TestAggregateProductInput(t *testing.T) {
	args := append(aggregateArgs(), "--request-file", "-", "--product")
	for _, tc := range []struct {
		product, extra string
		exit           int
	}{
		{"UNIONPAY_WXMP", `{"q7_AppId":"APP","p8_ReturnUrl":"pages/order/result","qn_SpecialInfo":{"scene_info":"03"}}`, 0},
		{"UNIONPAY_WXMP", `{"q7_AppId":"APP","p8_ReturnUrl":"../secret"}`, 2},
		{"WEIXIN_NATIVE", `{"q4_IsShowPic":"1","qn_SpecialInfo":{"is_invoice":false}}`, 0},
		{"ALIPAY_H5", `{"q9_TransactionModel":"MODEL2"}`, 2},
		{"ALIPAY_H5", `{"q9_TransactionModel":"MODEL1"}`, 0},
		{"ALIPAY_H5", `{"q9_TransactionModel":"MODEL3"}`, 0},
		{"WEIXIN_NATIVE", `{"qj_DJPlan":{"headline":"1","Headline":"2"}}`, 2},
		{"WEIXIN_NATIVE", `{"qn_SpecialInfo":{"is_invoice":true}}`, 2},
		{"WEIXIN_NATIVE", `{"p7_Mp":{"extra":"bad"}}`, 2},
		{"OTHER", `{"p7_Mp":"test"}`, 2},
	} {
		invoke(t, runner{}, append(slices.Clone(args), tc.product), tc.extra, tc.exit)
	}
}
