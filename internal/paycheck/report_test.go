package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func testEvent(action, test, output string) string {
	b, _ := json.Marshal(event{Package: prefix + "sample", Action: action, Test: test, Output: output})
	return string(b) + "\n"
}

func TestReportPairsEveryTest(t *testing.T) {
	e := func(action, test string) string { return testEvent(action, test, "") }
	start := e("start", "")
	run, pass, end := e("run", "TestPay"), e("pass", "TestPay"), e("pass", "")
	sub, done := e("run", "TestPay/product/id"), e("pass", "TestPay/product/id")
	good := start + run + sub + e("pause", "TestPay/product/id") + e("cont", "TestPay/product/id") + done + pass + end
	opts := reportOptions{paths: []string{"sample"}, output: io.Discard, diagnostics: io.Discard}
	for _, tc := range []struct {
		name, data string
		ok         bool
	}{
		{"nested parallel", good, true}, {"required lifecycle", start + run + pass + end, true},
		{"mismatched pass", start + run + e("pass", "TestOther") + end, false},
		{"duplicate run", start + run + run + pass + pass + end, false},
		{"repeated completed name", start + run + pass + run + pass + end, false},
		{"orphan subtest", start + sub + done + run + pass + end, false},
		{"missing subtest result", start + run + sub + pass + end, false},
		{"subtest finishes after parent", start + run + sub + pass + done + end, false},
		{"missing start", run + pass + end, false},
		{"duplicate start", start + start + run + pass + end, false},
		{"after end", good + end, false},
		{"before run", start + e("pause", "TestPay") + run + pass + end, false},
		{"package failure", start + run + pass + e("fail", ""), false},
		{"package skip", start + run + pass + e("skip", ""), false},
		{"unknown action", start + run + e("fake", "TestPay") + pass + end, false},
		{"unexpected package", good + strings.Replace(good, "sample", "other", 1), false},
		{"build failure", testEvent("build-fail", "", "private-example") + good, false},
		{"build output", testEvent("build-output", "", "private-example") + good, true},
		{"malformed", good + "{", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := readReport(strings.NewReader(tc.data), opts); (err == nil) != tc.ok {
				t.Error("incorrect lifecycle result", err)
			}
		})
	}
	for _, paths := range [][]string{nil, {"sample", "sample"}, {"sample", "other"}} {
		opts.paths = paths
		if err := readReport(strings.NewReader(good), opts); err == nil {
			t.Error("invalid package set accepted")
		}
	}
}

func TestReportRequiresInventoryAndSanitizesOutput(t *testing.T) {
	var out bytes.Buffer
	opts := reportOptions{paths: []string{"sample"}, required: inventory{prefix + "sample": {"TestPay"}}, shuffle: true, coverage: true, output: &out, diagnostics: &out}
	a := testEvent("start", "", "")
	b := testEvent("run", "TestPay", "") + testEvent("pass", "TestPay", "") + testEvent("pass", "", "")
	seed := testEvent("output", "", "-test.shuffle 12345\n")
	cover := testEvent("output", "", "coverage: 91.2% of statements\n")
	if err := readReport(strings.NewReader(a+seed+cover+b), opts); err != nil || !strings.Contains(out.String(), "missing=0 coverage: 91.2% of statements -test.shuffle 12345") {
		t.Error(err)
	}
	for _, data := range []string{
		a + seed + b, a + cover + b,
		a + seed + testEvent("output", "", "coverage: 5.0% of statements private-example") + b,
		a + testEvent("output", "", "-test.shuffle private-example") + cover + b,
		a + seed + testEvent("output", "TestPay", "coverage: 90.1% of statements") + b,
		a + seed + cover + testEvent("run", "TestPay/private-example", "") + testEvent("fail", "TestPay/private-example", "") + b,
		a + seed + cover + testEvent("fail", "private-example", "") + b,
		a + seed + cover + strings.ReplaceAll(b, "TestPay", "TestOther"),
	} {
		if err := readReport(strings.NewReader(data), opts); err == nil || strings.Contains(err.Error(), "private-example") {
			t.Error("bad metadata or error disclosure")
		}
	}
	for _, required := range [][]string{nil, {"TestPay", "TestRefund"}} {
		opts.required[prefix+"sample"] = required
		if readReport(strings.NewReader(a+seed+cover+b), opts) == nil {
			t.Error("absent source test not detected")
		}
	}
	if strings.Contains(out.String(), "private-example") {
		t.Fatal("subtest or output leaked")
	}
	opts.output = failingOutput{}
	if readReport(strings.NewReader(a+seed+cover+b), opts) == nil {
		t.Fatal("write failure ignored")
	}
}

type failingOutput struct{}

func (failingOutput) Write([]byte) (int, error) { return 0, errors.New("cannot write test output") }

func TestStreamingProcessStatus(t *testing.T) {
	if mode := os.Getenv("GOPAY_TEST_REPORT_CHILD"); mode != "" {
		if mode == "corrupt" {
			os.Stdout.WriteString("bad json once\n" + strings.Repeat("x", 2<<20))
		} else {
			os.Stdout.WriteString(testEvent("start", "", "") + testEvent("run", "TestPay", "") + testEvent("pass", "TestPay", "") + testEvent("pass", "", ""))
		}
		if mode == "failed" {
			os.Exit(7)
		}
		os.Exit(0)
	}
	opts := reportOptions{paths: []string{"sample"}, output: io.Discard, diagnostics: io.Discard}
	for _, mode := range []string{"ok", "failed", "corrupt"} {
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestStreamingProcessStatus$")
		cmd.Env = []string{"GOPAY_TEST_REPORT_CHILD=" + mode, "GOCOVERDIR=" + t.TempDir()}
		for _, k := range []string{"SystemRoot", "TEMP", "TMP", "TMPDIR", "HOME"} {
			if v := os.Getenv(k); v != "" {
				cmd.Env = append(cmd.Env, k+"="+v)
			}
		}
		if err := runReport(cmd, opts); (err == nil) != (mode == "ok") {
			t.Error("wrong child outcome", mode, err)
		}
	}
	bad := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^$")
	bad.Stdout = io.Discard
	if err := runReport(bad, opts); err == nil {
		t.Error("pipe failure ignored")
	}
	if err := runReport(exec.CommandContext(t.Context(), "missing-gopay-test-command-123"), opts); err == nil {
		t.Error("launch failure ignored")
	}
}
