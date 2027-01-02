package huiju

// ============================================================================
// 汇聚「快捷支付家族」(网银/快捷协议/快捷直接)加密层。
//
// 与现有聚合支付(form 表单 + MD5/HMAC 字典序拼值)【完全不同】,这套是:
//   - JSON envelope: {method, version, data, rand_str, sign_type, mch_no, sign, sec_key}
//   - 签名: sign_type=2 → RSA MD5withRSA(商户私钥加签 / 平台公钥验签),base64
//   - 敏感字段(姓名/证件/卡号/手机号): AES-128-ECB + PKCS7 加密,base64
//   - sec_key: 16 位明文 AES 密钥用平台 RSA 公钥(PKCS1)加密,base64
//
// 算法严格对照汇聚官方 PHP SDK(SignUtil/RSAUtil/AESUtil),见
// markdown/支付/汇聚/快捷支付/_官方demo/php_demo。改动前务必对照官方 PDF/PHP。
// ============================================================================

import (
	"crypto"
	"crypto/aes"
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"sort"
	"strings"
)

// FastpaySignString 构造待签名/待验签串。
// 对照 PHP SignUtil::getSortedString:envelope 字段按 key 字典序(ASCII)升序,
// 排除 sign / sec_key,拼成 key=value&key=value...(值缺省即空串,不做 URLEncode)。
func FastpaySignString(fields map[string]string) string {
	keys := make([]string, 0, len(fields))
	for k := range fields {
		if k == "sign" || k == "sec_key" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var sb strings.Builder
	for i, k := range keys {
		if i != 0 {
			sb.WriteString("&")
		}
		sb.WriteString(k)
		sb.WriteString("=")
		sb.WriteString(fields[k])
	}
	return sb.String()
}

// RsaSignMD5 商户私钥对待签名串做 MD5withRSA 加签 → base64。
// 对照 PHP RSAUtil::sign(openssl_sign(..., OPENSSL_ALGO_MD5))。
func RsaSignMD5(data string, priv *rsa.PrivateKey) (string, error) {
	if priv == nil || priv.N == nil || priv.D == nil {
		return "", errors.New("RSA私钥为空")
	}
	h := md5.Sum([]byte(data))
	sig, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.MD5, h[:])
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(sig), nil
}

// RsaVerifyMD5 平台公钥验签(signB64 为对方返回的 base64 签名)。
// 对照 PHP RSAUtil::verify(openssl_verify(..., OPENSSL_ALGO_MD5))。
func RsaVerifyMD5(data, signB64 string, pub *rsa.PublicKey) bool {
	if pub == nil || pub.N == nil {
		return false
	}
	sig, err := base64.StdEncoding.DecodeString(signB64)
	if err != nil {
		return false
	}
	h := md5.Sum([]byte(data))
	return rsa.VerifyPKCS1v15(pub, crypto.MD5, h[:], sig) == nil
}

// RsaEncryptPKCS1 平台公钥加密(sec_key:加密 16 位明文 AES 密钥) → base64。
// 对照 PHP RSAUtil::encrypt(openssl_public_encrypt 默认 PKCS1 padding)。
func RsaEncryptPKCS1(data string, pub *rsa.PublicKey) (string, error) {
	if pub == nil || pub.N == nil {
		return "", errors.New("RSA公钥为空")
	}
	ct, err := rsa.EncryptPKCS1v15(rand.Reader, pub, []byte(data)) //nolint:staticcheck // 汇聚官方强制 PKCS1v15(openssl_public_encrypt 默认),换 OAEP 平台解不了
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(ct), nil
}

// RsaDecryptPKCS1 商户私钥解密 sec_key(对方返回的 base64 密文)。
func RsaDecryptPKCS1(dataB64 string, priv *rsa.PrivateKey) (string, error) {
	if priv == nil || priv.N == nil || priv.D == nil {
		return "", errors.New("RSA私钥为空")
	}
	ct, err := base64.StdEncoding.DecodeString(dataB64)
	if err != nil {
		return "", err
	}
	pt, err := rsa.DecryptPKCS1v15(rand.Reader, priv, ct) //nolint:staticcheck // 汇聚官方强制 PKCS1v15,与加密对称
	if err != nil {
		return "", err
	}
	return string(pt), nil
}

