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

func TestFaceLaunchAndPrivateReceipt(t *testing.T) {
	m, p := gatewayKeys(t, "HUIJU")
	dir := privateDir(t)
	launch, receipt := filepath.Join(dir, "face.json"), filepath.Join(dir, "verified.json")
	args := strings.Fields("huiju face-apply --merchant-no M --order-no FACE --source browser --return-url https://shop.invalid/face --request-file -")
	input := asJSON(t, map[string]string{"name": "private-name", "id_no": strings.Repeat("1", 17) + "X"})
	invoke(t, runner{}, args, input, 2)
	args = append(args, "--launch-file", launch)
	res := online(t, args, input, func(r *http.Request) *http.Response {
		var env, data map[string]string
		if r.URL.Path != "/user" || json.NewDecoder(r.Body).Decode(&env) != nil || env["method"] != "faceId.apply" || strings.Contains(env["data"], "private-name") || json.Unmarshal([]byte(env["data"]), &data) != nil {
			t.Fatal("sensitive face request")
		}
		session, err := huiju.RsaDecryptPKCS1(env["sec_key"], p)
		if err != nil {
			t.Fatal(err)
		}
		name, err := huiju.AesECBDecrypt(data["name"], session)
		if err != nil || name != "private-name" || !huiju.RsaVerifyMD5(huiju.FastpaySignString(env), env["sign"], &m.PublicKey) {
			t.Error("bad face request signature or encryption")
		}
		b := `{"mch_order_no":"FACE","face_trx_no":"private-token","face_url":"https://private-url.invalid/face"}`
		return reply(r, joinEnvelope(t, p, b, true, ""))
	}, 0)
	if !res.LaunchSaved || !res.Accepted || res.Transaction != "" || res.Usable != nil {
		t.Fatal("wrong face application proof")
	}
	invoke(t, runner{}, args, input, 2)
	raw, err := os.ReadFile(launch)
	if err != nil || !strings.Contains(string(raw), "private-url") || strings.Contains(string(raw), "private-name") {
		t.Fatal("unsafe face launch")
	}
	const good = `{"mch_order_no":"FACE","face_trx_no":"private-token","status":"100","used_status":"0"}`
	query := strings.Fields("huiju face-query --merchant-no M --order-no FACE")
	for _, tc := range []struct {
		raw           string
		bound, usable bool
		outcome       string
		exit          int
	}{
		{good, true, true, "observed", 0}, {good, false, true, "observed", 0},
		{strings.Replace(good, `"0"`, `"1"`, 1), true, false, "observed", 0},
		{strings.Replace(good, "100", "107", 1), true, false, "pending", 0},
		{strings.Replace(good, "100", "101", 1), true, false, "failed", 3},
		{strings.Replace(good, "private-token", "different", 1), true, false, "unknown", 4},
	} {
		path := filepath.Join(privateDir(t), "receipt.json")
		qa := append(query, "--receipt-file", path)
		if tc.bound {
			qa = append(qa, "--request-file", launch)
		}
		res := online(t, qa, "", func(r *http.Request) *http.Response {
			var env map[string]string
			if json.NewDecoder(r.Body).Decode(&env) != nil || env["method"] != "faceId.query" || env["data"] != `{"mch_order_no":"FACE"}` {
				t.Fatal("unexpected identity resubmission")
			}
			return reply(r, joinEnvelope(t, p, tc.raw, true, ""))
		}, tc.exit)
		if res.Outcome != tc.outcome || res.ReceiptSaved != tc.usable || res.Transaction != "" || tc.exit != 4 && (res.Usable == nil || *res.Usable != tc.usable) {
			t.Fatal("wrong face outcome")
		}
		record, err := os.ReadFile(path)
		if tc.usable && (err != nil || strings.Contains(string(record), "face_url") || !strings.Contains(string(record), "private-token")) || !tc.usable && !os.IsNotExist(err) {
			t.Fatal("incorrect private receipt")
		}
	}
	fields := map[string]string{}
	if err := json.Unmarshal([]byte(joinEnvelope(t, p, good, false, "")), &fields); err != nil {
		t.Fatal(err)
	}
	fields["method"] = huiju.MethodFaceCallback
	fields["sign"], err = huiju.RsaSignMD5(huiju.FastpaySignString(fields), p)
	if err != nil {
		t.Fatal(err)
	}
	wire := asJSON(t, fields)
	na := append(strings.Fields("huiju face-notify --merchant-no M --order-no FACE --notify-file -"), "--request-file", launch, "--receipt-file", receipt)
	res = invoke(t, runner{}, na, wire, 0)
	if res.Sent || !res.ReceiptSaved || res.Usable == nil || !*res.Usable {
		t.Error("notice not verified")
	}
	invoke(t, runner{}, na, wire, 2)
	invoke(t, runner{}, na[:len(na)-2], strings.Replace(wire, "100", "108", 1), 4)
	invoke(t, runner{}, append(query, "--request-file", "-"), `{"mch_no":"M","mch_order_no":"OTHER","face_trx_no":"TX"}`, 2)
}
