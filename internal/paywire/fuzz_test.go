package paywire

import "testing"

func FuzzJSONBoundaryNoPanic(f *testing.F) {
	for _, seed := range []string{`{}`, `{"a":1}`, `{"a":1,"A":2}`, `[]`, `{`, "\xff"} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(_ *testing.T, raw []byte) {
		_ = Object(raw, Limit)
		var object map[string]any
		_ = DecodeObject(raw, Limit, &object)
	})
}

func FuzzFormBoundaryNoPanic(f *testing.F) {
	for _, seed := range []string{"a=b", "a=b&a=c", "a=%E4%B8%AD", "a", "="} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(_ *testing.T, raw []byte) {
		_, _ = Form(raw)
	})
}
