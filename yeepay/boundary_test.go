package yeepay

import (
	"context"
	"crypto"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/go-pay/gopay"
	"github.com/go-pay/gopay/internal/paywire"
)

func TestProductInputBoundaries(t *testing.T) {
	for _, extra := range []map[string]string{
		{"channel": "UNIONPAY", "payWay": "NO_SUCH_PRODUCT"},
		{"channel": "UNIONPAY", "payWay": "JS_PAY", "appUpIdentifier": "MicroMessenger", "userId": "USER", "userAuthCode": "AUTH"},
		{"channel": "UNKNOWN", "payWay": "USER_SCAN"},
		{"channel": "WECHAT", "payWay": "USER_SCAN", "divideNotifyUrl": "not a URL"},
	} {
		order := aggregateFixture()
		for k, v := range extra {
			order.Extra[k] = v
		}
		if err := order.validate(aggregatePath); !errors.Is(err, ErrInput) {
			t.Fatal("bad channel options", err)
		}
	}
	var c = Client{AppKey: "A", MerchantNo: strings.Repeat("m", 12), ParentMerchantNo: "P", ServerRoot: Gateway, security: &offlineService{}}
	if _, err := c.AggregatePrepay(t.Context(), aggregateFixture()); !errors.Is(err, ErrInput) {
		t.Fatal("long merchant number accepted", err)
	}
	if _, err := c.BindPay(t.Context(), map[string]string{"token": "fixture", "version": "1", "bindId": "B", "userNo": "U", "userType": "T", "userIp": "invalid"}); !errors.Is(err, ErrInput) {
		t.Fatal(err)
	}
	for _, card := range []string{"12345", strings.Repeat("0", 33), "12-456", "12345６"} {
		if v, err := c.QueryCardBIN(t.Context(), card); err == nil || v != nil {
			t.Fatal("invalid card accepted")
		}
	}
	if v, err := c.QueryCardBIN(nil, "123456"); err == nil || v != nil {
		t.Fatal("missing context")
	}
	if v, err := c.QueryCardBIN(t.Context(), strings.Repeat("0", 32)); !errors.Is(err, gopay.SignatureErr) || v != nil {
		t.Fatal("signing failure not propagated", err)
	}
	for _, wire := range []string{`{"orderId":"invalid order"}`, `[]`} {
		if err := checkCloseResult([]byte(wire)); err == nil {
			t.Fatal("invalid close response accepted")
		}
	}
	if err := checkOrderResult(cashierPath, nil, []byte(`{"token":[]}`)); !errors.Is(err, paywire.ErrMessage) {
		t.Fatal(err)
	}
	if _, err := parsePayoutResponse([]byte(`{"returnCode":1}`), nil); err == nil {
		t.Fatal("non-string payout response code")
	}
	if _, err := parseCashierQRCode([]byte(`{"bizStatus":"fail","errorcode":1234}`), "ALIPAY", false); err == nil || !strings.Contains(err.Error(), "1234") {
		t.Fatal("numeric cashier error lost", err)
	}
	if _, err := parseCashierQRCode([]byte(`{"bizStatus":"success","data":{"qrCodeUrl":"https://user@qr.alipay.com/"}}`), "ALIPAY", false); !errors.Is(err, paywire.ErrMessage) {
		t.Fatal("cashier accepted userinfo", err)
	}
}

