package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/doc"
	"go/parser"
	"go/token"
	"io"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

type inventory map[string][]string

type testPackage struct {
	ImportPath, Dir           string
	TestGoFiles, XTestGoFiles []string
}

// 使用当前平台和构建标签下实际入选的 _test.go 文件。无需执行 TestMain 或包初始化。
func requiredTests(paths []string, race bool) (inventory, error) {
	args := []string{"list", "-mod=readonly", "-json=ImportPath,Dir,TestGoFiles,XTestGoFiles"}
	if race {
		args = append(args, "-race")
	}
	for _, p := range paths {
		args = append(args, packageGoPath(p))
	}
	b, err := exec.Command("go", args...).Output()
	if err != nil {
		return nil, errors.New("cannot list selected test files")
	}
	return parseInventory(bytes.NewReader(b), paths)
}

func parseInventory(r io.Reader, paths []string) (inventory, error) {
	tests := make(inventory, len(paths))
	d := json.NewDecoder(r)
	for {
		var pkg testPackage
		if err := d.Decode(&pkg); err != nil {
			if err == io.EOF {
				break
			}
			return nil, errors.New("invalid go list output")
		}
		if _, exists := tests[pkg.ImportPath]; exists {
			return nil, errors.New("duplicate test package")
		}
		names, err := sourceTests(pkg)
		if err != nil {
			return nil, err
		}
		tests[pkg.ImportPath] = names
	}
	if len(paths) == 0 || len(paths) != len(tests) {
		return nil, errors.New("test package selection mismatch")
	}
	for _, path := range paths {
		if len(tests[packageImportPath(path)]) == 0 {
			return nil, fmt.Errorf("%s: no executable tests", path)
		}
	}
	return tests, nil
}

func sourceTests(p testPackage) ([]string, error) {
	var names []string
	for _, file := range slices.Concat(p.TestGoFiles, p.XTestGoFiles) {
		if filepath.Base(file) != file || !strings.HasSuffix(file, "_test.go") {
			return nil, errors.New("invalid test source path")
		}
		f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(p.Dir, file), nil, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			return nil, errors.New("cannot parse test source")
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil {
				continue
			}
			name := fn.Name.Name
			if name == "TestMain" && !ordinaryTestMain(fn) {
				continue
			}
			if testPrefix(name, "Test") || testPrefix(name, "Fuzz") {
				names = append(names, name)
			}
		}
		for _, example := range doc.Examples(f) {
			if example.Output != "" || example.EmptyOutput {
				names = append(names, "Example"+example.Name)
			}
		}
	}
	slices.Sort(names)
	if len(slices.Compact(names)) != len(names) {
		return nil, errors.New("duplicate top-level test name")
	}
	return names, nil
}

// 与 go test 的顶层命名规则相同，排除 Testhelper、Fuzzdata 等普通函数。
func testPrefix(name, prefix string) bool {
	rest, ok := strings.CutPrefix(name, prefix)
	if !ok {
		return false
	}
	r, _ := utf8.DecodeRuneInString(rest)
	return !unicode.IsLower(r)
}

// func TestMain(*testing.T) 是普通测试，func TestMain(*testing.M) 是套件入口。
func ordinaryTestMain(fn *ast.FuncDecl) bool {
	if len(fn.Type.Params.List) != 1 {
		return false
	}
	star, ok := fn.Type.Params.List[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	switch t := star.X.(type) {
	case *ast.SelectorExpr:
		return t.Sel.Name == "T"
	case *ast.Ident:
		return t.Name == "T"
	}
	return false
}
