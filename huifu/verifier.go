package huifu

import (
	"strings"

	"github.com/go-pay/gopay/internal/paywire"
)

// Verifier 只持有汇付平台公钥和期望的系统、产品、商户号，不提供签名和发送能力。
type Verifier struct {
	client Client
}

// NewVerifier 适用于独立验签服务。只读取 Config 的身份、签名类型和对应公钥。
func NewVerifier(cfg Config) (*Verifier, error) {
	if err := cfg.validateIdentity(); err != nil {
		return nil, err
	}
	keys := &signKeys{}
	var err error
	if cfg.SignType == SignTypeSM2 {
		keys.sm2Public, err = sm2PublicKey(cfg.Sm2HuifuPublicKey)
	} else {
		keys.public, err = paywire.RSAPublicKey([]byte(cfg.RsaHuifuPublicKey))
	}
	if err != nil {
		return nil, err
	}
	return &Verifier{client: Client{ProductID: strings.TrimSpace(cfg.ProductID), SysID: strings.TrimSpace(cfg.SysID), huifuID: cfg.HuifuID, keys: keys, responseSignMode: cfg.ResponseSignMode}}, nil
}

// VerifyDataSignature 验证单个原始数据对象。
func (v *Verifier) VerifyDataSignature(data []byte, sign string) error {
	if v == nil {
		return ErrIdentity
	}
	return v.client.VerifyDataSignature(data, sign)
}

// VerifyResponse 验证同步响应原文。
func (v *Verifier) VerifyResponse(raw []byte) (*Response, error) {
	if v == nil {
		return nil, ErrIdentity
	}
	return v.client.VerifyResponse(raw)
}

// VerifyResponseFor 验证同步响应并核对请求回显。
func (v *Verifier) VerifyResponseFor(request any, raw []byte) (*Response, error) {
	if v == nil {
		return nil, ErrIdentity
	}
	return v.client.VerifyResponseFor(request, raw)
}

// VerifyCallback 验证 notify_url 的 JSON 正文。
func (v *Verifier) VerifyCallback(raw []byte) (*AsyncNotify, error) {
	if v == nil {
		return nil, ErrIdentity
	}
	return v.client.VerifyCallback(raw)
}

// VerifyFormCallback 验证 notify_url 的表单正文。
func (v *Verifier) VerifyFormCallback(raw []byte) (*AsyncNotify, error) {
	if v == nil {
		return nil, ErrIdentity
	}
	return v.client.VerifyFormCallback(raw)
}

// VerifySettlementNotify 只用平台公钥和原出金记录验证 JSON 通知。
func (v *Verifier) VerifySettlementNotify(raw []byte, original SettlementOrder) (*SettlementResult, error) {
	if v == nil {
		return nil, ErrIdentity
	}
	return v.client.VerifySettlementNotify(raw, original)
}

// VerifySettlementFormNotify 只用平台公钥和原出金记录验证表单通知。
func (v *Verifier) VerifySettlementFormNotify(raw []byte, original SettlementOrder) (*SettlementResult, error) {
	if v == nil {
		return nil, ErrIdentity
	}
	return v.client.VerifySettlementFormNotify(raw, original)
}
