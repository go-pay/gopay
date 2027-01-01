package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// 子进程覆盖真正的 stdin/stdout 和退出码，所有场景都不允许联网。
func TestCommand(t *testing.T) {
	if os.Getenv("GOPAY_TEST_CHILD") == "1" {
		for i, arg := range os.Args {
			if arg == "--" {
				os.Args = append([]string{"gopay"}, os.Args[i+1:]...)
				main()
				return
			}
		}
		t.Fatal("no child arguments")
	}
	const args = "yeepay payout-submit --merchant-no M --app-key app --request-no R --amount 1.00 --request-file -"
	const input = `{"receiveType":"REAL_TIME","bankAccountType":"DEBIT_CARD","receiverBankCode":"BANK","receiverAccountName":"fixture-holder","receiverAccountNo":"fixture-account"}`
	for _, tc := range []struct {
		args, field string
		code        int
	}{
		{"version", "version", 0}, {"help", "commands", 0}, {args, "confirmation", 0},
		{args + " --live --confirm LIVE", "error", 2}, {args + " --unsupported fixture-private", "error", 2},
	} {
		cmd := exec.CommandContext(t.Context(), os.Args[0], append([]string{"-test.run=^TestCommand$", "--"}, strings.Fields(tc.args)...)...)
		cmd.Env = []string{"GOPAY_TEST_CHILD=1", "GOCOVERDIR=" + t.TempDir()}
		// Windows 在创建子进程时需要系统临时路径，测试不继承商户配置。
		for _, key := range []string{"SystemRoot", "TEMP", "TMP", "TMPDIR", "HOME"} {
			if v := os.Getenv(key); v != "" {
				cmd.Env = append(cmd.Env, key+"="+v)
			}
		}
		cmd.Stdin = strings.NewReader(input)
		var out, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &stderr
		err := cmd.Run()
		var exit *exec.ExitError
		if err != nil && !errors.As(err, &exit) {
			t.Fatal(err)
		}
		if cmd.ProcessState.ExitCode() != tc.code || stderr.Len() != 0 || strings.Contains(out.String(), "fixture-") {
			t.Fatalf("unexpected process result for %s: %v, stderr %q", tc.field, err, stderr.String())
		}
		var fields map[string]any
		if json.Unmarshal(out.Bytes(), &fields) != nil || fields[tc.field] == nil {
			t.Fatalf("missing JSON field %s", tc.field)
		}
	}
}

func TestExitStatus(t *testing.T) {
	var out bytes.Buffer
	if code := run([]string{"version"}, nil, &out); code != 0 || !json.Valid(out.Bytes()) {
		t.Fatal("missing version")
	}
	out.Reset()
	if code := run([]string{"unknown"}, nil, &out); code != 2 || !json.Valid(out.Bytes()) {
		t.Fatal("missing usage error")
	}
}

func TestMainDispatchesExitCode(t *testing.T) {
	originalArgs := os.Args
	originalExit := exitProcess
	defer func() {
		os.Args = originalArgs
		exitProcess = originalExit
	}()
	var got int
	exitProcess = func(code int) { got = code }
	os.Args = []string{"gopay", "version"}
	main()
	if got != 0 {
		t.Fatalf("version exit code=%d", got)
	}
	os.Args = []string{"gopay", "unknown"}
	main()
	if got != 2 {
		t.Fatalf("unknown exit code=%d", got)
	}
}
