package gopaycli

import (
	"crypto/rsa"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/go-pay/gopay/huiju"
)

func challengeBody(t *testing.T, p *rsa.PrivateKey, code, data string) string {
	t.Helper()
	fields := map[string]string{"mch_no": "M", "sign_type": "2", "resp_code": code, "biz_code": huiju.FaceRequiredCode, "biz_msg": "private-name", "rand_str": strings.Repeat("a", 32), "data": data}
	sig, err := huiju.RsaSignMD5(huiju.FastpaySignString(fields), p)
	if err != nil {
		t.Fatal(err)
	}
	fields["sign"] = sig
	return asJSON(t, fields)
}

func TestSignedFaceContinuation(t *testing.T) {
	_, p := gatewayKeys(t, "HUIJU")
	dir := privateDir(t)
	face := filepath.Join(dir, "face.json")
	if err := os.WriteFile(face, []byte(`{"mch_no":"M","mch_order_no":"FACE","face_trx_no":"TX"}`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, scenario := range []string{"signed", "unknown", "timeout", "missing-order", "invalid-signature", "wrong-order"} {
		t.Run(scenario, func(t *testing.T) {
			calls := 0
			r := runner{stateDir: privateDir(t), transport: roundTrip(func(req *http.Request) (*http.Response, error) {
				calls++
				if calls > 2 {
					t.Fatal("retried an SMS")
				}
				var env, fields map[string]string
				if json.NewDecoder(req.Body).Decode(&env) != nil || json.Unmarshal([]byte(env["data"]), &fields) != nil {
					t.Fatal("bad application")
				}
				if calls == 2 {
					if scenario != "signed" || fields["face_trx_no"] != "TX" {
						t.Fatal("continued without evidence")
					}
					return nil, errors.New("outcome unknown after verification")
				}
				code, data := "FAIL", `{"mch_order_no":"O"}`
				switch scenario {
				case "timeout":
					return nil, errors.New("unavailable")
				case "unknown":
					code = "UNKNOWN"
				case "missing-order":
					data = "{}"
				case "wrong-order":
					data = `{"mch_order_no":"OTHER"}`
				}
				wire := challengeBody(t, p, code, data)
				if scenario == "invalid-signature" {
					wire = strings.Replace(wire, "private-name", "changed", 1)
				}
				return reply(req, wire), nil
			})}
			send := func(args []string, body string, exit int) result {
				t.Helper()
				plan := invoke(t, r, args, body, 0)
				return invoke(t, r, append(slices.Clone(args), "--live", "--confirm", plan.Confirmation), body, exit)
			}
			original := fastpaySMSArgs("agreement-pay-sms", filepath.Join(dir, "receipt"))
			exit := 4
			if scenario == "signed" || scenario == "missing-order" {
				exit = 3
			}
			first := send(original, boundInput, exit)
			if first.FaceContinuation != (scenario == "signed") {
				t.Fatal("wrong challenge result")
			}
			continued := append(slices.Clone(original), "--face-file", face)
			send(original, boundInput, 5)
			send(continued, strings.Replace(boundInput, "private-token", "different-token", 1), 5)
			if scenario == "signed" {
				send(continued, boundInput, 4)
				if calls != 2 {
					t.Fatal("did not use explicit continuation")
				}
			}
			send(continued, boundInput, 5)
			if scenario != "signed" && calls != 1 {
				t.Fatal("unsafe repeat")
			}
		})
	}
}
