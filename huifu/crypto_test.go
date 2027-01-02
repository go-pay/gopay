package huifu

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/huifurepo/bspay-go-sdk/BsPaySdk"
)

func TestNewClientValidatesKeys(t *testing.T) {
	merchant, platform, private, _, _, public := huifuFixtureKeys(t)
	keys, err := BsPaySdk.GenerateSm2KeyPair()
	if err != nil {
		t.Fatal(err)
	}
	other, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ecPriv, err := x509.MarshalPKCS8PrivateKey(other)
	if err != nil {
		t.Fatal(err)
	}
	ecPub, err := x509.MarshalPKIXPublicKey(&other.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	rsaCfg := Config{SysID: "SYS", ProductID: "PROD", RsaMerchantPrivateKey: private, RsaHuifuPublicKey: public}
	smCfg := Config{SysID: "SYS", ProductID: "PROD", SignType: "SM2", Sm2MerchantPrivateKey: keys.PrivateKey, Sm2HuifuPublicKey: keys.PublicKey}
	for _, cfg := range []Config{
		{SysID: "SYS", ProductID: "PROD", RsaMerchantPrivateKey: "do-not-log", RsaHuifuPublicKey: public},
		{SysID: "SYS", ProductID: "PROD", RsaMerchantPrivateKey: private, RsaHuifuPublicKey: "do-not-log"},
		{SysID: "SYS", ProductID: "PROD", SignType: "SM2", Sm2MerchantPrivateKey: "do-not-log", Sm2HuifuPublicKey: keys.PublicKey},
		{SysID: "SYS", ProductID: "PROD", SignType: "SM2", Sm2MerchantPrivateKey: keys.PrivateKey, Sm2HuifuPublicKey: "do-not-log"},
		{SysID: "SYS", ProductID: "PROD", SignType: "SM2", Sm2MerchantPrivateKey: base64.StdEncoding.EncodeToString(ecPriv), Sm2HuifuPublicKey: keys.PublicKey},
		{SysID: "SYS", ProductID: "PROD", SignType: "SM2", Sm2MerchantPrivateKey: keys.PrivateKey, Sm2HuifuPublicKey: base64.StdEncoding.EncodeToString(ecPub)},
	} {
		if c, err := NewClient(cfg); c != nil || err == nil || strings.Contains(err.Error(), "do-not-log") {
			t.Fatal("client accepted an invalid key or exposed its content")
		}
	}
	pemCfg := rsaCfg
	pemCfg.RsaMerchantPrivateKey = string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(merchant)}))
	pemCfg.RsaHuifuPublicKey = string(pem.EncodeToMemory(&pem.Block{Type: "RSA PUBLIC KEY", Bytes: x509.MarshalPKCS1PublicKey(&platform.PublicKey)}))
	for _, cfg := range []Config{rsaCfg, pemCfg, smCfg} {
		if _, err := NewClient(cfg); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSM2OfficialSDKRoundTrip(t *testing.T) {
	merchant, err := BsPaySdk.GenerateSm2KeyPair()
	if err != nil {
		t.Fatal(err)
	}
	platform, err := BsPaySdk.GenerateSm2KeyPair()
	if err != nil {
		t.Fatal(err)
	}
	official := &BsPaySdk.MerchSysConfig{SignType: BsPaySdk.SIGN_TYPE_SM2, Sm2MerchPrivateKey: platform.PrivateKey, Sm2HuifuPublicKey: merchant.PublicKey}
	const data = `{"req_seq_id":"DEMO","resp_code":"00000000","trans_amt":"0.01"}`
	sign, err := BsPaySdk.Sign(data, official)
	if err != nil {
		t.Fatal(err)
	}
	client, err := NewClient(Config{SysID: "SYS", ProductID: "PROD", SignType: "SM2", Sm2MerchantPrivateKey: merchant.PrivateKey, Sm2HuifuPublicKey: platform.PublicKey,
		HTTPClient: &http.Client{Transport: huifuRoundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.Header.Get("signType") != "SM2" {
				t.Error("missing SM2 header")
			}
			defer r.Body.Close()
			var req struct {
				Data json.RawMessage
				Sign string
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				return nil, err
			}
			if ok, err := BsPaySdk.SignVerify(req.Sign, string(req.Data), official); !ok || err != nil {
				t.Error("official SDK did not verify request")
			}
			body := `{"data":` + data + `,"sign":"` + sign + `"}`
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
		})}})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := client.Execute(context.Background(), JSPayPath, map[string]any{"req_seq_id": "DEMO", "trans_amt": "0.01", "goods_desc": "商品<1>&2"})
			if err != nil || !res.IsAccepted() {
				t.Errorf("official response rejected: %v", err)
			}
		}()
	}
	wg.Wait()
	for _, bad := range []string{"SECRET", "", sign + "00"} {
		if err := client.VerifyDataSignature([]byte(data), bad); err == nil || strings.Contains(err.Error(), "SECRET") {
			t.Fatal("invalid SM2 signature accepted or exposed")
		}
	}
	if err := client.VerifyDataSignature([]byte(strings.Replace(data, "0.01", "0.02", 1)), sign); err == nil {
		t.Fatal("changed amount accepted")
	}
}
