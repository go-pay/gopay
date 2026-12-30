package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSourceInventory(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"payment_test.go": `package demo
func TestMain(m *testing.M){}
func TestCharge(t *testing.T){}
func Test_Refund(t *testing.T){}
func Test查单(t *testing.T){}
func Testhelper(){}
func FuzzData(f *testing.F){}
func Fuzzer(){}
func (*Client) TestMethod(){}
func ExamplePayment() {
    // Output: ok
}
func ExampleRefund() {
    // Output:
}
func ExampleNotRun(){}
`,
		"query_test.go": `package demo_test
func TestFromConsumer(t *testing.T){}
`,
		"entry_test.go": `package demo
func TestMain(t *T){}
`,
		"broken_test.go": "package;",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	pkg := testPackage{Dir: dir, ImportPath: prefix + "sample", TestGoFiles: []string{"payment_test.go"}, XTestGoFiles: []string{"query_test.go"}}
	b, err := json.Marshal(pkg)
	if err != nil {
		t.Fatal(err)
	}
	got, err := parseInventory(strings.NewReader(string(b)), []string{"sample"})
	want := []string{"ExamplePayment", "ExampleRefund", "FuzzData", "TestCharge", "TestFromConsumer", "Test_Refund", "Test查单"}
	if err != nil || !slices.Equal(got[pkg.ImportPath], want) {
		t.Fatal(got, err)
	}
	for _, raw := range []string{"", "{", string(b) + string(b), `{"ImportPath":"x"}`, strings.Replace(string(b), "payment_test.go", "broken_test.go", 1)} {
		if _, err := parseInventory(strings.NewReader(raw), []string{"sample"}); err == nil {
			t.Error("bad list accepted")
		}
	}
	for _, bad := range [][]string{{"invalid.txt"}, {"../payment_test.go"}, {"query_test.go", "query_test.go"}, {"missing_test.go"}} {
		if _, err := sourceTests(testPackage{Dir: dir, TestGoFiles: bad}); err == nil {
			t.Error("bad source selection")
		}
	}
	names, err := sourceTests(testPackage{Dir: dir, TestGoFiles: []string{"entry_test.go"}})
	if err != nil || !slices.Equal(names, []string{"TestMain"}) {
		t.Error("ordinary TestMain ignored")
	}
}

func TestTestPrefix(t *testing.T) {
	for _, tc := range []struct {
		name string
		ok   bool
	}{{"Test", true}, {"TestCase", true}, {"Test1", true}, {"Test_x", true}, {"Test付款", true}, {"Testing", false}, {"Testé", false}, {"NotTest", false}} {
		if testPrefix(tc.name, "Test") != tc.ok {
			t.Errorf("classification %s", tc.name)
		}
	}
}
