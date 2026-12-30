package gopaycli

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-pay/gopay/huiju"
)

const agreementBody = `{"payer_name":"private-name","id_type":"1","id_no":"private-account","bank_card_type":"1","bank_code":"CMBC"}`
const agreementDetail = `{"mch_order_no":"A","jp_order_no":"JP","op_type":"01","status":"02","create_time":"2026-12-01 10:11:12","sign_no":"private-token"}`

func TestAgreementGatewayLaunch(t *testing.T) {
	_, p := gatewayKeys(t, "HUIJU")
	for _, tc := range []struct{ model, data, field string }{
		{"POST", `{"mch_order_no":"A","jp_order_no":"JP","post_params":{"url":"https://private-url.invalid","epccGwMsg":"private-token"}}`, "epccGwMsg"},
		{"REDIRECT", `{"mch_order_no":"A","jp_order_no":"JP","redirect_url":"https://private-url.invalid/start"}`, "redirect_url"},
	} {
		path := filepath.Join(privateDir(t), "launch.json")
		args := append(strings.Fields("huiju agreement-gw-sign --merchant-no M --order-no A --return-url https://shop.invalid/return --request-file -"), "--model", tc.model, "--launch-file", path)
		res := online(t, args, agreementBody, func(r *http.Request) *http.Response {
			var env map[string]string
			if r.URL.Path != "/fastpay" || json.NewDecoder(r.Body).Decode(&env) != nil || env["method"] != "fastPay.agreement.gwSign" || strings.Contains(env["data"], "private-") {
				t.Fatal("sensitive agreement data on wire")
			}
			return reply(r, joinEnvelope(t, p, tc.data, true, ""))
		}, 0)
		raw, err := os.ReadFile(path)
		if err != nil || !res.LaunchSaved || !res.Accepted || res.Transaction != "JP" || !strings.Contains(string(raw), tc.field) || strings.Contains(string(raw), "private-account") {
			t.Error("wrong gateway output")
		}
	}
}

func TestAgreementLookupAndUnbind(t *testing.T) {
	_, p := gatewayKeys(t, "HUIJU")
	qa := strings.Fields("huiju agreement-query --merchant-no M --order-no A --transaction JP --operation sign")
	path := filepath.Join(privateDir(t), "agreement.json")
	res := online(t, append(qa, "--receipt-file", path), "", func(r *http.Request) *http.Response {
		var env map[string]string
		if json.NewDecoder(r.Body).Decode(&env) != nil || env["method"] != huiju.MethodAgreementQrySign || env["data"] != `{"mch_order_no":"A"}` {
			t.Error("wrong agreement query")
		}
		return reply(r, joinEnvelope(t, p, agreementDetail, true, ""))
	}, 0)
	raw, err := os.ReadFile(path)
	if err != nil || !res.ReceiptSaved || res.Outcome != "succeeded" || !strings.Contains(string(raw), "private-token") {
		t.Fatal("no private credential")
	}
	ua := append(strings.Fields("huiju agreement-unsign --merchant-no M --order-no UNSIGN --request-time"), joinWhen, "--request-file", path)
	res = online(t, ua, "", func(r *http.Request) *http.Response {
		var env, fields map[string]string
		if json.NewDecoder(r.Body).Decode(&env) != nil || env["method"] != huiju.MethodAgreementUnSign || strings.Contains(env["data"], "private-token") || json.Unmarshal([]byte(env["data"]), &fields) != nil || fields["mch_order_no"] != "UNSIGN" {
			t.Fatal("invalid unbind instruction")
		}
		key, e1 := huiju.RsaDecryptPKCS1(env["sec_key"], p)
		sign, e2 := huiju.AesECBDecrypt(fields["sign_no"], key)
		if e1 != nil || e2 != nil || sign != "private-token" || len(fields) != 3 {
			t.Fatal("wrong credential")
		}
		return reply(r, joinEnvelope(t, p, `{"mch_order_no":"UNSIGN","jp_order_no":"UNSIGNJP","order_status":"P1000"}`, true, ""))
	}, 0)
	if res.Outcome != "accepted" || res.Transaction != "UNSIGNJP" {
		t.Fatal("unbind completion inferred")
	}
	ua[3] = "OTHER"
	invoke(t, runner{}, ua, "", 2)
	qa[len(qa)-1] = "unsign"
	invoke(t, runner{}, append(qa, "--receipt-file", filepath.Join(privateDir(t), "unused")), "", 2)
	wrong := online(t, qa, "", func(r *http.Request) *http.Response { return reply(r, joinEnvelope(t, p, agreementDetail, true, "")) }, 4)
	if !wrong.Unknown {
		t.Fatal("wrong operation accepted")
	}
	data := strings.Replace(agreementDetail, `"op_type":"01"`, `"op_type":"02"`, 1)
	result := online(t, qa, "", func(r *http.Request) *http.Response { return reply(r, joinEnvelope(t, p, data, true, "")) }, 0)
	if result.ReceiptSaved || result.Outcome != "succeeded" {
		t.Error("unexpected unbind result")
	}
}

func TestAgreementNotificationCLI(t *testing.T) {
	_, p := gatewayKeys(t, "HUIJU")
	data := strings.Replace(agreementDetail, `"op_type":"01",`, "", 1)
	wire := joinEnvelope(t, p, data, false, "")
	args := strings.Fields("huiju agreement-notify --merchant-no M --order-no A --request-file - --transaction JP")
	res := invoke(t, runner{}, args, wire, 0)
	if res.Sent || res.ReceiptSaved || res.Transaction != "JP" || res.Outcome != "succeeded" {
		t.Fatal("wrong agreement notice")
	}
	args[len(args)-1] = "OTHER"
	invoke(t, runner{}, args, wire, 4)
	invoke(t, runner{}, args[:len(args)-2], wire, 2)
	invoke(t, runner{}, strings.Fields("huiju agreement-query --merchant-no M --order-no A --operation OTHER"), "", 2)
}
