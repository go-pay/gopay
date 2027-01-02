package gopaycli

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/go-pay/gopay/huifu"
)

func TestHuifuWithholdPayCommand(t *testing.T) {
	_, platform := gatewayKeys(t, "HUIFU")
	body := `{"huifu_id":"STORE","req_date":"20261201","req_seq_id":"PAY01","user_huifu_id":"USER","card_bind_id":"TOKEN","trans_amt":"1.00","goods_desc":"图书","withhold_type":"D0","notify_url":"https://merchant.invalid/pay","extend_pay_data":{"goods_desc":"图书"},"risk_check_data":{"ip_addr":"192.0.2.1"},"terminal_device_data":{"device_type":"4","device_ip":"192.0.2.1"}}`
	args := strings.Fields("huifu withhold-pay --sys-id SYSTEM --product-id PROD --merchant-no STORE --amount 1.00 --request-file -")
	result := online(t, args, body, func(req *http.Request) *http.Response {
		var envelope struct {
			Data json.RawMessage `json:"data"`
		}
		if req.URL.Path != huifu.WithholdPayPath || json.NewDecoder(req.Body).Decode(&envelope) != nil || !strings.Contains(string(envelope.Data), `"card_bind_id":"TOKEN"`) {
			t.Fatal("wrong withholding payment request")
		}
		const data = `{"huifu_id":"STORE","req_date":"20261201","req_seq_id":"PAY01","trans_amt":"1.00","hf_seq_id":"HF01","resp_code":"00000100"}`
		return reply(req, `{"sys_id":"SYSTEM","product_id":"PROD","sign":"`+sign256(t, platform, data, base64.StdEncoding)+`","data":`+data+`}`)
	}, 0)
	if result.Outcome != "accepted" || result.Transaction != "HF01" {
		t.Fatalf("unexpected withholding payment result: %#v", result)
	}
}
