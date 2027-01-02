package yeepay

import "testing"

func FuzzDecodeEnvelopeNoPanic(f *testing.F) {
	for _, seed := range []string{`{"result":{}}`, `{"state":"FAILURE"}`, `{`, `null`, `[]`} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(_ *testing.T, raw []byte) {
		_, _ = decodeEnvelope(raw)
	})
}
