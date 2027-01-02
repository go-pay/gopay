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

func TestHuifuQuickbuckleCommands(t *testing.T) {
	_, platform := gatewayKeys(t, "HUIFU")
	for _, tc := range []struct {
		name string
		args string
		body string
		path string
		data string
	}{
		{"card-bind", "card-bind --request-file -", `{"huifu_id":"STORE","req_date":"20261201","req_seq_id":"BIND","out_cust_id":"USER","card_no":"CARD","card_name":"NAME","cert_no":"CERT","cert_validity_type":"1","cert_begin_date":"20200101","mobile_no":"13800000000"}`, huifu.QuickbuckleApplyPath, `{"huifu_id":"STORE","req_date":"20261201","req_seq_id":"BIND","hf_seq_id":"HB","resp_code":"00000000"}`},
		{"card-confirm", "card-confirm --request-file -", `{"huifu_id":"STORE","req_date":"20261201","req_seq_id":"CONFIRM","org_req_seq_id":"BIND","org_req_date":"20261201","verify_code":"123456"}`, huifu.QuickbuckleConfirmPath, `{"huifu_id":"STORE","req_date":"20261201","req_seq_id":"CONFIRM","hf_seq_id":"HC","resp_code":"00000000"}`},
		{"card-query", "card-query --request-file -", `{"huifu_id":"STORE","req_date":"20261201","req_seq_id":"QUERY","out_cust_id":"USER"}`, huifu.QuickbuckleQueryPath, `{"huifu_id":"STORE","req_date":"20261201","req_seq_id":"QUERY","token_no":"TOKEN","resp_code":"00000000"}`},
		{"card-unbind", "card-unbind --request-file -", `{"huifu_id":"STORE","req_date":"20261201","req_seq_id":"UNBIND","out_cust_id":"USER","token_no":"TOKEN"}`, huifu.QuickbuckleUnbindPath, `{"huifu_id":"STORE","req_date":"20261201","req_seq_id":"UNBIND","resp_code":"00000000"}`},
		{"withhold-bind", "withhold-bind --request-file -", `{"huifu_id":"STORE","req_date":"20261201","req_seq_id":"WITHHOLD","return_url":"https://merchant.invalid/return","out_cust_id":"USER","order_id":"ORDER","order_date":"20261201","card_id":"CARD","card_name":"NAME","cert_type":"01","cert_id":"CERT","card_mp":"13800000000","cert_validity_type":"1","cert_begin_date":"20200101","dc_type":"D"}`, huifu.WithholdApplyPath, `{"huifu_id":"STORE","req_date":"20261201","req_seq_id":"WITHHOLD","hf_seq_id":"HW","resp_code":"00000000"}`},
		{"withhold-page", "withhold-page --request-file -", `{"huifu_id":"STORE","req_date":"20261201","req_seq_id":"PAGE","order_id":"ORDER","order_date":"20261201"}`, huifu.WithholdPageGetPath, `{"huifu_id":"STORE","req_date":"20261201","req_seq_id":"PAGE","bind_url":"https://merchant.invalid/bind","resp_code":"00000000"}`},
		{"withhold-query", "withhold-query --request-file -", `{"huifu_id":"STORE","req_date":"20261201","req_seq_id":"WQUERY","out_cust_id":"USER","order_id":"ORDER","order_date":"20261201"}`, huifu.WithholdQueryPath, `{"huifu_id":"STORE","req_date":"20261201","req_seq_id":"WQUERY","bind_stat":"S","resp_code":"00000000"}`},
		{"bind-cardinfo-query", "bind-cardinfo-query --request-file -", `{"huifu_id":"STORE","req_date":"20261201","req_seq_id":"INFO","product_id":"PRODUCT","card_name":"NAME","cert_type":"01","cert_no":"CERT","card_mobile":"13800000000","notify_url":"https://merchant.invalid/card"}`, huifu.BindCardinfoQueryPath, `{"huifu_id":"STORE","req_date":"20261201","req_seq_id":"INFO","card_no":"CARD","resp_code":"00000000"}`},
		{"bank-query", "bank-query --request-file -", `{"huifu_id":"STORE","req_date":"20261201","req_seq_id":"BANK","biz_type":"QUICK_PAY","dc_type":"D"}`, huifu.BankQueryPath, `{"huifu_id":"STORE","req_date":"20261201","req_seq_id":"BANK","resp_code":"00000000","bank_list":"[]"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := strings.Fields("huifu " + tc.args + " --sys-id SYSTEM --product-id PROD --merchant-no STORE")
			var launch string
			if tc.name == "withhold-page" {
				launch = filepath.Join(privateDir(t), "launch.json")
				args = append(args, "--launch-file", launch)
			}
			res := online(t, args, tc.body, func(req *http.Request) *http.Response {
				var envelope struct {
					Data  json.RawMessage `json:"data"`
					SysID string          `json:"sys_id"`
				}
				if req.URL.String() != huifu.TestBaseURL+tc.path || json.NewDecoder(req.Body).Decode(&envelope) != nil || envelope.SysID != "SYSTEM" {
					t.Fatal("wrong Huifu quickbuckle route")
				}
				for _, key := range []string{`"huifu_id":"STORE"`, `"req_date":"20261201"`} {
					if !strings.Contains(string(envelope.Data), key) {
						t.Fatal("missing signed identity field")
					}
				}
				raw := tc.data
				return reply(req, `{"sys_id":"SYSTEM","product_id":"PROD","sign":"`+sign256(t, platform, raw, base64.StdEncoding)+`","data":`+raw+`}`)
			}, 0)
			if res.Outcome != "accepted" && tc.name != "card-query" && tc.name != "withhold-query" && tc.name != "bind-cardinfo-query" && tc.name != "bank-query" {
				t.Fatalf("unexpected submit outcome %q", res.Outcome)
			}
			if tc.name == "card-query" || tc.name == "withhold-query" || tc.name == "bind-cardinfo-query" || tc.name == "bank-query" {
				if res.Outcome != "observed" {
					t.Fatalf("unexpected query outcome %q", res.Outcome)
				}
			}
			if tc.name == "withhold-page" {
				if !res.LaunchSaved {
					t.Fatal("page material was not saved")
				}
				if _, err := os.Stat(launch); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestHuifuQuickbuckleRejectsUnknownAndNegativeResponse(t *testing.T) {
	args := strings.Fields("huifu card-query --sys-id SYSTEM --product-id PROD --merchant-no STORE --request-file -")
	body := `{"huifu_id":"STORE","req_date":"20261201","req_seq_id":"QUERY","out_cust_id":"USER","unexpected":"private"}`
	invoke(t, runner{}, args, body, 2)

	_, platform := gatewayKeys(t, "HUIFU")
	negative := online(t, args, strings.Replace(body, `,"unexpected":"private"`, "", 1), func(req *http.Request) *http.Response {
		const data = `{"huifu_id":"STORE","req_date":"20261201","req_seq_id":"QUERY","resp_code":"23000000"}`
		return reply(req, `{"sys_id":"SYSTEM","product_id":"PROD","sign":"`+sign256(t, platform, data, base64.StdEncoding)+`","data":`+data+`}`)
	}, 0)
	if negative.Outcome != "observed" || negative.ReturnCode != "23000000" {
		t.Fatalf("negative signed query was not retained as observation: %#v", negative)
	}
}
