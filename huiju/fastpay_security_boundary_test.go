package huiju

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/go-pay/gopay/internal/paywire"
)

func TestFastpaySecurityFieldValidation(t *testing.T) {
	f := newFixtureGateway(t)
	s := f.client.security
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, tc := range []struct {
		ctx     context.Context
		method  string
		data    map[string]any
		private map[string]string
	}{
		{nil, MethodFaceQuery, nil, nil},
		{ctx, MethodFaceQuery, nil, nil},
		{t.Context(), MethodFaceQuery, nil, nil},
		{t.Context(), "fixture", nil, map[string]string{"x": "name"}},
		{t.Context(), "fixture", map[string]any{"x": "name"}, map[string]string{"x": "other"}},
		{t.Context(), "fixture", map[string]any{}, map[string]string{"x": "\xff"}},
	} {
		if v, err := s.SealFastpay(tc.ctx, tc.method, "1.0", tc.data, tc.private); v != nil || err == nil {
			t.Error("invalid field sealed")
		}
	}
	if _, err := s.OpenFields(t.Context(), map[string]string{"sign": "bad"}, []string{"receiver_name"}); err == nil {
		t.Error("unsigned fields opened")
	}
	for _, data := range []map[string]any{
		{"mch_order_no": "a b"}, {"mch_req_time": "2001-02-29 10:11:12"}, {"order_amount": "0.00"}, {"refund_amount": "10000000000.00"},
		{"callback_url": "http://fixture.invalid"}, {"order_desc": strings.Repeat("界", 61)}, {"mch_order_no": strings.Repeat("A", 33)},
		{"funds_account": "UNSUPPORTED"}, {"receiver_account_no": "account"},
	} {
		method := MethodFastpayQuery
		if data["receiver_account_no"] != nil {
			method = MethodRemit
		}
		if err := validateProduct(method, data, nil); err == nil {
			t.Error("invalid wire fields accepted")
		}
	}
	if err := validateProduct(MethodAgreementUnSign, map[string]any{}, map[string]string{"sign_no": "S", "bank_card_no": "C"}); err == nil {
		t.Error("conflicting agreement identities")
	}
	valid := base64.StdEncoding.EncodeToString(make([]byte, 16))
	if err := checkSealedData(map[string]string{"rand_str": strings.Repeat("r", 32), "sign": valid, "data": "invalid"}, map[string]any{}, nil); err == nil {
		t.Error("invalid data accepted")
	}
}

func TestFastpayVerifiedFieldsUseSignedRepresentation(t *testing.T) {
	f := newFixtureGateway(t)
	c := f.client
	key := rand.Text()[:16]
	sec, err := RsaEncryptPKCS1(key, &f.m.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	cipher, err := AesECBEncrypt("fixture-recipient", key)
	if err != nil {
		t.Fatal(err)
	}
	raw := f.sign(t, `{"receiver_name":"`+cipher+`"}`, map[string]string{"sec_key": sec})
	for _, wire := range [][]byte{raw, []byte(strings.Replace(string(raw), `"sign_type":"2"`, `"sign_type":2`, 1))} {
		v, err := c.DecryptFields(t.Context(), wire, "receiver_name")
		if err != nil || len(v) != 1 || v["receiver_name"] != "fixture-recipient" {
			t.Error("valid signed representation rejected", err)
		}
	}
	for _, tc := range []struct {
		raw   []byte
		field string
	}{
		{raw, "unknown"}, {raw, "receiver_account_no"}, {[]byte("{}"), "receiver_name"},
		{f.sign(t, "null", nil), "receiver_name"},
		{f.sign(t, "{}", nil), "receiver_name"},
		{f.sign(t, "{}", map[string]string{"sec_key": "bad"}), "receiver_name"},
		{f.sign(t, `{"receiver_name":"invalid"}`, map[string]string{"sec_key": sec}), "receiver_name"},
	} {
		if v, err := c.DecryptFields(t.Context(), tc.raw, tc.field); v != nil || err == nil {
			t.Error("invalid field returned data")
		}
	}
	if _, err := c.DecryptFields(t.Context(), raw); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	var signed map[string]string
	if err := json.Unmarshal(f.sign(t, "not-json", nil), &signed); err != nil {
		t.Fatal(err)
	}
	if v, err := c.security.OpenFields(t.Context(), signed, []string{"receiver_name"}); v != nil || !errors.Is(err, paywire.ErrMessage) {
		t.Error(err)
	}
}
