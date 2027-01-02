package huiju

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestFaceStatusByOperation(t *testing.T) {
	f := newFixtureGateway(t)
	data := func(status, used, biz, code string) string {
		b, _ := json.Marshal(map[string]string{"mch_order_no": "FACE_ORDER", "face_trx_no": "TX", "status": status, "used_status": used, "used_biz_type": biz, "err_code": code})
		return string(b)
	}
	var response []byte
	calls := 0
	c, err := f.client.WithTransport(queryFixtureTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		var env map[string]string
		if r.URL.Path != "/user" || json.NewDecoder(r.Body).Decode(&env) != nil || env["method"] != MethodFaceQuery || env["data"] != `{"mch_order_no":"FACE_ORDER"}` {
			t.Fatal("face query sent extra information")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(response)), Request: r}, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	for _, state := range []string{"100", "101", "102", "107", "108", "205", "other"} {
		raw := data(state, "0", "", "")
		response = f.sign(t, raw, map[string]string{"resp_code": "SUCCESS"})
		r, err := c.FaceQueryDetail(t.Context(), "FACE_ORDER", "TX")
		valid := state == "100" || state == "101" || state == "102" || state == "107" || state == "108"
		if (err == nil) != valid || (r != nil && r.Usable()) != (state == "100") {
			t.Error("unexpected query", state, err)
		}
		notice := f.sign(t, raw, map[string]string{"method": MethodFaceCallback})
		r, err = c.VerifyFaceCallbackDetail(t.Context(), notice, "FACE_ORDER", "TX")
		valid = state == "100" || state == "101" || state == "102"
		if (err == nil) != valid || (r != nil && r.Usable()) != (state == "100") {
			t.Error("unexpected notification", state, err)
		}
	}
	for _, biz := range []string{"FASTPAY_SIGN", "FASTPAY_PAY"} {
		notice := f.sign(t, data("100", "1", biz, "0"), map[string]string{"method": MethodFaceCallback})
		r, err := c.VerifyFaceCallbackDetail(t.Context(), notice, "FACE_ORDER", "TX")
		if err != nil || r.Usable() || r.UsedBizType != biz {
			t.Error("already used verification", err)
		}
	}
	for _, bad := range []string{data("100", "0", "", "1001"), data("100", "1", "unknown", "0"), data("100", "2", "", "0"), strings.Replace(data("100", "0", "", "0"), "TX", strings.Repeat("X", 51), 1)} {
		if _, err := c.VerifyFaceCallbackDetail(t.Context(), f.sign(t, bad, map[string]string{"method": MethodFaceCallback}), "FACE_ORDER", "TX"); err == nil {
			t.Error("invalid verification")
		}
	}
	notice := f.sign(t, data("100", "0", "", "0"), map[string]string{"method": MethodFaceCallback})
	if _, err := c.VerifyFaceCallbackDetail(t.Context(), notice, "OTHER", "TX"); !errors.Is(err, ErrIdentity) {
		t.Error("wrong order accepted")
	}
	if _, err := c.VerifyFaceCallbackDetail(t.Context(), notice, "FACE_ORDER", "OTHER"); !errors.Is(err, ErrIdentity) {
		t.Error("wrong face ID accepted")
	}
	response = f.sign(t, data("100", "0", "", "0"), map[string]string{"resp_code": "SUCCESS"})
	if _, err := c.FaceQueryDetail(t.Context(), "FACE_ORDER", "OTHER"); !errors.Is(err, ErrIdentity) {
		t.Error("wrong face query accepted")
	}
	response = f.sign(t, "{}", map[string]string{"resp_code": "FAIL", "biz_code": "private-response"})
	if _, err := c.FaceQuery(t.Context(), "FACE_ORDER"); err == nil || strings.Contains(err.Error(), "private-response") {
		t.Error("exposed response")
	}
	if _, err := c.FaceQueryDetail(t.Context(), "FACE_ORDER", ""); !errors.Is(err, ErrInput) || calls != 9 {
		t.Fatal("empty reference was sent")
	}
}

func TestValidateFaceApply(t *testing.T) {
	x := FaceApplyRequest{OrderNo: "FACE", Name: "demo-name", IDNo: strings.Repeat("1", 17) + "X", ReturnURL: "https://example.invalid/face", CallbackURL: "https://example.invalid/notify?source=demo"}
	for _, source := range []string{"", "app", "browser", "xcx"} {
		x.Source = source
		if err := ValidateFaceApply(x); err != nil {
			t.Error(err)
		}
	}
	b, err := json.Marshal(x)
	if err != nil || bytes.Contains(b, []byte(x.Name)) || bytes.Contains(b, []byte(x.IDNo)) {
		t.Fatal("exposed identity")
	}
	for _, change := range []func(*FaceApplyRequest){
		func(v *FaceApplyRequest) { v.Name = " " }, func(v *FaceApplyRequest) { v.Name = strings.Repeat("字", 31) },
		func(v *FaceApplyRequest) { v.IDNo = strings.Repeat("a", 18) }, func(v *FaceApplyRequest) { v.OrderNo = strings.Repeat("O", 51) },
		func(v *FaceApplyRequest) { v.ReturnURL += "?test=1" }, func(v *FaceApplyRequest) { v.ReturnURL += "?" },
		func(v *FaceApplyRequest) { v.CallbackURL = "https://example.invalid/notify#" }, func(v *FaceApplyRequest) { v.Source = "unknown" },
	} {
		item := x
		change(&item)
		if err := ValidateFaceApply(item); err == nil {
			t.Fatal("invalid face data")
		}
	}
}
