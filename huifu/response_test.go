package huifu

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/huifurepo/bspay-go-sdk/BsPaySdk"
)

type responseFixture struct {
	*Client
	config Config
	signer *BsPaySdk.MerchSysConfig
}

func newResponseFixture(t *testing.T) responseFixture {
	t.Helper()
	_, _, private, merchantPublic, platform, public := huifuFixtureKeys(t)
	cfg := Config{SysID: "SYSTEM", ProductID: "PRODUCT", RsaMerchantPrivateKey: private, RsaHuifuPublicKey: public}
	c, err := NewClient(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return responseFixture{c, cfg, &BsPaySdk.MerchSysConfig{RsaMerchPrivateKey: platform, RsaHuifuPublicKey: merchantPublic}}
}
func (f responseFixture) sign(t *testing.T, data string) string {
	t.Helper()
	s, err := BsPaySdk.Sign(data, f.signer)
	if err != nil {
		t.Fatal(err)
	}
	return s
}
func (f responseFixture) reply(t *testing.T, data string) []byte {
	t.Helper()
	return []byte(`{"sys_id":"SYSTEM","product_id":"PRODUCT","sign":"` + f.sign(t, data) + `","data":` + data + `}`)
}

func TestVerifiedResponseChecksSignedIdentity(t *testing.T) {
	f := newResponseFixture(t)
	valid := string(f.reply(t, `{"resp_code":"00000000","huifu_id":"STORE"}`))
	if _, err := f.VerifyResponse([]byte(valid)); err != nil {
		t.Fatal(err)
	}
	for _, fragment := range []string{`"sys_id":null`, `"sys_id":123`, `"sys_id":""`, `"SYS_ID":"OTHER"`, `"sys_id":"OTHER"`} {
		if r, err := f.VerifyResponse([]byte(strings.Replace(valid, `"sys_id":"SYSTEM"`, fragment, 1))); r != nil || err == nil {
			t.Error("invalid outer system field accepted")
		}
	}
	for _, data := range []string{
		`{"sys_id":"OTHER"}`, `{"product_id":"OTHER"}`, `{"product_id":null}`, `{"huifu_id":1}`, `{"huifu_id":null}`, `{"huifu_id":""}`,
		`{"huifu_id":"STORE","huifu_id":"OTHER"}`, `{"huifu_id":"STORE","product_id":"PRODUCT","product_Id":"OTHER"}`,
	} {
		if r, err := f.VerifyResponse(f.reply(t, data)); r != nil || err == nil {
			t.Error("valid signature hid invalid identity")
		}
	}
}

func TestExecuteBindsEchoedFields(t *testing.T) {
	f := newResponseFixture(t)
	want := map[string]string{"req_seq_id": "REQ", "req_date": "20261201", "huifu_id": "STORE", "org_req_seq_id": "ORDER", "org_hf_seq_id": "ORG", "org_req_date": "20261101", "ord_amt": "1.20", "trans_amt": "3.75"}
	body := `{"req_seq_id":"REQ","req_date":"20261201","huifu_id":"STORE","org_req_seq_id":"ORDER","org_hf_seq_id":"ORG","org_req_date":"20261101","ord_amt":1.200,"trans_amt":"3.75","resp_code":"00000000"}`
	raw := f.reply(t, body)
	f.SetHttpClient(&http.Client{Transport: huifuRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(raw))), Request: r}, nil
	})})
	if r, err := f.Execute(t.Context(), ScanpayRefundPath, want); err != nil || !r.IsAccepted() {
		t.Fatal(err)
	}
	for _, change := range [][2]string{
		{"REQ", "OTHER"}, {"20261201", "20261202"}, {"STORE", "SHOP"}, {"ORDER", "PAY"}, {"ORG", "NEW"}, {"20261101", "20261102"},
		{"1.200", "1.201"}, {"1.200", "null"}, {"1.200", "1.2e0"}, {`"3.75"`, `"3.76"`}, {`"3.75"`, `"3.7x"`}, {`"REQ"`, `null`}, {"req_seq_id", "REQ_SEQ_ID"},
	} {
		raw = f.reply(t, strings.Replace(body, change[0], change[1], 1))
		if r, err := f.Execute(t.Context(), ScanpayRefundPath, want); err == nil || r != nil {
			t.Errorf("wrong echo accepted at %q", change[0])
		}
	}
}

// 使用独立的 BSPay 角色验签客户端请求，并返回平台签署的原始响应。
func (f responseFixture) withGateway(t *testing.T, path, reply string, inspect func(map[string]any)) *Client {
	t.Helper()
	raw := f.reply(t, reply)
	calls := 0
	c, err := f.WithHttpClient(&http.Client{Transport: huifuRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		var outer struct {
			SysID   string          `json:"sys_id"`
			Product string          `json:"product_id"`
			Sign    string          `json:"sign"`
			Data    json.RawMessage `json:"data"`
		}
		if r.Method != "POST" || r.URL.String() != TestBaseURL+path || json.NewDecoder(r.Body).Decode(&outer) != nil ||
			outer.Product != "PRODUCT" || outer.SysID != "SYSTEM" {
			t.Fatal("unexpected route or envelope")
		}
		if ok, err := BsPaySdk.SignVerify(outer.Sign, string(outer.Data), f.signer); err != nil || !ok {
			t.Fatal("BSPay rejected signature")
		}
		var fields map[string]any
		if json.Unmarshal(outer.Data, &fields) != nil {
			t.Fatal("invalid request JSON")
		}
		if inspect != nil {
			inspect(fields)
		}
		return &http.Response{Request: r, StatusCode: 200, Body: io.NopCloser(bytes.NewReader(raw))}, nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if calls != 1 {
			t.Errorf("gateway calls %d", calls)
		}
	})
	return c
}
