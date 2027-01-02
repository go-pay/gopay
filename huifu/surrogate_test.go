package huifu

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/go-pay/gopay/internal/paywire"
	"github.com/huifurepo/bspay-go-sdk/BsPaySdk"
)

func sampleSurrogate() SurrogateRequest {
	return SurrogateRequest{HuifuID: "SYSTEM", ReqDate: "20261201", ReqSeqID: "REQ", CashAmount: "1.20", PurposeDesc: "测试",
		BankAccountName: "private-name", BankCardNo: "private-card", CertificateNo: "private-document", CardAcctType: "P", CertificateType: "01",
		IntoAcctDateType: "T0", NotifyURL: "https://shop.invalid/payout"}
}

func checkSurrogateCipher(t *testing.T, key *rsa.PrivateKey, data map[string]any) {
	t.Helper()
	for field, want := range map[string]string{"bank_card_no_crypt": "private-card", "certificate_no_crypt": "private-document"} {
		value, ok := data[field].(string)
		if !ok || len(value) > 512 {
			t.Fatal("bad field encryption")
		}
		sealed, err := base64.StdEncoding.Strict().DecodeString(value)
		if err != nil || len(sealed) != key.Size() {
			t.Fatal("bad encrypted size")
		}
		plain, err := rsa.DecryptPKCS1v15(rand.Reader, key, sealed)
		if err != nil || string(plain) != want {
			t.Error("encrypted value mismatch", field)
		}
	}
	if data["bank_card_no"] != nil || data["certificate_no"] != nil || data["bank_account_name"] != "private-name" {
		t.Error("surrogate field names changed")
	}
}

func TestSettlementSurrogate(t *testing.T) {
	f := newResponseFixture(t)
	platform, err := paywire.RSAPrivateKey([]byte(f.signer.RsaMerchPrivateKey))
	if err != nil {
		t.Fatal(err)
	}
	req := sampleSurrogate()
	for _, timing := range []string{"T0", "D1", "T1"} {
		req.IntoAcctDateType = timing
		before := req
		c := f.withGateway(t, "/v2/trade/settlement/surrogate", settlementAck, func(fields map[string]any) {
			checkSurrogateCipher(t, platform, fields)
			if len(fields) != 12 || fields["purpose_desc"] != "测试" || fields["certificate_type"] != "01" || fields["cash_amt"] != "1.20" || fields["into_acct_date_type"] != timing {
				t.Error("wrong surrogate details")
			}
		})
		v, err := c.V2SettlementSurrogate(t.Context(), req)
		if err != nil || v.TransStat != "P" || v.HFSeqID != "HF" || before != req {
			t.Error("surrogate acknowledgement", err)
		}
		safe, _ := json.Marshal([]any{req, req.Original(), v})
		if strings.Contains(string(safe), "private-") {
			t.Fatal("customer details exposed")
		}
	}
	req.CardAcctType, req.BankCode, req.CertificateType = "E", "BANK", ""
	req.Province, req.Area = "001", "002"
	for _, route := range []string{"region", "branch"} {
		if route == "branch" {
			req.Province, req.Area, req.CorrespondentCode = "", "", "BRANCH"
		}
		r, err := f.BuildSurrogateRequest(t.Context(), req)
		if err != nil {
			t.Fatal("valid corporate account rejected", err)
		}
		var v struct{ Data map[string]any }
		raw, err := io.ReadAll(r.Body)
		r.Body.Close()
		if err != nil || json.Unmarshal(raw, &v) != nil || strings.Contains(string(raw), "private-card") || strings.Contains(string(raw), "private-document") {
			t.Fatal("bank details sent in clear")
		}
		if (v.Data["correspondent_code"] != nil) != (route == "branch") || (v.Data["province"] != nil) != (route == "region") || v.Data["certificate_type"] != nil {
			t.Error("routing mismatch")
		}
		checkSurrogateCipher(t, platform, v.Data)
	}
	raw := f.reply(t, strings.Replace(settlementAck, `"hf_seq_id":"HF"`, `"huifu_id":"SYSTEM"`, 1))
	if v, err := f.VerifySettlementAcknowledgement(raw, req.Original()); v != nil || err == nil {
		t.Error("missing mandatory payout serial")
	}
}