func TestRechargeAndPayoutBoundaries(t *testing.T) {
	m, p := testKeys(t)
	c := signedYOPFixture(t, m, p, `{"result":`+rechargeFixture+"}")
	ctx := t.Context()
	original := RechargeOrder{RequestNo: "REQ", Amount: "1.20", PayType: RechargeBankTransfer}
	if got, err := (*Client)(nil).QueryRechargeDetail(ctx, original); got != nil || !errors.Is(err, ErrConfig) {
		t.Fatal(err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if got, err := c.QueryRechargeDetail(canceled, original); got != nil || !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := c.VerifyRechargeResponse(ctx, nil, nil, original); !errors.Is(err, gopay.VerifySignatureErr) {
		t.Fatal(err)
	}
	form := func(body string) []byte {
		return []byte(url.Values{"customerIdentification": {"app_demo"}, "response": {notice(t, &m.PublicKey, p, body, "")}}.Encode())
	}
	if got, err := c.VerifyRechargeNotify(ctx, form(`{"merchantNo":"M","requestNo":"REQ","orderNo":"YP","accountType":"FUND_ACCOUNT","payType":"BANK_PAY","amount":1.20,"status":"SUCCESS"}`), RechargeOrder{RequestNo: "REQ", Amount: "1.20"}); got != nil || !errors.Is(err, ErrIdentity) {
		t.Fatal(err)
	}
	for _, pay := range []string{"0.00", "true"} {
		got, err := c.VerifyPaymentNotify(ctx, form(`{"orderId":"O","uniqueOrderNo":"Y","merchantNo":"M","parentMerchantNo":"P","orderAmount":"1.00","payAmount":`+pay+`,"status":"SUCCESS"}`))
		if got != nil || !errors.Is(err, paywire.ErrMessage) {
			t.Fatal("invalid payment amount accepted", err)
		}
	}
	for _, extra := range []string{`"isReversed":null`, `"status":"UNKNOWN"`} {
		if v, err := c.VerifyPayoutNotify(ctx, form(`{"merchantNo":"M","requestNo":"R","orderAmount":1.20,`+extra+"}")); v != nil || err == nil {
			t.Fatal("incomplete payout accepted")
		}
	}
	c.ParentMerchantNo = ""
	params := map[string]string{"requestNo": "R", "orderAmount": "1.20", "supplierId": "DEMO", "receiverAccountNo": "SYNTHETIC"}
	if _, err := c.CreateIndividualPayoutContext(ctx, params); !errors.Is(err, ErrIdentity) || len(params) != 4 {
		t.Fatal("incomplete merchant scope", err)
	}
}

func TestLocalSecurityBoundaries(t *testing.T) {
	m, p := testKeys(t)
	enc := base64.StdEncoding
	private := enc.EncodeToString(x509.MarshalPKCS1PrivateKey(m))
	if _, err := NewRSA(private, ""); err != nil {
		t.Fatal("default platform key", err)
	}
	badPub, err := x509.MarshalPKIXPublicKey(ed25519.PublicKey(make([]byte, ed25519.PublicKeySize)))
	if err != nil {
		t.Fatal(err)
	}
	for _, pub := range []string{enc.EncodeToString([]byte("invalid DER")), enc.EncodeToString(badPub)} {
		if _, err := NewRSA(private, pub); !errors.Is(err, ErrConfig) {
			t.Fatal(err)
		}
	}
	s := &rsaSecurity{merchant: m, platform: &p.PublicKey}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, tc := range []struct {
		ctx  context.Context
		want error
	}{{nil, ErrConfig}, {ctx, context.Canceled}} {
		if _, err := s.SignRequest(tc.ctx, SignInput{}); !errors.Is(err, tc.want) {
			t.Fatal(err)
		}
		if err := s.VerifyResponse(tc.ctx, "", nil, ""); !errors.Is(err, tc.want) {
			t.Fatal(err)
		}
		if _, err := s.OpenNotification(tc.ctx, ""); !errors.Is(err, tc.want) {
			t.Fatal(err)
		}
	}
	if err := s.verify(nil, "sig\n"); !errors.Is(err, gopay.VerifySignatureErr) {
		t.Fatal("whitespace in signature")
	}
	compact := []byte(`{"state":"SUCCESS"}`)
	digest := sha256.Sum256(compact)
	sig, err := rsa.SignPKCS1v15(rand.Reader, p, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	if err := s.VerifyResponse(t.Context(), "", []byte("{\n\t\"state\": \"SUCCESS\"}"), enc.EncodeToString(sig)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.OpenNotification(t.Context(), "line\nbreak"); !errors.Is(err, gopay.VerifySignatureErr) {
		t.Fatal(err)
	}
	if canonicalResultFields(map[string]json.RawMessage{"isReversed": json.RawMessage("null")}) {
		t.Fatal("null reversal flag")
	}
}
