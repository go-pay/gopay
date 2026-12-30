package huifu

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/huifurepo/bspay-go-sdk/BsPaySdk"
)

type invalidRequest struct{}

func (invalidRequest) MarshalJSON() ([]byte, error) { return nil, errors.New("fixture-private-detail") }

func TestRequestRejectsAmbiguousFieldsBeforeTransport(t *testing.T) {
	_, _, private, _, _, public := huifuFixtureKeys(t)
	calls := 0
	c, err := NewClient(Config{ProductID: "PRODUCT", SysID: "SYSTEM", RsaMerchantPrivateKey: private, RsaHuifuPublicKey: public,
		HTTPClient: &http.Client{Transport: huifuRoundTripFunc(func(*http.Request) (*http.Response, error) { calls++; return nil, errors.New("should not send") })}})
	if err != nil {
		t.Fatal(err)
	}
	for i, payload := range []any{
		map[string]any(nil), []int{1}, invalidRequest{},
		json.RawMessage(`{"req_seq_id":"X","req_\u0073eq_id":"Y"}`),
		json.RawMessage(`{"nested":{"k":1,"K":2}}`),
		map[string]any{"extend_infos": "nested"},
		map[string]any{"huifu_id": "A", "extend_infos": map[string]string{"huifu_id": "B"}},
		map[string]any{"req_seq_id": "A", "extend_infos": map[string]any{"REQ_SEQ_ID": "B"}},
		map[string]any{"trans_amt": "0.01", "extend_infos": map[string]string{"trans_amt": "1.00"}},
		map[string]any{"extend_infos": map[string]any{"extend_infos": map[string]any{}}},
		map[string]any{"extend_infos": map[string]any{"product_id": "OTHER"}},
		map[string]any{"extend_infos": map[string]any{"sign": "SECRET"}},
		map[string]any{"extend_infos": map[string]any{"sys_id": "OTHER"}},
		map[string]any{"extend_infos": map[string]any{"huifu_id": "OTHER"}},
		map[string]any{"extend_infos": map[string]any{"req_seq_id": "OTHER"}},
		map[string]any{"extend_infos": map[string]any{"org_req_seq_id": "OTHER"}},
		map[string]any{"org_req_date": "20261101", "extend_infos": map[string]any{"org_req_seq_id": "A", "org_party_order_id": "B"}},
		map[string]any{"extend_infos": map[string]any{"ord_amt": "0.01"}},
		map[string]any{"extend_infos": map[string]any{"trans_amt": "0.01"}},
		map[string]any{"extend_infos": map[string]any{"": "empty"}},
		map[string]any{"sys_id": "OTHER"}, map[string]any{"sign": "SECRET"},
		map[string]any{"huifu_id": "A", "HUIFU_ID": "A"},
	} {
		before := calls
		r, err := c.Execute(t.Context(), JSPayPath, payload)
		if err == nil || r != nil || calls != before || strings.Contains(err.Error(), "fixture-private-detail") {
			t.Errorf("case %d reached transport or exposed input", i)
		}
	}
}