func TestSeparateEncryptionPublicKey(t *testing.T) {
	f := newResponseFixture(t)
	_, platform, _, _, _, public := huifuFixtureKeys(t)
	cfg := f.config
	cfg.RsaEncryptPublicKey = "invalid-private-data"
	if _, err := NewClient(cfg); err == nil || strings.Contains(err.Error(), "invalid-private-data") {
		t.Error("invalid encryption profile")
	}
	cfg.RsaEncryptPublicKey = public
	c, err := NewClient(cfg)
	if err != nil {
		t.Fatal(err)
	}
	data, err := c.surrogateFields(t.Context(), sampleSurrogate())
	if err != nil {
		t.Fatal(err)
	}
	checkSurrogateCipher(t, platform, data)
	sm, err := BsPaySdk.GenerateSm2KeyPair()
	if err != nil {
		t.Fatal(err)
	}
	cfg = Config{SysID: "SYSTEM", ProductID: "PRODUCT", SignType: SignTypeSM2, Sm2MerchantPrivateKey: sm.PrivateKey, Sm2HuifuPublicKey: sm.PublicKey}
	c, err = NewClient(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if r, err := c.BuildSurrogateRequest(t.Context(), sampleSurrogate()); r != nil || err == nil {
		t.Error("SM2 signer used as field encryption key")
	}
	cfg.RsaEncryptPublicKey = public
	c, err = NewClient(cfg)
	if err != nil {
		t.Fatal(err)
	}
	r, err := c.BuildSurrogateRequest(t.Context(), sampleSurrogate())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	var wire struct{ Data map[string]any }
	if json.NewDecoder(r.Body).Decode(&wire) != nil || r.Header.Get("signType") != "SM2" {
		t.Fatal("wrong signature mode")
	}
	checkSurrogateCipher(t, platform, wire.Data)
}

func TestSurrogatePreflight(t *testing.T) {
	f := newResponseFixture(t)
	for i, edit := range []func(*SurrogateRequest){
		func(r *SurrogateRequest) { r.CashAmount = "0.00" }, func(r *SurrogateRequest) { r.CashAmount = "0.001" },
		func(r *SurrogateRequest) { r.CardAcctType = "E" }, func(r *SurrogateRequest) { r.CardAcctType = "OTHER" },
		func(r *SurrogateRequest) { r.CardAcctType = "E"; r.BankCode = "B" },
		func(r *SurrogateRequest) {
			r.CardAcctType = "E"
			r.BankCode = "B"
			r.Province = "1"
			r.Area = "2"
			r.CorrespondentCode = "3"
		},
		func(r *SurrogateRequest) { r.Province = "1" }, func(r *SurrogateRequest) { r.Area = "2" }, func(r *SurrogateRequest) { r.BankCode = strings.Repeat("X", 9) },
		func(r *SurrogateRequest) { r.CertificateType = "" }, func(r *SurrogateRequest) { r.CertificateType = "02" },
		func(r *SurrogateRequest) { r.NotifyURL = "http://test.invalid" }, func(r *SurrogateRequest) { r.PurposeDesc = " " },
		func(r *SurrogateRequest) { r.BankAccountName = "" }, func(r *SurrogateRequest) { r.BankCardNo = "" },
		func(r *SurrogateRequest) { r.CertificateNo = "" }, func(r *SurrogateRequest) { r.IntoAcctDateType = "D0" },
		func(r *SurrogateRequest) { r.IntoAcctDateType = "DM" },
	} {
		req := sampleSurrogate()
		edit(&req)
		if req.Validate() == nil {
			t.Error("bad instruction", i)
		}
		if v, err := f.BuildSurrogateRequest(t.Context(), req); v != nil || err == nil {
			t.Fatal("invalid payload signed")
		}
	}
	req := sampleSurrogate()
	req.CertificateNo = strings.Repeat("字", 100)
	if v, err := f.BuildSurrogateRequest(t.Context(), req); v != nil || err == nil {
		t.Fatal("oversized field encrypted")
	}
	req = sampleSurrogate()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if v, err := f.V2SettlementSurrogate(ctx, req); v != nil || !errors.Is(err, context.Canceled) {
		t.Error("cancel ignored")
	}
	req.HuifuID = "OTHER"
	if v, err := f.V2SettlementSurrogate(t.Context(), req); v != nil || !errors.Is(err, ErrIdentity) {
		t.Fatal("wrong merchant sent")
	}
}