// AesECBEncrypt AES-128-ECB + PKCS7 → base64。key 为 16 位明文 AES 密钥。
// 对照 PHP AESUtil::encryptECB(openssl_encrypt("AES-128-ECB", ..., OPENSSL_RAW_DATA))。
func AesECBEncrypt(plain, key string) (string, error) {
	block, err := aes.NewCipher([]byte(key))
	if err != nil {
		return "", err
	}
	bs := block.BlockSize()
	data := pkcs7Pad([]byte(plain), bs)
	out := make([]byte, len(data))
	for i := 0; i < len(data); i += bs {
		block.Encrypt(out[i:i+bs], data[i:i+bs])
	}
	return base64.StdEncoding.EncodeToString(out), nil
}

// AesECBDecrypt 解密。
func AesECBDecrypt(b64, key string) (string, error) {
	ct, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher([]byte(key))
	if err != nil {
		return "", err
	}
	bs := block.BlockSize()
	if len(ct) == 0 || len(ct)%bs != 0 {
		return "", errors.New("AES密文长度非法")
	}
	out := make([]byte, len(ct))
	for i := 0; i < len(ct); i += bs {
		block.Decrypt(out[i:i+bs], ct[i:i+bs])
	}
	unpadded, err := pkcs7Unpad(out, bs)
	if err != nil {
		return "", err
	}
	return string(unpadded), nil
}

func pkcs7Pad(data []byte, blockSize int) []byte {
	n := blockSize - len(data)%blockSize
	pad := make([]byte, n)
	for i := range pad {
		pad[i] = byte(n)
	}
	return append(data, pad...)
}

func pkcs7Unpad(data []byte, blockSize int) ([]byte, error) {
	n := len(data)
	if n == 0 || n%blockSize != 0 {
		return nil, errors.New("PKCS7:数据长度非法")
	}
	pad := int(data[n-1])
	if pad <= 0 || pad > blockSize || pad > n {
		return nil, errors.New("PKCS7:填充字节非法")
	}
	for _, b := range data[n-pad:] {
		if int(b) != pad {
			return nil, errors.New("PKCS7:填充不一致")
		}
	}
	return data[:n-pad], nil
}

// ParseRsaPrivateKey 解析商户 RSA 私钥(PEM PKCS1 "BEGIN RSA PRIVATE KEY" / PKCS8 "BEGIN PRIVATE KEY",
// 或裸 base64 DER)。汇聚要求 ≥1024 位密钥对、MD5withRSA。
func ParseRsaPrivateKey(s string) (*rsa.PrivateKey, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, errors.New("RSA私钥为空")
	}
	if blk, _ := pem.Decode([]byte(s)); blk != nil {
		return parsePrivDER(blk.Bytes)
	}
	raw, err := base64.StdEncoding.DecodeString(stripWhitespace(s))
	if err != nil {
		return nil, errors.New("RSA私钥既非PEM也非base64 DER")
	}
	return parsePrivDER(raw)
}

func parsePrivDER(der []byte) (*rsa.PrivateKey, error) {
	if k, err := x509.ParsePKCS1PrivateKey(der); err == nil {
		return k, nil
	}
	if k, err := x509.ParsePKCS8PrivateKey(der); err == nil {
		if rk, ok := k.(*rsa.PrivateKey); ok {
			return rk, nil
		}
		return nil, errors.New("PKCS8私钥非RSA")
	}
	return nil, errors.New("解析RSA私钥失败(PKCS1/PKCS8均不匹配)")
}

// ParseRsaPublicKey 解析平台 RSA 公钥(PEM PKIX "BEGIN PUBLIC KEY" / PKCS1,或裸 base64 DER)。
func ParseRsaPublicKey(s string) (*rsa.PublicKey, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, errors.New("RSA公钥为空")
	}
	var der []byte
	if blk, _ := pem.Decode([]byte(s)); blk != nil {
		der = blk.Bytes
	} else {
		raw, err := base64.StdEncoding.DecodeString(stripWhitespace(s))
		if err != nil {
			return nil, errors.New("RSA公钥既非PEM也非base64 DER")
		}
		der = raw
	}
	if pub, err := x509.ParsePKIXPublicKey(der); err == nil {
		if rk, ok := pub.(*rsa.PublicKey); ok {
			return rk, nil
		}
		return nil, errors.New("公钥非RSA")
	}
	if k, err := x509.ParsePKCS1PublicKey(der); err == nil {
		return k, nil
	}
	return nil, errors.New("解析RSA公钥失败(PKIX/PKCS1均不匹配)")
}

func stripWhitespace(s string) string {
	r := strings.NewReplacer("\n", "", "\r", "", " ", "", "\t", "")
	return r.Replace(s)
}