func TestBuildRequestPreservesPayloadAndLiteralEscapes(t *testing.T) {
	_, _, private, merchantPublic, platform, public := huifuFixtureKeys(t)
	official := &BsPaySdk.MerchSysConfig{RsaMerchPrivateKey: platform, RsaHuifuPublicKey: merchantPublic}
	c, err := NewClient(Config{SysID: "SYSTEM", ProductID: "PRODUCT", RsaMerchantPrivateKey: private, RsaHuifuPublicKey: public})
	if err != nil {
		t.Fatal(err)
	}
	const description = `商品 <1>&2 \u0026`
	extra := map[string]any{"goods_desc": description, "nested": map[string]any{"channel": "wx"}, "optional": nil}
	body := map[string]any{"huifu_id": "MERCHANT", "trans_amt": json.Number("1.230"), "req_seq_id": "DEMO", "extend_infos": extra}
	before, _ := json.Marshal(body)
	req, err := c.BuildRequest(t.Context(), JSPayPath, body)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(body)
	if string(before) != string(after) {
		t.Fatal("modified caller data")
	}
	extra["nested"].(map[string]any)["channel"] = "changed"
	defer req.Body.Close()
	var envelope struct {
		Data json.RawMessage
		Sign string
	}
	if err := json.NewDecoder(req.Body).Decode(&envelope); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(envelope.Data), `"goods_desc":"商品 <1>&2 \\u0026"`) || !strings.Contains(string(envelope.Data), `"trans_amt":1.230`) || !strings.Contains(string(envelope.Data), `"channel":"wx"`) || strings.Contains(string(envelope.Data), "optional") || strings.Contains(string(envelope.Data), "extend_infos") {
		t.Fatal("request data changed")
	}
	if ok, err := BsPaySdk.SignVerify(envelope.Sign, string(envelope.Data), official); err != nil || !ok {
		t.Fatal("official verifier rejected literal request")
	}
	for _, pair := range [][2]string{
		{`{"goods_desc":"<&>"}`, `{"goods_desc":"\u003c\u0026\u003e"}`},
		{`{"goods_desc":"\u0026"}`, `{"goods_desc":"\u0026"}`},
		{`{"goods_desc":"\\u0026"}`, `{"goods_desc":"\\u0026"}`},
		{`{"goods_desc":"\\u0026 &"}`, `{"goods_desc":"\\u0026 \u0026"}`},
	} {
		sign, err := BsPaySdk.Sign(pair[0], official)
		if err != nil {
			t.Fatal(err)
		}
		raw := []byte(`{"sign":"` + sign + `","data":` + pair[1] + `}`)
		r, err := c.VerifyResponse(raw)
		if err != nil || string(r.DataRaw) != pair[1] {
			t.Fatalf("lost exact signature source: %v", err)
		}
	}
	sign, err := BsPaySdk.Sign(`{"goods_desc":"&"}`, official)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.VerifyDataSignature([]byte(`{"goods_desc":"\\u0026"}`), sign); err == nil {
		t.Fatal("literal was normalized")
	}
}

func TestBuildRequestBounds(t *testing.T) {
	_, _, private, _, _, public := huifuFixtureKeys(t)
	c, err := NewClient(Config{SysID: "SYS", ProductID: "P", RsaMerchantPrivateKey: private, RsaHuifuPublicKey: public})
	if err != nil {
		t.Fatal(err)
	}
	cyclic := map[string]any{}
	cyclic["self"] = cyclic
	for _, payload := range []any{cyclic, nil, map[string]any{"x": strings.Repeat("x", MaxRequestBody)}, map[string]any{"x": strings.Repeat("x", MaxRequestBody-10)}} {
		if r, err := c.BuildRequest(t.Context(), JSPayPath, payload); r != nil || err == nil {
			t.Fatal("invalid request accepted")
		}
	}
	if r, err := c.BuildRequest(nil, JSPayPath, map[string]any{"id": "x"}); r != nil || err == nil {
		t.Fatal("nil context")
	}
}

func TestOfficialOriginalOrderExtensions(t *testing.T) {
	cases := []struct {
		request any
		key     string
	}{
		{ScanpayRefundRequest{ReqDate: "20261102", ReqSeqId: "RF", HuifuId: "DEMO", OrdAmt: "1.00", OrgReqDate: "20261101", ExtendInfos: map[string]any{"org_req_seq_id": "ORDER"}}, "org_req_seq_id"},
		{ScanpayCloseRequest{ReqDate: "20261102", ReqSeqId: "CLOSE", HuifuId: "DEMO", OrgReqDate: "20261101", ExtendInfos: map[string]any{"org_hf_seq_id": "ORDER"}}, "org_hf_seq_id"},
	}
	for _, tc := range cases {
		data, err := requestMap(tc.request)
		if err != nil || data[tc.key] != "ORDER" || data["extend_infos"] != nil {
			t.Fatalf("lost official original order field: %v", err)
		}
	}
}
