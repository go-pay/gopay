package gopaycli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-pay/gopay/huifu"
)

func TestHuifuRoutePolicy(t *testing.T) {
	var routes = map[string]string{
		huifu.JSPayPath: "submit", huifu.ScanpayRefundPath: "refund", huifu.ScanpayClosePath: "close",
		huifu.QuickpayPayPath: "submit", huifu.QuickpayFrontpayPath: "submit",
		huifu.ScanpayQueryPath: "query", huifu.ScanpayRefundQueryPath: "query", huifu.OnlinePaymentQueryPath: "query", huifu.QuickbuckleQueryPath: "query",
	}
	file := filepath.Join(t.TempDir(), "request.json")
	if err := os.WriteFile(file, []byte(`{"req_seq_id":"REQ","huifu_id":"MERCHANT"}`), 0600); err != nil {
		t.Fatal(err)
	}
	for path, operation := range routes {
		if got := huifuOperation(path); got != operation {
			t.Errorf("%s classified as %s", path, got)
		}
		if operation == "query" {
			continue
		}
		for _, wrong := range []string{"query", ""} {
			args := []string{"huifu", "request", "--path", path, "--live", "--request-file", file}
			if wrong != "" {
				args = append(args, "--operation", wrong)
			}
			var out bytes.Buffer
			if err := Run(t.Context(), args, &out, &out); err == nil || !strings.Contains(err.Error(), "path mismatch") {
				t.Errorf("write path classified as query: %s (%v)", path, err)
			}
		}
	}
	for _, path := range []string{"", "/v3/custom/query", huifu.ScanpayQueryPath + "/", huifu.ScanpayQueryPath + "?x=1", huifu.ScanpayQueryPath + "/../refund", strings.ToUpper(huifu.ScanpayQueryPath)} {
		if huifuOperation(path) != "" {
			t.Errorf("accepted unknown route %q", path)
		}
	}
}
