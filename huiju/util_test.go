package huiju

import (
	"bytes"
	"math"
	"strconv"
	"strings"
	"testing"
)

func TestLegacyBodySelection(t *testing.T) {
	if PruneEmpty(nil) != nil || KeepOnly(nil, []string{"x"}) != nil {
		t.Fatal("nil map changed")
	}
	source := BodyMap{"empty": "", "zero": 0, "a": "a", "b": "b"}
	kept := KeepOnly(source, []string{"a", "zero", "missing", "a"})
	if len(kept) != 2 || kept["a"] != "a" || kept["zero"] != 0 {
		t.Fatal("bad whitelist")
	}
	delete(kept, "a")
	if source.Get("a") != "a" {
		t.Fatal("selection mutated the source")
	}
	if len(PruneEmpty(source)) != 3 || source.Get("zero") != "0" {
		t.Fatal("empty and zero confused")
	}
	if _, ok := source["empty"]; ok {
		t.Fatal("empty field retained")
	}
}

func TestLegacyTextAndDate(t *testing.T) {
	const timestamp = "2026-02-28 12:13:14"
	if ParseDateTime(timestamp).Format(TimeLayout) != timestamp || !ParseDateTime("2026-02-29 12:13:14").IsZero() {
		t.Error("unexpected calendar conversion")
	}
	if FormatDateTime("") != "" || FormatDateTime("short") != "" || FormatDateTime("2026-02-28T12:13:14+08:00") != timestamp {
		t.Error("unexpected datetime format")
	}
	if FormatDate("") != "" || FormatDate("2026-02-28T12:13:14Z") != "2026-02-28" {
		t.Error("unexpected date format")
	}
	for _, n := range []int64{math.MinInt64, -1, 0, 1, math.MaxInt64} {
		if s := Int642String(n); s != strconv.FormatInt(n, 10) || String2Int64(s) != n {
			t.Errorf("int64 round trip: %d", n)
		}
	}
	if String2Int("x") != 0 || Int2String(-17) != "-17" || String2Int("-17") != -17 {
		t.Error("unexpected integer conversion")
	}
	if String2Float("12.50") != 12.5 || Float64ToString(12.5) != "12.5" || Float64ToString(12.5, 2) != "12.50" || Float32ToString(2.5) != "2.5" || Float32ToString(2.5, 2) != "2.50" {
		t.Error("decimal display lost precision")
	}
}
func TestLegacyRandomTextAndPadding(t *testing.T) {
	if GetRandomString(0) != "" || GetRandomString(-1) != "" {
		t.Fatal("nonpositive length produced a value")
	}
	if got := GetRandomString(64); len(got) != 64 || strings.Trim(got, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789") != "" {
		t.Fatal("invalid random string")
	}
	if got := randomString(bytes.NewReader([]byte{1}), 2); got != "" {
		t.Fatal("partial random value escaped")
	}
	if got := PKCS7UnPadding(append(bytes.Repeat([]byte{'x'}, 14), 2, 2)); len(got) != 14 || PKCS7UnPadding([]byte{1}) != nil {
		t.Fatal("invalid padding accepted")
	}
}
