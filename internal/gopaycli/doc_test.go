package gopaycli

import (
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// 按参数数组重放手册中的所有离线示例，不执行 shell 或文档中的脚本。
func TestCLIGuide(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "doc", "cli.md"))
	if err != nil {
		t.Fatal(err)
	}
	guide := strings.ReplaceAll(string(raw), "\r\n", "\n")
	files := regexp.MustCompile("(?s)示例文件 `([a-z0-9-]+\\.json)`\\n\\n```json\\n(.*?)\\n```").FindAllStringSubmatch(guide, -1)
	if len(files) == 0 || len(files) != strings.Count(guide, "```json\n") {
		t.Fatal("every JSON example needs a filename")
	}
	bodies := map[string]string{}
	for _, file := range files {
		if !json.Valid([]byte(file[2])) || bodies[file[1]] != "" {
			t.Error("invalid or duplicated example", file[1])
		}
		bodies[file[1]] = file[2]
	}
	used := map[string]bool{}
	fixtures := map[string]string{
		"quickpay-sms.json":  demoHuifuReceipt(t),
		"face-identity.json": string(exampleBody("huiju face-apply")),
		"face-start.json":    `{"mch_no":"DEMO","mch_order_no":"FACE_01","face_trx_no":"TX"}`,
		"bank-identity.json": string(exampleBody("huiju agreement-gw-sign")),
		"agreement.json":     `{"mch_no":"DEMO","mch_order_no":"SIGN01","jp_order_no":"JP","sign_no":"DEMO"}`,
		"signed-card.json":   `{"mch_no":"DEMO","mch_order_no":"SIGN02","jp_order_no":"JP","sign_no":"DEMO"}`,
		"sign-sms.json":      `{"mch_no":"DEMO","mch_order_no":"SIGN02","mch_req_time":"2026-12-01 09:00:00","jp_order_no":"JP","method":"fastPay.agreement.signSms","response_base64":"e30="}`,
		"pay-sms.json":       `{"mch_no":"DEMO","mch_order_no":"FAST01","mch_req_time":"2026-12-01 10:11:12","jp_order_no":"JP","order_amount":"1.20","method":"fastPay.agreement.paySms","response_base64":"e30="}`,
	}
	t.Setenv("GOPAY_YEEPAY_APP_KEY", "")
	total := 0
	for lineNo, line := range strings.Split(guide, "\n") {
		if !strings.HasPrefix(line, "gopay ") {
			continue
		}
		total++
		row := csv.NewReader(strings.NewReader(line))
		row.Comma = ' '
		row.TrimLeadingSpace = true
		argv, err := row.Read()
		if err != nil || len(argv) < 3 || argv[0] != "gopay" || len(argv)%2 != 1 {
			t.Fatalf("bad argument array at line %d: %v", lineNo+1, err)
		}
		args := argv[1:]
		command := strings.Join(args[:2], " ")
		t.Run(command, func(t *testing.T) {
			for _, switchName := range []string{"--live", "--confirm", "--issue"} {
				if slices.Contains(args, switchName) {
					t.Fatal("must remain an offline example")
				}
			}
			var stdin string
			dir := privateDir(t)
			mode, outcome := "dry-run", "validated"
			if command == "huifu online-refund-notify" {
				_, platform := gatewayKeys(t, "HUIFU")
				t.Setenv("GOPAY_HUIFU_MERCHANT_PRIVATE_KEY", "")
				const data = `{"huifu_id":"DEMO","req_date":"20261201","req_seq_id":"REF01","hf_seq_id":"HF","org_req_date":"20261130","org_req_seq_id":"ORDER01","org_ord_amt":"1.00","ord_amt":"0.01","trans_type":"TRANS_REFUND","resp_code":"00000000","trans_stat":"S"}`
				fixtures["notification.json"] = `{"resp_data":` + data + `,"sign":"` + sign256(t, platform, data, base64.StdEncoding) + `"}`
				mode, outcome = "verify", "succeeded"
			}
			for i := 2; i < len(args); i += 2 {
				flag, value := args[i], args[i+1]
				if flag != "--profile" && !strings.HasSuffix(flag, "-file") {
					continue
				}
				if value == "-" {
					stdin = string(exampleBody(command))
					continue
				}
				name := filepath.Base(value)
				if !strings.HasPrefix(value, "./") || value != "./"+name {
					t.Fatal("unexpected guide path")
				}
				path := filepath.Join(dir, name)
				args[i+1] = path
				if flag == "--launch-file" || flag == "--receipt-file" {
					continue
				}
				source, ok := bodies[name]
				if ok {
					used[name] = true
				} else {
					source = fixtures[name]
				}
				if !json.Valid([]byte(source)) {
					t.Fatalf("no parsed input for %s at line %d", name, lineNo+1)
				}
				if err := os.WriteFile(path, []byte(source), 0600); err != nil {
					t.Fatal(err)
				}
			}
			res := invoke(t, runner{stateDir: dir}, args, stdin, 0)
			if res.Sent || res.Live || res.Accepted || res.Mode != mode || res.Outcome != outcome {
				t.Errorf("unexpected outcome at line %d", lineNo+1)
			}
		})
	}
	if total == 0 {
		t.Fatal("no offline examples found")
	}
	for name := range bodies {
		if !used[name] {
			t.Error("unreferenced JSON example", name)
		}
	}
	t.Logf("checked %d offline invocations and %d JSON documents", total, len(bodies))
}
