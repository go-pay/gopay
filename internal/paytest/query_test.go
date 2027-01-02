package paytest

import (
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"testing"
)

func TestFixtureSignerHasSeparateKeys(t *testing.T) {
	keys := NewKeys(t)
	const data = "synthetic"
	sum := sha256.Sum256([]byte(data))
	for _, wrong := range []bool{false, true} {
		text := keys.SignSHA256(t, data, base64.RawURLEncoding, wrong)
		b, err := base64.RawURLEncoding.DecodeString(text)
		if err != nil {
			t.Fatal(err)
		}
		if err := rsa.VerifyPKCS1v15(&keys.Platform.PublicKey, crypto.SHA256, sum[:], b); (err != nil) != wrong {
			t.Fatal("signer separation failed")
		}
	}
}

func TestFixturesChangeOneCondition(t *testing.T) {
	original := Query{Merchant: "M", Order: "O", Transaction: "TX", Amount: "1.23", Status: "SUCCESS"}
	cfg := Contract{Original: original, Failed: "FAILED", Pending: "PENDING", OtherAmount: "1.24"}
	names := map[string]bool{}
	seen := map[Case]bool{}
	for _, tc := range scenarios(cfg) {
		if names[tc.name] {
			t.Error("duplicate scenario", tc.name)
		}
		names[tc.name] = true
		if tc.change == nil {
			continue
		}
		v := Case{Query: original}
		tc.change(&v)
		if v == (Case{Query: original}) || seen[v] {
			t.Error("indistinguishable scenario", tc.name)
		}
		seen[v] = true
	}
	for _, k := range []string{"success", "pending", "failed", "wrong merchant", "wrong order", "wrong amount", "missing signature", "invalid signature", "duplicate field", "redirect", "oversized", "timeout", "transport error", "canceled"} {
		if !names[k] {
			t.Error("missing safety check", k)
		}
	}
}
