package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"time"
)

type fuzzTarget struct {
	path, name string
}

func fuzzTargets(paths []string, tests inventory) []fuzzTarget {
	var targets []fuzzTarget
	for _, p := range paths {
		for _, name := range tests[packageImportPath(p)] {
			if testPrefix(name, "Fuzz") {
				targets = append(targets, fuzzTarget{p, name})
			}
		}
	}
	return targets
}

// 每次仅运行一个精确匹配的目标，避免目录增加新目标后静默漏跑。
func runFuzz(duration string) error {
	d, err := time.ParseDuration(duration)
	if err != nil || d <= 0 || d+2*time.Minute < d {
		return errors.New("invalid fuzz time per target")
	}
	tests, err := requiredTests(packages, false)
	if err != nil {
		return err
	}
	targets := fuzzTargets(packages, tests)
	if len(targets) == 0 {
		return errors.New("no fuzz targets")
	}
	fmt.Printf("fuzz targets=%d time=%s each\n", len(targets), d)
	for _, target := range targets {
		cmd := exec.Command("go", "test", "-json", "-mod=readonly", "-count=1", "-run=^$",
			"-fuzz=^"+regexp.QuoteMeta(target.name)+"$", "-fuzztime="+d.String(), "-parallel=2",
			"-timeout="+(d+2*time.Minute).String(), packageGoPath(target.path))
		opts := reportOptions{
			paths: []string{target.path}, required: inventory{packageImportPath(target.path): {target.name}},
			fuzz: target.name, output: os.Stdout, diagnostics: os.Stderr,
		}
		if err := runReport(cmd, opts); err != nil {
			return fmt.Errorf("%s: %w", target.name, err)
		}
	}
	return nil
}
