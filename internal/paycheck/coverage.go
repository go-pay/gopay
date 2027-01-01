package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
)

// Go prints percentages rounded to one decimal place. Check the actual
// statement count and execution counter for every block instead.
var coverageBlock = regexp.MustCompile(`^([A-Za-z0-9_./-]+\.go):([1-9][0-9]{0,8})\.([1-9][0-9]{0,8}),([1-9][0-9]{0,8})\.([1-9][0-9]{0,8}) ([0-9]+) ([0-9]+)$`)

func checkCoverage(filename string, paths []string, w io.Writer) error {
	data, err := os.ReadFile(filename)
	if err != nil || len(paths) == 0 || !bytes.HasSuffix(data, []byte("\n")) {
		return errors.New("missing or incomplete coverage profile")
	}
	header, rest, _ := strings.Cut(string(data), "\n")
	if strings.TrimSuffix(header, "\r") != "mode: atomic" {
		return errors.New("expected atomic coverage profile")
	}
	totals := make(map[string]uint64, len(paths))
	for _, p := range paths {
		name := packageImportPath(p)
		if _, ok := totals[name]; ok {
			return errors.New("duplicate coverage package")
		}
		totals[name] = 0
	}
	seen := make(map[string]bool)
	for line := range strings.Lines(rest) {
		row := strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
		m := coverageBlock.FindStringSubmatch(row)
		if m == nil {
			return errors.New("invalid coverage record")
		}
		pos, _, _ := strings.Cut(row, " ")
		name := path.Dir(m[1])
		if _, ok := totals[name]; !ok || path.Clean(m[1]) != m[1] || seen[pos] {
			return errors.New("unexpected or duplicate coverage block")
		}
		seen[pos] = true
		start, _ := strconv.Atoi(m[2])
		col, _ := strconv.Atoi(m[3])
		end, _ := strconv.Atoi(m[4])
		last, _ := strconv.Atoi(m[5])
		n, errN := strconv.ParseUint(m[6], 10, 32)
		hits, errHits := strconv.ParseUint(m[7], 10, 32)
		if errN != nil || errHits != nil || end < start || end == start && last < col {
			return errors.New("invalid coverage range or counter")
		}
		if n > 0 && hits == 0 {
			return fmt.Errorf("%s: %d uncovered statements", pos, n)
		}
		totals[name] += n
	}
	for _, p := range paths {
		n := totals[packageImportPath(p)]
		if n == 0 {
			return fmt.Errorf("%s: no statements in coverage profile", p)
		}
		if _, err := fmt.Fprintf(w, "coverage %s statements=%d uncovered=0\n", p, n); err != nil {
			return errors.New("cannot write coverage report")
		}
	}
	return nil
}
