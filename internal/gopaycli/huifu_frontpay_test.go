package gopaycli

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-pay/gopay/huifu"
)

func TestHuifuQuickpayFrontpay(t *testing.T) {
	_, platform := gatewayKeys(t, "HUIFU")
	launch := filepath.Join(privateDir(t), "frontpay.json")
	body := `{"huifu_id":"STORE","req_date":"20261201","req_seq_id":"FRONT","trans_amt":"1.00","order_type":"P","request_type":"M","time_expire":"20261202120000","notify_url":"https://merchant.invalid/pay","extend_pay_data":{"goods_short_name":"图书","biz_tp":"100001","gw_chnnl_tp":"02"},"terminal_device_data":{"device_type":"1","device_ip":"192.0.2.1"},"risk_check_data":{"ip_addr":"192.0.2.1"}}`
	args := strings.Fields("huifu quickpay-frontpay --sys-id SYSTEM --product-id PROD --merchant-no STORE --amount 1.00 --request-file - --launch-file " + launch)
	result := online(t, args, body, func(req *http.Request) *http.Response {
		var envelope struct {
			Data map[string]string `json:"data"`
		}
		if req.URL.Path != huifu.QuickpayFrontpayPath || json.NewDecoder(req.Body).Decode(&envelope) != nil ||
			envelope.Data["extend_pay_data"] != `{"goods_short_name":"图书","biz_tp":"100001","gw_chnnl_tp":"02"}` ||
			envelope.Data["risk_check_data"] != `{"ip_addr":"192.0.2.1"}` || envelope.Data["terminal_device_data"] != `{"device_type":"1","device_ip":"192.0.2.1"}` ||
			envelope.Data["time_expire"] != "20261202120000" || envelope.Data["request_type"] != "M" {
			t.Fatal("wrong Huifu frontpay request")
		}
		const data = `{"huifu_id":"STORE","req_date":"20261201","req_seq_id":"FRONT","trans_amt":"1.00","resp_code":"00000100","hf_seq_id":"HF","form_url":"https://pay.invalid/form","cashier_url":"https://unexpected.invalid/pay"}`
		return reply(req, `{"sys_id":"SYSTEM","product_id":"PROD","sign":"`+sign256(t, platform, data, base64.StdEncoding)+`","data":`+data+`}`)
	}, 0)
	if result.Outcome != "accepted" || !result.LaunchSaved {
		t.Fatalf("unexpected frontpay result: %#v", result)
	}
	launchData, err := os.ReadFile(launch)
	if err != nil || strings.TrimSpace(string(launchData)) != `{"form_url":"https://pay.invalid/form"}` {
		t.Fatal("wrong launch data")
	}
	routed := append([]string{"huifu", "request", "--operation", "submit", "--path", huifu.QuickpayFrontpayPath}, args[2:]...)
	routed[len(routed)-1] = filepath.Join(privateDir(t), "routed.json")
	if p := invoke(t, runner{}, routed, body, 0); p.Reference != "FRONT" || p.Confirmation == "" || p.Amount != "1.00" {
		t.Fatal("routed plan differs")
	}
	invoke(t, runner{}, routed, strings.Replace(body, "100001", "123451", 1), 2)
	// 同步返回其他产品的跳转字段不能启动付款，原号只允许查询。
	res := online(t, routed, body, func(req *http.Request) *http.Response {
		const data = `{"huifu_id":"STORE","req_date":"20261201","req_seq_id":"FRONT","resp_code":"00000000","hf_seq_id":"HF","cashier_url":"https://merchant.invalid/pay"}`
		return reply(req, `{"sign":"`+sign256(t, platform, data, base64.StdEncoding)+`","data":`+data+`}`)
	}, 4)
	if res.LaunchSaved || res.Accepted || !res.Unknown {
		t.Fatal("using an unrelated launch field")
	}
}

func TestHuifuQuickpayFrontpayRejectsMissingExtensions(t *testing.T) {
	args := strings.Fields("huifu quickpay-frontpay --sys-id SYSTEM --product-id PROD --merchant-no STORE --amount 1.00 --request-file - --launch-file ./frontpay.json")
	invoke(t, runner{}, args, `{"huifu_id":"STORE","req_date":"20261201","req_seq_id":"FRONT","trans_amt":"1.00","order_type":"P","notify_url":"https://merchant.invalid/pay"}`, 2)
}
