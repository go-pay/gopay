package huiju

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"testing"
)

// TestFastpaySignString 待签名串 = 字段字典序升序、排除 sign/sec_key、key=value& 拼接
// (对照汇聚官方 PHP SignUtil::getSortedString)。
func TestFastpaySignString(t *testing.T) {
	fields := map[string]string{
		"method":    "fastPay.direct.paySms",
		"version":   "1.0",
		"data":      `{"a":1}`,
		"rand_str":  "RAND",
		"sign_type": "2",
		"mch_no":    "FIXTURE_MERCHANT_C",
		"sign":      "SHOULD_BE_EXCLUDED",
		"sec_key":   "SHOULD_BE_EXCLUDED",
	}
	got := FastpaySignString(fields)
	want := `data={"a":1}&mch_no=FIXTURE_MERCHANT_C&method=fastPay.direct.paySms&rand_str=RAND&sign_type=2&version=1.0`
	if got != want {
		t.Fatalf("待签名串不符\n got=%s\nwant=%s", got, want)
	}
}

// TestAesECBKnownVector AES-128-ECB+PKCS7 跨实现校验:与 openssl(== PHP openssl)参照向量一致 + 往返。
// 参照: printf 'JoinPay123' | openssl enc -aes-128-ecb -K <hex of 1234567890abcdef> -nosalt -a => 5bd2bIqwYBTibWyq1Sqwcg==
func TestAesECBKnownVector(t *testing.T) {
	key := "1234567890abcdef" // 16 位明文 AES 密钥
	plain := "JoinPay123"
	const want = "5bd2bIqwYBTibWyq1Sqwcg=="
	ct, err := AesECBEncrypt(plain, key)
	if err != nil {
		t.Fatalf("加密: %v", err)
	}
	if ct != want {
		t.Fatalf("AES-ECB 与 openssl 参照不一致\n got=%s\nwant=%s", ct, want)
	}
	back, err := AesECBDecrypt(ct, key)
	if err != nil || back != plain {
		t.Fatalf("AES-ECB 往返失败: back=%q err=%v", back, err)
	}
}

// TestRsaSignVerifyMD5 MD5withRSA 加签→验签往返 + 篡改检出(本地生成密钥对自洽)。
func TestRsaSignVerifyMD5(t *testing.T) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("生成密钥: %v", err)
	}
	data := `data={"x":1}&mch_no=888&method=fastPay.query&rand_str=R&sign_type=2&version=1.0`
	sig, err := RsaSignMD5(data, priv)
	if err != nil {
		t.Fatalf("加签: %v", err)
	}
	if !RsaVerifyMD5(data, sig, &priv.PublicKey) {
		t.Fatal("验签应通过")
	}
	if RsaVerifyMD5(data+"X", sig, &priv.PublicKey) {
		t.Fatal("篡改后验签应失败")
	}
}

// TestRsaSecKeyEncryptDecrypt sec_key:平台公钥加密 16 位 AES 密钥 → 商户私钥解密 往返。
func TestRsaSecKeyEncryptDecrypt(t *testing.T) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("生成密钥: %v", err)
	}
	aesKey := "0123456789abcdef" // 16 位
	enc, err := RsaEncryptPKCS1(aesKey, &priv.PublicKey)
	if err != nil {
		t.Fatalf("sec_key 加密: %v", err)
	}
	dec, err := RsaDecryptPKCS1(enc, priv)
	if err != nil || dec != aesKey {
		t.Fatalf("sec_key 往返失败: dec=%q err=%v", dec, err)
	}
}

// TestParseRsaKeys PEM(PKCS8 私钥 / PKIX 公钥)解析回后可正常加签验签。
func TestParseRsaKeys(t *testing.T) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("生成密钥: %v", err)
	}
	p8, _ := x509.MarshalPKCS8PrivateKey(priv)
	privPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: p8})
	gotPriv, err := ParseRsaPrivateKey(string(privPEM))
	if err != nil {
		t.Fatalf("解析私钥: %v", err)
	}
	pkix, _ := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	pubPEM := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pkix})
	gotPub, err := ParseRsaPublicKey(string(pubPEM))
	if err != nil {
		t.Fatalf("解析公钥: %v", err)
	}
	sig, _ := RsaSignMD5("hello", gotPriv)
	if !RsaVerifyMD5("hello", sig, gotPub) {
		t.Fatal("解析回的密钥加签验签应通过")
	}
}
