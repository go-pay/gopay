package gopay

import (
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"testing"
)

type bodyMapFailingWriter struct{}

func (bodyMapFailingWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }

type bodyMapFakeEncoder struct {
	startError bool
	endError   bool
	encodeErr  bool
}

func (e bodyMapFakeEncoder) EncodeToken(token xml.Token) error {
	if _, ok := token.(xml.EndElement); ok && e.endError {
		return errors.New("end token failed")
	}
	if _, ok := token.(xml.StartElement); ok && e.startError {
		return errors.New("start token failed")
	}
	return nil
}

func (e bodyMapFakeEncoder) Encode(any) error {
	if e.encodeErr {
		return errors.New("encode failed")
	}
	return nil
}

func TestBodyMapCoverageBoundaries(t *testing.T) {
	var nilMap BodyMap
	if got := nilMap.Set("key", "value"); got != nil {
		t.Fatalf("nil Set returned %#v", got)
	}
	if got := nilMap.SetBodyMap("key", func(b BodyMap) { b.Set("nested", "value") }); got != nil {
		t.Fatalf("nil SetBodyMap returned %#v", got)
	}
	if got := nilMap.SetFormFile("file", &File{Name: "fixture", Content: []byte("body")}); got != nil {
		t.Fatalf("nil SetFormFile returned %#v", got)
	}
	if nilMap.Get("missing") != "" || nilMap.GetAny("missing") != nil {
		t.Fatal("nil getters returned a value")
	}
	nilMap.Remove("missing")
	nilMap.Reset()
	if nilMap.JsonBody() != "" || nilMap.EncodeWeChatSignParams("key") != "" || nilMap.EncodeAliPaySignParams() != "" || nilMap.EncodeURLParams() != "" {
		t.Fatal("nil encoders returned a value")
	}
	var invalidTarget *struct{}
	if err := nilMap.Unmarshal(invalidTarget); err == nil {
		t.Fatal("nil map should not unmarshal into an invalid target")
	}

	bm := BodyMap{}
	bm.SetFormFile("file", &File{Name: "fixture", Content: []byte("body")})
	bm.Set("text", "value").Set("integer", 42).Set("empty", "").Set("nil", nil)
	if bm.Get("text") != "value" || bm.GetString("integer") != "42" || bm.GetString("nil") != "" || bm.GetString("missing") != "" {
		t.Fatalf("unexpected getters: %#v", bm)
	}
	if _, ok := bm.GetAny("file").(*File); !ok {
		t.Fatal("file was not retained")
	}
	bm.Remove("missing")
	bm.Remove("empty")
	if bm.GetString("empty") != "" {
		t.Fatal("removed value is still present")
	}
	if bm.JsonBody() == "" {
		t.Fatal("valid map did not marshal")
	}
	if (BodyMap{"bad": func() {}}).JsonBody() != "" {
		t.Fatal("marshal error was not suppressed")
	}
	if got := (BodyMap{"bad": func() {}}).GetString("bad"); got != "" {
		t.Fatalf("marshal error was not suppressed by GetString: %q", got)
	}
	var decoded struct {
		Text string `json:"text"`
	}
	if err := bm.Unmarshal(&decoded); err != nil || decoded.Text != "value" {
		t.Fatalf("unmarshal failed: value=%#v err=%v", decoded, err)
	}
	if err := (BodyMap{"bad": func() {}}).Unmarshal(&decoded); err == nil {
		t.Fatal("marshal error was not returned")
	}

	if got := bm.EncodeWeChatSignParams("secret"); !strings.Contains(got, "key=secret") || strings.Contains(got, "empty=") {
		t.Fatalf("unexpected WeChat params: %q", got)
	}
	if got := bm.EncodeAliPaySignParams(); !strings.Contains(got, "text=value") || !strings.Contains(got, "file=") {
		t.Fatalf("unexpected AliPay params: %q", got)
	}
	if got := (BodyMap{"a b": "x+y"}).EncodeURLParams(); got != "a+b=x%2By" {
		t.Fatalf("unexpected URL params: %q", got)
	}
	if got := (BodyMap{"empty": ""}).EncodeAliPaySignParams(); got != "" {
		t.Fatalf("empty AliPay params: %q", got)
	}
	if got := (BodyMap{"empty": ""}).EncodeURLParams(); got != "" {
		t.Fatalf("empty URL params: %q", got)
	}

	if err := (BodyMap{}).CheckEmptyError("missing"); err == nil {
		t.Fatal("missing parameter was accepted")
	}
	if err := (BodyMap{"present": "value"}).CheckEmptyError("present"); err != nil {
		t.Fatal(err)
	}
	if err := (BodyMap{}).CheckNotAllEmptyError("a", "b"); err == nil {
		t.Fatal("all empty parameters were accepted")
	}
	if err := (BodyMap{"a": "value"}).CheckNotAllEmptyError("a", "b"); err != nil {
		t.Fatal(err)
	}
	if err := (BodyMap{"a": "value", "b": "value"}).CheckNotAllEmptyError("a", "b"); err != nil {
		t.Fatal(err)
	}
	if err := nilMap.CheckEmptyError("missing"); err == nil || err.Error() != "BodyMap is nil" {
		t.Fatal("nil CheckEmptyError did not report nil map")
	}
	if err := nilMap.CheckNotAllEmptyError("missing"); err == nil || err.Error() != "BodyMap is nil" {
		t.Fatal("nil CheckNotAllEmptyError did not report nil map")
	}

	called := 0
	bm.Range(func(key string, value any) bool {
		called++
		return false
	})
	if called != 1 {
		t.Fatalf("Range callback count=%d", called)
	}
	var empty BodyMap
	empty.Range(func(string, any) bool { t.Fatal("nil map should not iterate"); return true })
}

