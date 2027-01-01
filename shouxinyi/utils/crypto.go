package utils

import (
	"crypto"
	"crypto/aes"
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"encoding/base64"
	"errors"

	"github.com/go-pay/gopay/internal/paywire"
)

var errRSAInput = errors.New("首信易 RSA 密钥或数据无效")

var signPKCS1v15 = rsa.SignPKCS1v15

func validPublicKey(key *rsa.PublicKey) bool {
	return key != nil && key.N != nil && key.N.Sign() > 0 && key.E >= 3 && key.E%2 == 1
}

func validPrivateKey(key *rsa.PrivateKey) bool {
	if key == nil || !validPublicKey(&key.PublicKey) || key.D == nil || key.D.Sign() <= 0 || len(key.Primes) < 2 {
		return false
	}
	for _, prime := range key.Primes {
		if prime == nil || prime.Sign() <= 0 {
			return false
		}
	}
	return true
}

// Sha1 返回首信易 v3.0 规定的 Base64 摘要。
func Sha1(data string) string {
	sum := sha1.Sum([]byte(data))
	return base64.StdEncoding.EncodeToString(sum[:])
}

// Sign 对 Base64 摘要按首信易 v3.0 协议进行 RSA 签名。
func Sign(data string, privateKey *rsa.PrivateKey) (string, error) {
	if !validPrivateKey(privateKey) || data == "" {
		return "", errRSAInput
	}
	digest, err := base64.StdEncoding.Strict().DecodeString(data)
	if err != nil || len(digest) == 0 {
		return "", errRSAInput
	}
	hash := md5.Sum(digest)
	signature, err := signPKCS1v15(rand.Reader, privateKey, crypto.MD5, hash[:])
	if err != nil {
		return "", errRSAInput
	}
	return base64.StdEncoding.EncodeToString(signature), nil
}

// VerifySign 使用已确认的首信易平台公钥验证签名。
func VerifySign(data string, publicKey *rsa.PublicKey, sign string) error {
	if !validPublicKey(publicKey) || data == "" || len(sign) != base64.StdEncoding.EncodedLen(publicKey.Size()) {
		return errRSAInput
	}
	digest, err := base64.StdEncoding.Strict().DecodeString(data)
	if err != nil || len(digest) == 0 {
		return errRSAInput
	}
	sig, err := base64.StdEncoding.Strict().DecodeString(sign)
	if err != nil || len(sig) != publicKey.Size() {
		return errRSAInput
	}
	hash := md5.Sum(digest)
	return rsa.VerifyPKCS1v15(publicKey, crypto.MD5, hash[:], sig)
}

// PublicEncrypt 使用平台公钥加密会话密钥。
func PublicEncrypt(data string, publicKey *rsa.PublicKey) (string, error) {
	if !validPublicKey(publicKey) || data == "" {
		return "", errRSAInput
	}
	raw, err := rsa.EncryptPKCS1v15(rand.Reader, publicKey, []byte(data))
	if err != nil {
		return "", errRSAInput
	}
	return base64.StdEncoding.EncodeToString(raw), nil
}

// PrivateDecrypt 使用商户私钥解开单个会话密钥。
func PrivateDecrypt(data string, privateKey *rsa.PrivateKey) (string, error) {
	if !validPrivateKey(privateKey) || len(data) != base64.StdEncoding.EncodedLen(privateKey.Size()) {
		return "", errRSAInput
	}
	sealed, err := base64.StdEncoding.Strict().DecodeString(data)
	if err != nil || len(sealed) != privateKey.Size() {
		return "", errRSAInput
	}
	plaintext, err := rsa.DecryptPKCS1v15(rand.Reader, privateKey, sealed)
	if err != nil {
		return "", errRSAInput
	}
	return string(plaintext), nil
}

// AesECBEncrypt 加密首信易 v3.0 请求正文，使用 PKCS#7 填充。
func AesECBEncrypt(data string, key string) (string, error) {
	newKey := []byte(key)
	dataByte := []byte(data)
	block, err := aes.NewCipher(newKey)
	if err != nil {
		return "", err
	}
	ecb := NewECBEncryptEr(block)
	// 加PKCS7填充
	content := PKCS7Padding(dataByte, block.BlockSize())
	encryptData := make([]byte, len(content))
	// 生成加密数据
	ecb.CryptBlocks(encryptData, content)
	base64Str := base64.StdEncoding.EncodeToString(encryptData)
	return base64Str, nil
}

// AES/ECB/PKCS7模式解密--签名解密方式
func AesECBDecrypt(data string, key string) (string, error) {
	newKey := []byte(key)
	dataByte, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(newKey)
	if err != nil {
		return "", err
	}
	if len(dataByte) == 0 || len(dataByte)%block.BlockSize() != 0 {
		return "", errors.New("AES密文长度无效")
	}
	ecb := NewECBDecryptEr(block)
	retData := make([]byte, len(dataByte))
	ecb.CryptBlocks(retData, dataByte)
	// 解PKCS7填充
	retData, err = unpadPKCS7(retData, block.BlockSize())
	if err != nil {
		return "", err
	}
	return string(retData), nil
}

// ParsePublicKeyFromCert 从已确认来源的单个 DER、PEM 或 Base64 X.509 证书中提取 RSA 公钥。
func ParsePublicKeyFromCert(certData []byte) (*rsa.PublicKey, error) {
	return paywire.RSACertificate(certData)
}
