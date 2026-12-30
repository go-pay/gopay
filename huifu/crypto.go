package huifu

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"math/big"
	"strings"

	"github.com/go-pay/gopay/internal/paywire"
	"github.com/tjfoc/gmsm/sm2"
	gmx509 "github.com/tjfoc/gmsm/x509"
)

// 密钥仅在初始化时解析。签验过程不引用 BSPay 的全局日志或全局商户配置。
type signKeys struct {
	private    *rsa.PrivateKey
	public     *rsa.PublicKey
	encryption *rsa.PublicKey
	sm2Private *sm2.PrivateKey
	sm2Public  *sm2.PublicKey
}

func newSignKeys(cfg Config) (*signKeys, error) {
	if cfg.SignType == SignTypeSM2 {
		return newSM2Keys(cfg.Sm2MerchantPrivateKey, cfg.Sm2HuifuPublicKey)
	}
	private, err := paywire.RSAPrivateKey([]byte(cfg.RsaMerchantPrivateKey))
	if err != nil {
		return nil, errors.New("汇付RSA商户私钥无效")
	}
	public, err := paywire.RSAPublicKey([]byte(cfg.RsaHuifuPublicKey))
	if err != nil {
		return nil, errors.New("汇付RSA平台公钥无效")
	}
	return &signKeys{private: private, public: public}, nil
}

var errSM2Key = errors.New("汇付SM2密钥格式无效")

func newSM2Keys(private, public string) (*signKeys, error) {
	if len(private) > 64<<10 {
		return nil, errSM2Key
	}
	priv, err := base64.StdEncoding.DecodeString(strings.TrimSpace(private))
	if err != nil {
		return nil, errSM2Key
	}
	// BSPay 输出未加密的 PKCS#8 和 PKIX。普通 EC 密钥的算法标识相同，
	// 还需核对曲线参数，避免把其他产品的证书配置用在国密通道。
	var p8 struct {
		Version    int
		Algorithm  pkix.AlgorithmIdentifier
		PrivateKey []byte
	}
	if rest, e := asn1.Unmarshal(priv, &p8); e != nil || len(rest) != 0 || p8.Version != 0 || !isSM2(p8.Algorithm) {
		return nil, errSM2Key
	}
	sk, err := gmx509.ParsePKCS8PrivateKey(priv, nil)
	if err != nil || sk == nil || sk.D == nil || sk.D.Sign() <= 0 || sk.X == nil || sk.Y == nil || !sk.Curve.IsOnCurve(sk.X, sk.Y) {
		return nil, errSM2Key
	}
	vk, err := sm2PublicKey(public)
	if err != nil {
		return nil, err
	}
	return &signKeys{sm2Private: sk, sm2Public: vk}, nil
}

func sm2PublicKey(public string) (*sm2.PublicKey, error) {
	if len(public) > 64<<10 {
		return nil, errSM2Key
	}
	pub, err := base64.StdEncoding.DecodeString(strings.TrimSpace(public))
	if err != nil {
		return nil, errSM2Key
	}
	var pk struct {
		Algorithm pkix.AlgorithmIdentifier
		PublicKey asn1.BitString
	}
	if rest, e := asn1.Unmarshal(pub, &pk); e != nil || len(rest) != 0 || !isSM2(pk.Algorithm) {
		return nil, errSM2Key
	}
	vk, err := gmx509.ParseSm2PublicKey(pub)
	if err != nil || vk == nil || vk.X == nil || vk.Y == nil || !vk.Curve.IsOnCurve(vk.X, vk.Y) {
		return nil, errSM2Key
	}
	return vk, nil
}

func isSM2(alg pkix.AlgorithmIdentifier) bool {
	var curve asn1.ObjectIdentifier
	rest, err := asn1.Unmarshal(alg.Parameters.FullBytes, &curve)
	return err == nil && len(rest) == 0 && curve.Equal(asn1.ObjectIdentifier{1, 2, 156, 10197, 1, 301})
}

func (c *Client) signContent(content string) (string, error) {
	if key := c.keys.sm2Private; key != nil {
		sig, err := key.Sign(rand.Reader, []byte(content), nil)
		if err != nil {
			return "", errors.New("汇付SM2请求签名失败")
		}
		return hex.EncodeToString(sig), nil
	}
	digest := sha256.Sum256([]byte(content))
	sig, err := rsa.SignPKCS1v15(rand.Reader, c.keys.private, crypto.SHA256, digest[:])
	if err != nil {
		return "", errors.New("汇付RSA请求签名失败")
	}
	return base64.StdEncoding.EncodeToString(sig), nil
}

func (c *Client) verifyContent(sign, content string) bool {
	if key := c.keys.sm2Public; key != nil {
		if len(sign) > 160 {
			return false
		}
		sig, err := hex.DecodeString(sign)
		if err != nil {
			return false
		}
		// 只接受单个完整的 ASN.1 DER 签名。
		var v struct{ R, S *big.Int }
		if rest, err := asn1.Unmarshal(sig, &v); err != nil || len(rest) != 0 || v.R == nil || v.S == nil {
			return false
		}
		der, err := asn1.Marshal(v)
		return err == nil && bytes.Equal(der, sig) && key.Verify([]byte(content), sig)
	}
	if len(sign) != base64.StdEncoding.EncodedLen(c.keys.public.Size()) {
		return false
	}
	sig, err := base64.StdEncoding.Strict().DecodeString(sign)
	if err != nil {
		return false
	}
	digest := sha256.Sum256([]byte(content))
	return rsa.VerifyPKCS1v15(c.keys.public, crypto.SHA256, digest[:], sig) == nil
}
