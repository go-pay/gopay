package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
)

type event struct{ Action, Package, Test, Output string }

type counts struct {
	fuzzExecs                    string
	ran, passed, skipped, failed int
	started, done, invalid       bool
	coverage, seed               string
	active, complete             map[string]bool
}

var (
	fuzzLine     = regexp.MustCompile(`^fuzz: elapsed: [0-9hms.]+, execs: ([1-9][0-9]{0,19}) `)
	seedLine     = regexp.MustCompile(`^-test\.shuffle -?[0-9]{1,20}$`)
	coverageLine = regexp.MustCompile(`^coverage: (?:100\.0|[0-9]{1,2}\.[0-9])% of statements$`)
	testName     = regexp.MustCompile(`^(?:Test|Fuzz|Example)[A-Za-z0-9_]{0,160}$`)
)

// 只输出受控包名、顶层测试名、覆盖率和随机种子。子测试名及普通日志可能含支付资料。
func (c *counts) record(e event, diagnostics io.Writer) {
	if e.Action == "start" {
		if c.started || e.Test != "" {
			c.invalid = true
		}
		c.started = true
		return
	}
	if !c.started || c.done {
		c.invalid = true
		return
	}
	name, _, nested := strings.Cut(e.Test, "/")
	switch e.Action {
	case "output":
		if e.Test != "" {
			return
		}
		out := strings.TrimSpace(e.Output)
		if seedLine.MatchString(out) {
			c.seed = out
		}
		if coverageLine.MatchString(out) {
			c.coverage = out
		}
	case "run":
		if name == "" || c.active[e.Test] || c.complete[e.Test] || nested && !c.active[name] {
			c.invalid = true
			return
		}
		c.active[e.Test] = true
		if !nested {
			c.ran++
		}
	case "pause", "cont":
		if !c.active[e.Test] {
			c.invalid = true
		}
	case "pass", "skip", "fail":
		if e.Action != "pass" {
			if e.Action == "skip" {
				c.skipped++
			} else {
				c.failed++
			}
			if !testName.MatchString(name) {
				name = "suite"
			}
			fmt.Fprintln(diagnostics, e.Action, e.Package, name)
		}
		if e.Test == "" {
			c.done = true
			if len(c.active) > 0 || e.Action != "pass" {
				c.invalid = true
			}
			return
		}
		if !c.active[e.Test] || nested && !c.active[name] {
			c.invalid = true
			return
		}
		delete(c.active, e.Test)
		c.complete[e.Test] = true
		if !nested && e.Action == "pass" {
			c.passed++
		}
	default:
		c.invalid = true
	}
}

type reportOptions struct {
	paths               []string
	required            inventory
	coverage, shuffle   bool
	fuzz                string
	output, diagnostics io.Writer
}

func readReport(r io.Reader, opts reportOptions) error {
	results := make(map[string]*counts, len(opts.paths))
	if len(opts.paths) == 0 {
		return errors.New("empty package selection")
	}
	for _, p := range opts.paths {
		name := packageImportPath(p)
		if results[name] != nil {
			return errors.New("duplicate package selection")
		}
		results[name] = &counts{active: make(map[string]bool), complete: make(map[string]bool)}
	}
	d := json.NewDecoder(r)
	var failure error
	for {
		var e event
		if err := d.Decode(&e); err != nil {
			if err == io.EOF {
				break
			}
			return errors.New("invalid go test JSON stream")
		}
		switch e.Action {
		case "build-output":
			continue
		case "build-fail":
			failure = errors.New("go test build failure")
			continue
		}
		c := results[e.Package]
		if c == nil {
			failure = errors.New("unexpected package in go test stream")
			continue
		}
		if opts.fuzz != "" && e.Action == "output" && e.Test == opts.fuzz && c.active[e.Test] {
			if m := fuzzLine.FindStringSubmatch(e.Output); len(m) == 2 {
				c.fuzzExecs = m[1]
			}
		}
		c.record(e, opts.diagnostics)
	}
	for _, p := range opts.paths {
		name := packageImportPath(p)
		c := results[name]
		missing := 0
		for _, required := range opts.required[name] {
			if !c.complete[required] {
				missing++
				if testName.MatchString(required) {
					fmt.Fprintln(opts.diagnostics, "not run", name, required)
				}
			}
		}
		if opts.required != nil && (len(opts.required[name]) == 0 || len(opts.required[name]) != c.ran) {
			c.invalid = true
		}
		if opts.shuffle && c.seed == "" || opts.coverage && c.coverage == "" {
			c.invalid = true
		}
		if opts.fuzz != "" {
			if c.fuzzExecs == "" || !c.complete[opts.fuzz] {
				c.invalid = true
			}
			if _, err := fmt.Fprintf(opts.output, "fuzz %s %s execs=%s\n", p, opts.fuzz, c.fuzzExecs); err != nil {
				return errors.New("cannot write fuzz report")
			}
		}
		_, err := fmt.Fprintf(opts.output, "package %s ran=%d passed=%d skipped=%d failed=%d missing=%d %s %s\n", p, c.ran, c.passed, c.skipped, c.failed, missing, c.coverage, c.seed)
		if err != nil {
			return errors.New("cannot write test report")
		}
		if !c.started || !c.done || c.invalid || missing != 0 || c.ran == 0 || c.passed != c.ran || c.skipped+c.failed != 0 {
			failure = errors.Join(failure, fmt.Errorf("%s: incomplete or unsuccessful tests", p))
		}
	}
	return failure
}
