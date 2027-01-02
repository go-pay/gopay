package main

import (
	"errors"
	"io"
	"os"
	"strings"
	"testing"
)

func TestReportRequiresExecutedPassingTests(t *testing.T) {
	line := func(action, name string) string {
		return `{"Package":"github.com/go-pay/gopay/sample","Action":"` + action + `","Test":"` + name + `"}` + "\n"
	}
	ran, pass, end := line("run", "TestPay"), line("pass", "TestPay"), line("pass", "")
	for _, tc := range []struct {
		label, stream string
		ok            bool
	}{
		{"ok", ran + pass + end, true}, {"no tests", end, false}, {"missing package", "", false},
		{"crash", ran + pass, false}, {"failed", ran + line("fail", "TestPay") + end, false},
		{"skipped subtest", ran + line("skip", "TestPay/callback") + pass + end, false},
		{"incomplete", ran + end, false}, {"bad JSON", ran + "{", false},
	} {
		t.Run(tc.label, func(t *testing.T) {
			if (readReport(strings.NewReader(line("start", "")+tc.stream), reportOptions{paths: []string{"sample"}, output: io.Discard, diagnostics: io.Discard}) == nil) != tc.ok {
				t.Error("wrong gate outcome")
			}
		})
	}
}

func TestPackagePaths(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		goPath     string
		importPath string
	}{
		{name: "root", path: ".", goPath: ".", importPath: "github.com/go-pay/gopay"},
		{name: "provider", path: "huiju", goPath: "./huiju", importPath: "github.com/go-pay/gopay/huiju"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := packageGoPath(tt.path); got != tt.goPath {
				t.Fatalf("packageGoPath(%q) = %q, want %q", tt.path, got, tt.goPath)
			}
			if got := packageImportPath(tt.path); got != tt.importPath {
				t.Fatalf("packageImportPath(%q) = %q, want %q", tt.path, got, tt.importPath)
			}
		})
	}
}

func TestMainDispatchesStagesAndExitCodes(t *testing.T) {
	originalArgs := os.Args
	originalExit := exitProcess
	originalRun := runStage
	originalFuzz := fuzzStage
	defer func() {
		os.Args = originalArgs
		exitProcess = originalExit
		runStage = originalRun
		fuzzStage = originalFuzz
	}()
	var got int
	exitProcess = func(code int) { got = code }
	runStage = func(string) error { return nil }
	fuzzStage = func(string) error { return nil }
	os.Args = []string{"paycheck", "fmt-check"}
	main()
	if got != 0 {
		t.Fatalf("successful stage exit code=%d", got)
	}
	os.Args = []string{"paycheck", "fuzz", "1s"}
	main()
	os.Args = []string{"paycheck", "bad-stage"}
	main()
	if got != 2 {
		t.Fatalf("invalid stage exit code=%d", got)
	}
	os.Args = []string{"paycheck", "fuzz", "1s", "extra"}
	main()
	if got != 2 {
		t.Fatalf("invalid fuzz args exit code=%d", got)
	}
	runStage = func(string) error { return errors.New("stage failed") }
	os.Args = []string{"paycheck", "fmt-check"}
	main()
	if got != 1 {
		t.Fatalf("failed stage exit code=%d", got)
	}
	fuzzStage = func(string) error { return errors.New("fuzz failed") }
	os.Args = []string{"paycheck", "fuzz", "1s"}
	main()
	if got != 1 {
		t.Fatalf("failed fuzz exit code=%d", got)
	}
}
