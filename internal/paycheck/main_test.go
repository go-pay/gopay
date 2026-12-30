package main

import (
	"io"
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
