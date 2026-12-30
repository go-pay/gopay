package gopaycli

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-pay/gopay/huifu"
)

func TestHuifuQuickpayFrontpay(t *testing.T) {
	_, platform := gatewayKeys(t, "HUIFU")
	launch := filepath.Join(privateDir(t), "frontpay.json")
	body := `{"huifu_id":"STORE","req_date":"20261201","req_seq_id":"FRONT","trans_amt":"1.00","order_type":"P","notify_url":"https://merchant.invalid/pay","extend_pay_data":{"goods_desc":"图书"},"terminal_device_data":{"device_type":"4","device_ip":"192.0.2.1"},"risk_check_data":{"ip_addr":"192.0.2.1"}}`
	args := strings.Fields("huifu quickpay-frontpay --sys-id SYSTEM --product-id PROD --merchant-no STORE --amount 1.00 --request-file - --launch-file " + launch)
	result := online(t, args, body, func(req *http.Request) *http.Response {
		var envelope struct {
			Data json.RawMessage `json:"data"`
		}
		if req.URL.Path != huifu.QuickpayFrontpayPath || json.NewDecoder(req.Body).Decode(&envelope) != nil || !strings.Contains(string(envelope.Data), `"extend_pay_data"`) {
			t.Fatal("wrong Huifu frontpay request")
		}
		const data = `{"huifu_id":"STORE","req_date":"20261201","req_seq_id":"FRONT","trans_amt":"1.00","resp_code":"00000100","cashier_url":"https://merchant.invalid/pay"}`
		return reply(req, `{"sys_id":"SYSTEM","product_id":"PROD","sign":"`+sign256(t, platform, data, base64.StdEncoding)+`","data":`+data+`}`)
	}, 0)
	if result.Outcome != "accepted" || !result.LaunchSaved {
		t.Fatalf("unexpected frontpay result: %#v", result)
	}
}

func TestHuifuQuickpayFrontpayRejectsMissingExtensions(t *testing.T) {
	args := strings.Fields("huifu quickpay-frontpay --sys-id SYSTEM --product-id PROD --merchant-no STORE --amount 1.00 --request-file - --launch-file ./frontpay.json")
	invoke(t, runner{}, args, `{"huifu_id":"STORE","req_date":"20261201","req_seq_id":"FRONT","trans_amt":"1.00","order_type":"P","notify_url":"https://merchant.invalid/pay"}`, 2)
}
