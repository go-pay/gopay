package gopaycli

import (
	"encoding/base64"
	"net/http"
	"strings"
	"testing"
)

func TestYeePayYJZFCommands(t *testing.T) {
	_, platform := gatewayKeys(t, "YEEPAY")
	for _, tc := range []struct {
		name string
		body string
		path string
		data string
		want string
	}{
		{"yjzf-firstpay", `{"token":"TOKEN","version":"1.0","userIp":"192.0.2.1","userNo":"USER","userType":"PERSON","cardNo":"CARD","owner":"NAME","idNo":"ID","phoneNo":"13800000000"}`, "/rest/v1.0/frontcashier/yjzf/firstpayrequest", `{"code":"CAS00000","recordId":"REC01"}`, ""},
		{"yjzf-bindpay", `{"token":"TOKEN","version":"1.0","userIp":"192.0.2.1","userNo":"USER","userType":"PERSON","bindId":"BIND"}`, "/rest/v1.0/frontcashier/yjzf/bindpayrequest", `{"code":"CAS00000","recordId":"REC02"}`, ""},
		{"yjzf-sendsms", `{"token":"TOKEN","version":"1.0","recordId":"REC03"}`, "/rest/v1.0/frontcashier/yjzf/sendsms", `{"code":"CAS00000","recordId":"REC03"}`, "recordId=REC03"},
		{"yjzf-confirm", `{"token":"TOKEN","version":"1.0","recordId":"REC04","verifyCode":"123456"}`, "/rest/v1.0/frontcashier/yjzf/paymentconfirm", `{"code":"CAS00000","recordId":"REC04"}`, "recordId=REC04"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := strings.Fields("yeepay " + tc.name + " --merchant-no M --parent-merchant-no P --app-key APP --request-no " + strings.TrimPrefix(strings.TrimPrefix(tc.want, "recordId="), "") + " --request-file -")
			if tc.want == "" {
				args = strings.Fields("yeepay " + tc.name + " --merchant-no M --parent-merchant-no P --app-key APP --request-no REQ01 --request-file -")
			}
			res := online(t, args, tc.body, func(req *http.Request) *http.Response {
				if req.URL.Path != "/yop-center"+tc.path {
					t.Fatal("wrong YJZF path", req.URL.Path)
				}
				if err := req.ParseForm(); err != nil || tc.want != "" && req.PostForm.Get("recordId") != strings.TrimPrefix(tc.want, "recordId=") {
					t.Fatal("wrong YJZF record binding")
				}
				wire := `{"state":"SUCCESS","result":` + tc.data + `}`
				response := reply(req, wire)
				response.Header.Set("X-Yop-Sign", sign256(t, platform, wire, base64.RawURLEncoding))
				return response
			}, 0)
			if res.Outcome != "accepted" || res.ReturnCode != "CAS00000" {
				t.Fatalf("unexpected YJZF result: %#v", res)
			}
		})
	}
}

func TestYeePayYJZFRejectsMismatchedRecordAndInvalidInput(t *testing.T) {
	args := strings.Fields("yeepay yjzf-sendsms --merchant-no M --parent-merchant-no P --app-key APP --request-no REC01 --request-file -")
	invoke(t, runner{}, args, `{"token":"TOKEN","version":"1.0","recordId":"OTHER"}`, 2)
	invoke(t, runner{}, args, `{"token":"TOKEN","version":"1.0","recordId":"REC01","unexpected":"x"}`, 2)
}
