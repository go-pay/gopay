package gopaycli

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProfileSettings(t *testing.T) {
	dir := privateDir(t)
	file := filepath.Join(dir, "profile.json")
	args := append(strings.Fields("huiju aggregate-query --order-no O --amount 1.00 --profile"), file)
	write := func(s string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	invoke(t, runner{}, args, "", 2)
	for _, s := range []string{
		`{"provider":"yeepay","merchant-no":"M"}`,
		`{"provider":"huiju","merchant-no":"M","live":"true"}`,
		`{"provider":"huiju","merchant-no":"M","merchant-no":"x"}`,
		`{"provider":"huiju","merchant-no":"M","amount":"1.00"}`,
		`{"provider":"huiju","merchant-no":"M","confirm":"LIVE"}`,
		`{"provider":"huiju","merchant-no":"M","base-url":"https://private-url.invalid"}`,
		`{"provider":"huiju","merchant-no":"M","partner-id":"P"}`,
		`{"provider":"huiju","merchant-no":"M","api-key":"private-token"}`,
	} {
		write(s)
		invoke(t, runner{}, args, "", 2)
	}
	write(`{"provider":"huiju","merchant-no":"M","api-key-file":"key.txt"}`)
	// 离线阶段密钥文件还不存在。
	invoke(t, runner{}, args, "", 0)
	invoke(t, runner{}, append(args, "--merchant-no", "other"), "", 2)
	if err := os.WriteFile(filepath.Join(dir, "key.txt"), []byte("fixture-secret\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	res := online(t, args, "", func(r *http.Request) *http.Response {
		return reply(r, joinReply(t, `{"r0_Version":"2.6","r1_MerchantNo":"M","r2_OrderNo":"O","r3_Amount":"1.00","r5_TrxNo":"Y","ra_Status":"100","rb_Code":"100"}`, "2.6MO1.00Y100100"))
	}, 0)
	if res.Outcome != "succeeded" {
		t.Error("profile-relative key failed")
	}
}

func TestProfileSettingsFromProviderEnvironment(t *testing.T) {
	dir := privateDir(t)
	file := filepath.Join(dir, "profile.json")
	if err := os.WriteFile(file, []byte(`{"provider":"huiju","merchant-no":"M","api-key-file":"key.txt"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "key.txt"), []byte("fixture-secret\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOPAY_HUIJU_PROFILE", file)
	t.Setenv("GOPAY_PROFILE", filepath.Join(dir, "wrong-provider.json"))
	args := strings.Fields("huiju aggregate-query --order-no O --amount 1.00")
	res := online(t, args, "", func(r *http.Request) *http.Response {
		return reply(r, joinReply(t, `{"r0_Version":"2.6","r1_MerchantNo":"M","r2_OrderNo":"O","r3_Amount":"1.00","r5_TrxNo":"Y","ra_Status":"100","rb_Code":"100"}`, "2.6MO1.00Y100100"))
	}, 0)
	if res.Outcome != "succeeded" || res.MerchantFingerprint == "" {
		t.Fatalf("provider profile environment was not loaded: %+v", res)
	}
}

func TestProfileSettingsFromGenericEnvironment(t *testing.T) {
	dir := privateDir(t)
	file := filepath.Join(dir, "profile.json")
	if err := os.WriteFile(file, []byte(`{"provider":"huiju","merchant-no":"M","api-key-file":"key.txt"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "key.txt"), []byte("fixture-secret\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOPAY_PROFILE", file)
	args := strings.Fields("huiju aggregate-query --order-no O --amount 1.00")
	res := online(t, args, "", func(r *http.Request) *http.Response {
		return reply(r, joinReply(t, `{"r0_Version":"2.6","r1_MerchantNo":"M","r2_OrderNo":"O","r3_Amount":"1.00","r5_TrxNo":"Y","ra_Status":"100","rb_Code":"100"}`, "2.6MO1.00Y100100"))
	}, 0)
	if res.Outcome != "succeeded" {
		t.Fatalf("generic profile environment was not loaded: %+v", res)
	}
}
