package gopaycli

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/go-pay/gopay/shouxinyi"
	"github.com/go-pay/gopay/shouxinyi/utils"
)

func payEaseEnvelope[T any](t *testing.T, m, p *rsa.PrivateKey, fields map[string]T, source string) (string, string) {
	t.Helper()
	sig, err := utils.Sign(utils.Sha1(source), p)
	if err != nil {
		t.Fatal(err)
	}
	wire := make(map[string]any, len(fields)+1)
	for k, v := range fields {
		wire[k] = v
	}
	wire["hmac"] = sig
	session := rand.Text()[:16]
	encrypted, err := utils.AesECBEncrypt(asJSON(t, wire), session)
	if err != nil {
		t.Fatal(err)
	}
	wrapped, err := utils.PublicEncrypt(session, &m.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return asJSON(t, shouxinyi.CallbackEnvelope{Data: encrypted}), wrapped
}

func TestPayEaseCommands(t *testing.T) {
	m, p := gatewayKeys(t, "SHOUXINYI")
	for _, cmd := range []string{"transfer-submit", "transfer-query", "transfer-notify", "payment-notify"} {
		t.Run(cmd, func(t *testing.T) {
			args := strings.Fields("shouxinyi " + cmd + " --merchant-id M --request-id R --amount-fen 100")
			var fields = map[string]string{"merchantId": "M", "requestId": "R", "status": "SUCCESS"}
			source := "M#R#SUCCESS#"
			if cmd != "transfer-submit" {
				fields["serialNumber"] = "T"
				if cmd == "payment-notify" {
					fields["orderCurrency"] = "CNY"
					fields["orderAmount"] = "100"
					source = "M#100#CNY#R#T#SUCCESS#"
				} else {
					fields["amount"] = "100"
					fields["currency"] = "CNY"
					source = "100#CNY#M#R#T#SUCCESS#"
				}
			}
			body, key := payEaseEnvelope(t, m, p, fields, source)
			switch cmd {
			case "payment-notify", "transfer-notify":
				t.Setenv("GOPAY_SHOUXINYI_ENCRYPT_KEY", key)
				args = append(args, "--request-file", "-")
				if res := invoke(t, runner{}, args, body, 0); res.Sent || res.Outcome != "succeeded" {
					t.Error("unexpected notice")
				}
				args[7] = "101"
				invoke(t, runner{}, args, body, 4)
				return
			case "transfer-submit":
				args = transferArgs()
			}
			res := online(t, args, transferBody, func(r *http.Request) *http.Response {
				if r.Header.Get("merchantId") != "M" || r.Header.Get("requestId") != "R" || r.Header.Get("Content-Type") != shouxinyi.ContentType {
					t.Fatal("wrong headers")
				}
				data, e := io.ReadAll(r.Body)
				session, e2 := utils.PrivateDecrypt(r.Header.Get("encryptKey"), p)
				plain, e3 := utils.AesECBDecrypt(string(data), session)
				var sent map[string]any
				if e != nil || e2 != nil || e3 != nil || json.Unmarshal([]byte(plain), &sent) != nil || sent["requestId"] != "R" || sent["hmac"] == nil {
					t.Fatal("request not protected")
				}
				if cmd == "transfer-submit" {
					if r.URL.Path != shouxinyi.TransferSingleOrder || sent["amount"] != "100" || sent["payee"] == nil {
						t.Fatal("invalid transfer")
					}
				} else if r.URL.Path != shouxinyi.TransferSingleQuery || sent["payee"] != nil || sent["amount"] != nil {
					t.Fatal("invalid query")
				}
				resp := reply(r, body)
				resp.Header.Set("encryptKey", key)
				return resp
			}, 0)
			if res.Accepted != (cmd == "transfer-submit") || res.Amount != "100" || res.Unit != "fen" {
				t.Fatal("incorrect status or units")
			}
		})
	}
}
