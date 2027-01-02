package huifu

import (
	"net/http"
	"testing"

	"github.com/huifurepo/bspay-go-sdk/BsPaySdk"
)

func FuzzHuifuResponseNoPanic(f *testing.F) {
	_, _, merchant, _, platform, public := huifuFixtureKeys(f)
	client, err := NewClient(Config{SysID: "SYSTEM", ProductID: "PRODUCT", RsaMerchantPrivateKey: merchant, RsaHuifuPublicKey: public})
	if err != nil {
		f.Fatal(err)
	}
	signer := &BsPaySdk.MerchSysConfig{RsaMerchPrivateKey: platform}
	// 每个 fuzz worker 都使用自己的临时密钥，语料只保留明文测试数据。
	signed := func(t testing.TB, data string) []byte {
		t.Helper()
		sign, err := BsPaySdk.Sign(data, signer)
		if err != nil {
			t.Fatal(err)
		}
		return []byte(`{"sign":"` + sign + `","data":` + data + `}`)
	}
	const valid = `{"resp_code":"00000000","req_seq_id":"DEMO","trans_amt":1.230}`
	if r, err := client.decodeResponse(http.StatusOK, signed(f, valid)); err != nil || !r.IsAccepted() || r.DataString("trans_amt") != "1.230" {
		f.Fatal("signed seed failed to reach response decoder")
	}
	for _, seed := range []string{`{"sign":"x","data":{}}`, `{"data":null}`, `{`, `[]`, `null`} {
		f.Add(seed, false)
	}
	for _, seed := range []string{valid, `{"huifu_id":null}`, `{"k":"a","k":"b"}`, `[]`, `{}`} {
		f.Add(seed, true)
	}
	f.Fuzz(func(t *testing.T, raw string, sign bool) {
		b := []byte(raw)
		if sign && len(raw) <= 64<<10 {
			b = signed(t, raw)
		}
		r, err := client.decodeResponse(http.StatusOK, b)
		if (err == nil) != (r != nil) {
			t.Fatal("inconsistent response and error")
		}
		if err == nil && (r.Data == nil || r.Sign == "" || string(r.Raw) != string(b)) {
			t.Fatal("incomplete verified response")
		}
	})
}
