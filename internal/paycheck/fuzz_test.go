package main

import (
	"bytes"
	"io"
	"slices"
	"strings"
	"testing"
)

func TestFuzzSelection(t *testing.T) {
	data := inventory{
		prefix + "b":           {"TestFuzz", "FuzzOther", "Fuzzing"},
		packageImportPath("."): {"FuzzHeader", "Fuzz_Receipt", "ExampleOrder"},
		prefix + "excluded":    {"FuzzUnknown"},
	}
	got := fuzzTargets([]string{".", "b"}, data)
	want := []fuzzTarget{{".", "FuzzHeader"}, {".", "Fuzz_Receipt"}, {"b", "FuzzOther"}}
	if !slices.Equal(got, want) {
		t.Fatal("wrong targets", got)
	}
	for _, v := range []string{"0", "0s", "-1s", "bad", "1h; other"} {
		if runFuzz(v) == nil {
			t.Error("invalid duration")
		}
	}
}

func TestFuzzReportRequiresActualExecution(t *testing.T) {
	const target = "FuzzWire"
	const line = "fuzz: elapsed: 1m5s, execs: 123 (2/sec), new interesting: 1 (total: 2)\n"
	setup := testEvent("start", "", "") + testEvent("run", target, "")
	done := testEvent("pass", target, "") + testEvent("pass", "", "")
	for _, tc := range []struct {
		test, output string
		pass         bool
	}{
		{target, line, true},
		{"", line, false}, {"FuzzOther", line, false},
		{target, strings.Replace(line, "123", "0", 1), false},
		{target, "fuzz: elapsed: 1s, gathering baseline coverage: 4/4 completed, now fuzzing with 2 workers", false},
		{target, "private-example", false},
	} {
		var b bytes.Buffer
		opts := reportOptions{paths: []string{"sample"}, required: inventory{prefix + "sample": {target}}, fuzz: target, output: &b, diagnostics: io.Discard}
		err := readReport(strings.NewReader(setup+testEvent("output", tc.test, tc.output)+done), opts)
		if (err == nil) != tc.pass || strings.Contains(b.String(), "private-example") || tc.pass && !strings.Contains(b.String(), "execs=123\n") {
			t.Error("incorrect fuzz activity or unfiltered output", err)
		}
	}
}
