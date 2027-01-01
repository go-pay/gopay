package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestCoverageProfile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "test.out")
	pkgs := []string{".", "sample"}
	if checkCoverage(file, pkgs, io.Discard) == nil {
		t.Fatal("missing profile")
	}
	write := func(s string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	const header = "mode: atomic\n"
	const root = prefix + "amount.go:1.2,3.4 2 1\n"
	const sample = prefix + "sample/amount.go:5.6,5.9 1 7\n"
	const empty = prefix + "sample/empty.go:7.8,7.9 0 0\n"
	good := header + root + sample + empty
	for _, data := range []string{good, strings.ReplaceAll(good, "\n", "\r\n")} {
		write(data)
		var out bytes.Buffer
		if err := checkCoverage(file, pkgs, &out); err != nil || out.String() != "coverage . statements=2 uncovered=0\ncoverage sample statements=1 uncovered=0\n" {
			t.Fatal("coverage totals", err, out.String())
		}
	}
	if checkCoverage(file, pkgs, failingOutput{}) == nil || checkCoverage(file, []string{".", "."}, io.Discard) == nil || checkCoverage(file, nil, io.Discard) == nil {
		t.Error("write failure or empty/duplicate package list accepted")
	}
	for label, data := range map[string]string{
		"truncated": strings.TrimSuffix(good, "\n"), "set": strings.Replace(good, "atomic", "set", 1),
		"broken": good + "private-field\n", "blank": good + "\n", "extra": good + prefix + "other/file.go:7.1,8.2 2 3\n",
		"duplicate": good + root, "missing": header + root, "empty": header + root + empty,
		"backward": strings.Replace(good, "3.4", "1.1", 1), "line order": strings.Replace(good, "5.9", "4.9", 1),
		"counter overflow": strings.Replace(good, " 1 7", " 1 4294967296", 1), "size overflow": strings.Replace(good, " 1 7", " 4294967296 1", 1),
		"negative hits": strings.Replace(good, " 1 7", " 1 -1", 1), "dirty path": strings.Replace(good, "sample/", "other/../sample/", 1),
	} {
		write(data)
		if err := checkCoverage(file, pkgs, io.Discard); err == nil || strings.Contains(err.Error(), "private-field") {
			t.Error(label, err)
		}
	}
	// 2499/2500 rounds to 100.0%. The final uncovered statement still blocks the gate.
	if fmt.Sprintf("%.1f", 100.0*2499/2500) != "100.0" {
		t.Fatal("fixture does not round up")
	}
	write(header + prefix + "amount.go:1.1,2499.2 2499 1\n" + prefix + "amount.go:2500.1,2500.2 1 0\n")
	if err := checkCoverage(file, []string{"."}, io.Discard); err == nil || !strings.Contains(err.Error(), "2500.1,2500.2: 1 uncovered") {
		t.Error("rounded percentage bypassed coverage", err)
	}
}

func TestCoverageDirectoryFailure(t *testing.T) {
	name := "TMPDIR"
	if runtime.GOOS == "windows" {
		name = "TMP"
	}
	t.Setenv(name, filepath.Join(t.TempDir(), "missing", "dir"))
	if err := run("test"); err == nil || !strings.Contains(err.Error(), "coverage directory") {
		t.Fatalf("missing temp root: %v", err)
	}
}
