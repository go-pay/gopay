// Command paycheck runs offline checks for the payment providers in this fork.
// Run it from the module root. The upstream examples that send real HTTP
// requests are exercised separately in a network-isolated container.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

const prefix = "github.com/go-pay/gopay/"

var packages = []string{".", "yeepay", "huiju", "huifu", "shouxinyi", "shouxinyi/utils", "cmd/gopay", "internal/gopaycli", "internal/paycheck", "internal/paytest", "internal/paywire"}
var stages = []string{"mod-verify", "fmt-check", "vet", "build", "test", "race"}
var exitProcess = os.Exit
var runStage = run
var fuzzStage = runFuzz
var offlineEnv = map[string]string{"GOPROXY": "off", "GOWORK": "off", "GOTOOLCHAIN": "local", "GOFLAGS": "", "GOENV": "off"}

func main() {
	stage := "ci"
	if len(os.Args) >= 2 {
		stage = os.Args[1]
	}
	if stage == "fuzz" && len(os.Args) > 3 || stage != "fuzz" && (len(os.Args) > 2 || stage != "ci" && !slices.Contains(stages, stage)) {
		fmt.Fprintln(os.Stderr, "usage: go run ./internal/paycheck [ci|mod-verify|fmt-check|vet|build|test|race|fuzz [time-per-target]]")
		exitProcess(2)
		return
	}
	for k, v := range offlineEnv {
		if err := os.Setenv(k, v); err != nil {
			fmt.Fprintln(os.Stderr, "cannot configure offline checks")
			exitProcess(1)
			return
		}
	}
	fmt.Println("toolchain", runtime.Version(), runtime.GOOS, runtime.GOARCH)
	if stage == "fuzz" {
		duration := "10s"
		if len(os.Args) == 3 {
			duration = os.Args[2]
		}
		if err := fuzzStage(duration); err != nil {
			fmt.Fprintln(os.Stderr, "fuzz", err)
			exitProcess(1)
		}
		return
	}
	for _, s := range stages {
		if s != stage && stage != "ci" {
			continue
		}
		fmt.Println("gate", s)
		if err := runStage(s); err != nil {
			fmt.Fprintln(os.Stderr, s, err)
			exitProcess(1)
		}
	}
}

func run(stage string) error {
	switch stage {
	case "fmt-check":
		files, err := filepath.Glob("*.go")
		if err != nil || len(files) == 0 {
			return errors.New("missing Go module sources")
		}
		for _, p := range packages {
			if p != "." {
				files = append(files, p)
			}
		}
		cmd := exec.Command("gofmt", append([]string{"-l"}, files...)...)
		cmd.Stderr = os.Stderr
		b, err := cmd.Output()
		if err != nil {
			return err
		}
		if len(b) > 0 {
			return fmt.Errorf("gofmt required:\n%s", b)
		}
	case "mod-verify":
		if err := goRun("mod", "verify"); err != nil {
			return err
		}
		cmd := exec.Command("go", "list", "-mod=readonly", "-deps", "-test", "./...")
		cmd.Stderr = os.Stderr
		return cmd.Run()
	case "vet", "build":
		return goRun(stage, "-mod=readonly", "./...")
	case "test", "race":
		args := []string{"test", "-json", "-mod=readonly", "-shuffle=on", "-count=1", "-timeout=2m"}
		var profile string
		if stage == "race" {
			args = append(args, "-race")
		} else {
			dir, err := os.MkdirTemp("", "paycheck-")
			if err != nil {
				return errors.New("cannot create coverage directory")
			}
			defer os.RemoveAll(dir)
			profile = filepath.Join(dir, "coverage.out")
			args = append(args, "-covermode=atomic", "-coverprofile="+profile)
		}
		for _, p := range packages {
			args = append(args, packageGoPath(p))
		}
		required, err := requiredTests(packages, stage == "race")
		if err != nil {
			return err
		}
		cmd := exec.Command("go", args...)
		// go test -json 的原始日志不进入公开门禁输出，只显示受控摘要。
		err = runReport(cmd, reportOptions{paths: packages, required: required, shuffle: true, coverage: stage == "test", output: os.Stdout, diagnostics: os.Stderr})
		if err != nil || profile == "" {
			return err
		}
		return checkCoverage(profile, packages, os.Stdout)
	}
	return nil
}

func runReport(cmd *exec.Cmd, opts reportOptions) error {
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	reportErr := readReport(stdout, opts)
	// 若测试进程输出非 JSON，仍需排空管道，以免子进程阻塞或留下未完成任务。
	_, drainErr := io.Copy(io.Discard, stdout)
	return errors.Join(reportErr, drainErr, cmd.Wait())
}

func goRun(args ...string) error {
	cmd := exec.Command("go", args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}

func packageGoPath(path string) string {
	if path == "." {
		return "."
	}
	return "./" + path
}

func packageImportPath(path string) string {
	if path == "." {
		return strings.TrimSuffix(prefix, "/")
	}
	return prefix + path
}