func TestBodyMapXMLCoverageBoundaries(t *testing.T) {
	if err := (BodyMap{"text": "value"}).marshalXML(bodyMapFakeEncoder{startError: true}, xml.StartElement{}); err == nil {
		t.Fatal("start token error was not returned")
	}
	if err := (BodyMap{"text": "value"}).marshalXML(bodyMapFakeEncoder{encodeErr: true}, xml.StartElement{}); err != nil {
		t.Fatalf("element encoding error should be ignored: %v", err)
	}
	if err := (BodyMap{"text": "value"}).marshalXML(bodyMapFakeEncoder{endError: true}, xml.StartElement{}); err == nil {
		t.Fatal("end token error was not returned")
	}
	if data, err := xml.Marshal(BodyMap{}); err != nil || string(data) != "" {
		t.Fatalf("empty XML: %q %v", data, err)
	}
	data, err := xml.Marshal(BodyMap{"text": "value", "empty": ""})
	if err != nil || !strings.Contains(string(data), "value") {
		t.Fatalf("valid XML: %q %v", data, err)
	}
	encoder := xml.NewEncoder(bodyMapFailingWriter{})
	if err := encoder.Encode(BodyMap{"text": "value"}); err == nil {
		t.Fatal("failing XML writer was accepted")
	}

	got := make(BodyMap)
	if err := xml.Unmarshal([]byte(`<xml><text><![CDATA[value]]></text></xml>`), &got); err != nil || got.Get("text") != "value" {
		t.Fatalf("valid XML unmarshal: %#v %v", got, err)
	}
	if err := xml.Unmarshal([]byte(`<xml><text>`), &got); err == nil {
		t.Fatal("invalid XML was accepted")
	}
	if err := (&got).UnmarshalXML(xml.NewDecoder(strings.NewReader("")), xml.StartElement{}); !errors.Is(err, io.EOF) && err != nil {
		t.Fatalf("unexpected direct XML error: %v", err)
	}
}
