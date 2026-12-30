package yeepay

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"strings"
	"testing"
)

// TestNormalizeIsvPrivateKey 验证完整 PEM 与裸 base64 等价归一，密钥仅在测试内生成。
func TestNormalizeIsvPrivateKey(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	body := base64.StdEncoding.EncodeToString(der)
	pemForm := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	rawForm := body + "\n"
	if got := normalizeIsvPrivateKey(pemForm); got != body {
		t.Fatal("完整 PEM 未正确归一")
	}
	if got := normalizeIsvPrivateKey(rawForm); got != body {
		t.Fatal("裸 base64 未正确归一")
	}
	if got := normalizeIsvPrivateKey("  \n" + body + "  \n"); got != body {
		t.Fatal("前后空白未去除")
	}
	if strings.Contains(normalizeIsvPrivateKey(pemForm), "BEGIN") {
		t.Fatal("归一结果残留 PEM 头")
	}
}
