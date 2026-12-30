package gopaycli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/go-pay/gopay/huiju"
)

func TestIssueSignedNetbankFormWithoutSending(t *testing.T) {
	dir := privateDir(t)
	form := filepath.Join(dir, "material.json")
	args := []string{"huiju", "netbank-prepay", "--merchant-no", "M", "--order-no", "O", "--request-time", joinWhen, "--amount", "1.20", "--pay-way-code", "ICBC_NET_B2C",
		"--notify-url", "https://shop.invalid/notify", "--page-url", "https://shop.invalid/return", "--product-name", "书", "--launch-file", form}
	r := runner{stateDir: privateDir(t)}
	t.Setenv("GOPAY_HUIJU_MERCHANT_PRIVATE_KEY", "")
	t.Setenv("GOPAY_HUIJU_PLATFORM_PUBLIC_KEY", "")
	add := func(a ...string) []string { return append(slices.Clone(args), a...) }
	plan := invoke(t, r, args, "", 0)
	if plan.Confirmation == "" || plan.Sent || plan.LaunchSaved || plan.Action != issue {
		t.Fatal("expected local plan")
	}
	if _, err := os.Lstat(form); !os.IsNotExist(err) {
		t.Fatal("preflight created a file")
	}
	cmd := add("--issue", "--confirm", plan.Confirmation)
	for _, bad := range [][]string{add("--issue"), add("--live"), add("--live", "--confirm", plan.Confirmation), add("--issue", "--dry-run"), add("--sign-type", "3"), add("--issue", "--confirm", "LIVE"), args[:len(args)-2], cmd} {
		invoke(t, r, bad, "", 2)
	}
	merchant, _ := gatewayKeys(t, "HUIJU")
	changed := slices.Clone(cmd)
	changed[slices.Index(changed, "1.20")] = "1.21"
	invoke(t, r, changed, "", 2)
	res := invoke(t, r, cmd, "", 0)
	if res.Outcome != "issued" || res.Mode != "issue" || res.Live || res.Sent || res.Accepted || res.Unknown || !res.LaunchSaved {
		t.Fatal("signed form reported as submitted")
	}
	b, err := os.ReadFile(form)
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		GatewayURL string
		Params     map[string]string
	}
	if json.Unmarshal(b, &out) != nil || out.GatewayURL != "https://api.joinpay.com/netpay" || out.Params["method"] != "netPay.prePay" || !huiju.RsaVerifyMD5(huiju.FastpaySignString(out.Params), out.Params["sign"], &merchant.PublicKey) {
		t.Fatal("signed file missing or invalid")
	}
	invoke(t, r, cmd, "", 2)
	other := filepath.Join(dir, "new.json")
	copyArgs := slices.Clone(args)
	copyArgs[len(args)-1] = other
	second := invoke(t, r, copyArgs, "", 0)
	if second.Confirmation == plan.Confirmation {
		t.Fatal("output path not bound")
	}
	if result := invoke(t, r, append(copyArgs, "--issue", "--confirm", second.Confirmation), "", 5); result.Outcome != "blocked" || result.Sent {
		t.Fatal("duplicate signed instruction was issued")
	}
	if _, err := os.Lstat(other); !os.IsNotExist(err) {
		t.Fatal("occupied order produced another form")
	}
	if after, err := os.ReadFile(form); err != nil || string(after) != string(b) {
		t.Fatal("existing form changed")
	}
}
