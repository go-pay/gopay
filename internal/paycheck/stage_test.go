package main

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestOfflineEnvironmentFailureStopsChecks(t *testing.T) {
	env, args, exit, stage := offlineEnv, os.Args, exitProcess, runStage
	t.Cleanup(func() { offlineEnv, os.Args, exitProcess, runStage = env, args, exit, stage })
	offlineEnv = map[string]string{"bad=key": "value"}
	os.Args = []string{"paycheck"}
	code := 0
	exitProcess = func(c int) { code = c }
	runStage = func(string) error { t.Fatal("started with a partially configured environment"); return nil }
	main()
	if code != 1 {
		t.Fatal("offline setup failure ignored")
	}
}

// Exercise the real go and gofmt subprocesses in a small, dependency-free
// module. Restrict the inventory to this fixture so the gate cannot recurse.
func TestOfflineStages(t *testing.T) {
	previous := packages
	t.Cleanup(func() { packages = previous })
	packages = []string{".", "sample"}
	t.Chdir(t.TempDir())
	for k, v := range offlineEnv {
		t.Setenv(k, v)
	}
	t.Setenv("GOTELEMETRY", "off")
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.FromSlash(name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if run("fmt-check") == nil {
		t.Fatal("accepted an empty tree")
	}
	if err := os.Mkdir("sample", 0700); err != nil {
		t.Fatal(err)
	}
	write("go.mod", "module "+packageImportPath(".")+"\n\ngo 1.25.0\n")
	for _, dir := range []string{"", "sample/"} {
		write(dir+"amount.go", "package sample\n\nfunc amount() int { return 1 }\n")
		write(dir+"amount_test.go", "package sample\n\nimport \"testing\"\n\nfunc TestAmount(t *testing.T) {\n\tif amount() != 1 {\n\t\tt.Fail()\n\t}\n}\n")
	}

	for _, stage := range []string{"fmt-check", "mod-verify", "vet", "build", "test"} {
		if err := run(stage); err != nil {
			t.Fatalf("stage %s: %v", stage, err)
		}
	}
	if cgo, err := exec.Command("go", "env", "CGO_ENABLED").Output(); err == nil && strings.TrimSpace(string(cgo)) == "1" {
		if err := run("race"); err != nil {
			t.Fatalf("race: %v", err)
		}
	}
	write("sample/amount.go", "package sample\n\nfunc amount() int { return 1 }\nfunc missing() int { return 2 }\n")
	if err := run("test"); err == nil || !strings.Contains(err.Error(), "uncovered statements") {
		t.Fatalf("successful tests with untested code escaped the gate: %v", err)
	}
	write("sample/amount.go", "package sample\n\nfunc  amount()int{return 1}\n")
	if err := run("fmt-check"); err == nil || !strings.Contains(err.Error(), "amount.go") {
		t.Fatalf("missed unformatted source: %v", err)
	}
	write("sample/amount.go", "package sample\n\nfunc amount() int { return 1 }\n")
	if err := runFuzz("1s"); err == nil || err.Error() != "no fuzz targets" {
		t.Fatalf("missing fuzz inventory not detected: %v", err)
	}
	write("sample/amount_test.go", `package sample

import "testing"

func FuzzAmount(f *testing.F) {
	f.Add(1)
	f.Fuzz(func(t *testing.T, value int) {
		if amount() != 1 { t.Fail() }
	})
}
`)
	if err := runFuzz("1s"); err != nil {
		t.Fatalf("fuzz: %v", err)
	}
	write("sample/amount.go", "package sample\n\nfunc amount() int { return 2 }\n")
	if err := runFuzz("1s"); err == nil || !strings.Contains(err.Error(), "FuzzAmount") {
		t.Fatalf("failing fuzz target not reported: %v", err)
	}
	t.Setenv("PATH", t.TempDir())
	for _, stage := range []string{"fmt-check", "mod-verify", "test", "race"} {
		if run(stage) == nil {
			t.Fatalf("stage %s silently passed without its executable", stage)
		}
	}
	if runFuzz("1s") == nil {
		t.Fatal("fuzz ignored missing go command")
	}
}

func TestTestMainSignatures(t *testing.T) {
	dir := t.TempDir()
	for _, signature := range []string{"", "t testing.T", "t *struct{}", "t *testing.M", "t *T, u *T"} {
		const file = "example_test.go"
		data := "package probe\nfunc TestMain(" + signature + ") {}\n"
		if err := os.WriteFile(filepath.Join(dir, file), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if names, err := sourceTests(testPackage{Dir: dir, TestGoFiles: []string{file}}); err != nil || len(names) != 0 {
			t.Fatalf("unexpected inventory for %q: %v %v", signature, names, err)
		}
	}
}

func TestFuzzReportWriteFailure(t *testing.T) {
	const name = "FuzzAmount"
	data := testEvent("start", "", "") + testEvent("run", name, "") +
		testEvent("output", name, "fuzz: elapsed: 1s, execs: 120 (120/sec), new interesting: 0 (total: 1)\n") +
		testEvent("pass", name, "") + testEvent("pass", "", "")
	err := readReport(strings.NewReader(data), reportOptions{paths: []string{"sample"}, fuzz: name, output: failingOutput{}, diagnostics: io.Discard})
	if err == nil || !strings.Contains(err.Error(), "write fuzz report") {
		t.Fatalf("missing report write failure: %v", err)
	}
}
