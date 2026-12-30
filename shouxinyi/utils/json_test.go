package utils

import (
	"strings"
	"testing"
)

func TestSignatureCanonicalValues(t *testing.T) {
	const payload = `{"z":"end","hmac":"ignore","b":[{"quantity":2,"name":"item","amount":"1.00"},{"nested":{"hmac":"keep","amount":1.230}}],"a":9007199254740993,"c":true,"d":null,"e":""}`
	got, err := GetDelJson(payload, "hmac")
	if err != nil || got != "9007199254740993#1.00#item#2#1.23#keep#true#end#" {
		t.Fatal("number precision or nesting changed", err)
	}
	for _, raw := range []string{`{"a":1,"A":2}`, `{"a":{"f":1,"f":2}}`, `{"a":1e4}`, `{}{}`, `null`, `{"a":` + strings.Repeat("[", 70) + strings.Repeat("]", 70) + "}"} {
		if s, err := GetDelJson(raw, "hmac"); s != "" || err == nil {
			t.Fatal("ambiguous signed fields")
		}
	}
}
