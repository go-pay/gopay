package huiju

import "testing"

func FuzzRefundInfoNoPanic(f *testing.F) {
	for _, seed := range []string{"[]", `[{}]`, `[{"value":1.00}]`, `[`, `null`, `[1]`} {
		f.Add(seed)
	}
	f.Fuzz(func(_ *testing.T, raw string) {
		_, _ = parseRefundInfo(raw)
	})
}

func FuzzFlexStringNoPanic(f *testing.F) {
	for _, seed := range []string{`"1.00"`, `1.00`, `null`, `-1`, `{}`} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(_ *testing.T, raw []byte) {
		var value FlexString
		_ = value.UnmarshalJSON(raw)
	})
}
