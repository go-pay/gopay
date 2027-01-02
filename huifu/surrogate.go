package huifu

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"net/http"

	"github.com/go-pay/gopay"
	"github.com/huifurepo/bspay-go-sdk/BsPaySdk"
)

const V2SettlementSurrogatePath = BsPaySdk.V2_TRADE_SETTLEMENT_SURROGATE

// SurrogateRequest 为银行卡代发指令。BankCardNo、CertificateNo 使用原文，
// 请求组装时按斗拱平台 RSA 公钥分别加密，不接收预先加密的同名字段。
type SurrogateRequest struct {
	ReqSeqID          string
	ReqDate           string
	HuifuID           string
	CashAmount        string
	PurposeDesc       string
	Province          string
	Area              string
	BankCode          string
	CorrespondentCode string
	SubbranchBankName string
	BankAccountName   string `json:"-"`
	CardAcctType      string
	BankCardNo        string `json:"-"`
	CertificateNo     string `json:"-"`
	CertificateType   string
	IntoAcctDateType  string
	NotifyURL         string
}

// Original 返回适合后续查单的原记录，不含银行账户、姓名和证件资料。
func (r SurrogateRequest) Original() SettlementOrder {
	return SettlementOrder{Kind: SettlementSurrogate, HuifuID: r.HuifuID, ReqDate: r.ReqDate, ReqSeqID: r.ReqSeqID, CashAmount: r.CashAmount}
}

// Validate 根据对私或对公账户检查身份、地区与银行参数，不执行加密或联网。
func (r SurrogateRequest) Validate() error {
	if r.Original().Validate() != nil || !settlementText(r.PurposeDesc, 255) || !settlementText(r.BankAccountName, 60) ||
		!settlementText(r.BankCardNo, 128) || !settlementText(r.CertificateNo, 128) ||
		r.NotifyURL != "" && !notifyURL(r.NotifyURL, 128) || r.SubbranchBankName != "" && !settlementText(r.SubbranchBankName, 60) {
		return errSettlement
	}
	if r.BankCode != "" && !tradeID(r.BankCode, 8) || r.CorrespondentCode != "" && !tradeID(r.CorrespondentCode, 30) {
		return errSettlement
	}
	region := r.Province != "" || r.Area != ""
	if region && (!tradeID(r.Province, 4) || !tradeID(r.Area, 4)) {
		return errSettlement
	}
	switch r.CardAcctType {
	case "E":
		if r.BankCode == "" || region == (r.CorrespondentCode != "") {
			return errSettlement
		}
	case "P":
		if r.CertificateType == "" {
			return errSettlement
		}
	default:
		return errSettlement
	}
	switch r.CertificateType {
	case "", "01", "03", "09", "15", "16", "17":
	default:
		return errSettlement
	}
	switch r.IntoAcctDateType {
	case "T0", "T1", "D1":
	default:
		return errSettlement
	}
	return nil
}

// 官方 BsPayTools.encrypt_with_rsa_pubkey 使用 RSA PKCS#1 v1.5 和标准 Base64。
// 两个字段分别加密，报文字段上限 512 个字符。密钥错误不得降级为发送明文。
func (c *Client) encryptAccountField(value string) (string, error) {
	if c == nil || c.keys == nil || c.keys.encryption == nil {
		return "", errSettlement
	}
	key := c.keys.encryption
	if len(value) == 0 || len(value) > key.Size()-11 || base64.StdEncoding.EncodedLen(key.Size()) > 512 {
		return "", errSettlement
	}
	sealed, err := rsa.EncryptPKCS1v15(rand.Reader, key, []byte(value))
	if err != nil {
		return "", errSettlement
	}
	return base64.StdEncoding.EncodeToString(sealed), nil
}

func (c *Client) surrogateFields(ctx context.Context, req SurrogateRequest) (gopay.BodyMap, error) {
	if ctx == nil || req.Validate() != nil {
		return nil, errSettlement
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c == nil || c.callbackMerchant() != req.HuifuID {
		return nil, ErrIdentity
	}
	card, err := c.encryptAccountField(req.BankCardNo)
	if err != nil {
		return nil, err
	}
	certificate, err := c.encryptAccountField(req.CertificateNo)
	if err != nil {
		return nil, err
	}
	bm := req.Original().submitFields(req.IntoAcctDateType, req.NotifyURL)
	bm.Set("purpose_desc", req.PurposeDesc).Set("bank_account_name", req.BankAccountName).Set("card_acct_type", req.CardAcctType).
		Set("bank_card_no_crypt", card).Set("certificate_no_crypt", certificate)
	for k, v := range map[string]string{"province": req.Province, "area": req.Area, "bank_code": req.BankCode,
		"correspondent_code": req.CorrespondentCode, "subbranch_bank_name": req.SubbranchBankName, "certificate_type": req.CertificateType} {
		if v != "" {
			bm.Set(k, v)
		}
	}
	return bm, nil
}

// BuildSurrogateRequest 加密两项敏感字段并签署一次代发请求，不联网。
// 用户名及用途按平台字段表上送，调用方不得记录 HTTP 正文。
func (c *Client) BuildSurrogateRequest(ctx context.Context, req SurrogateRequest) (*http.Request, error) {
	data, err := c.surrogateFields(ctx, req)
	if err != nil {
		return nil, err
	}
	return c.BuildRequest(ctx, V2SettlementSurrogatePath, data)
}

// V2SettlementSurrogate 发起一次银行卡代发。受理时保存 HFSeqID，用原请求查证出金结果。
func (c *Client) V2SettlementSurrogate(ctx context.Context, req SurrogateRequest) (*SettlementAck, error) {
	data, err := c.surrogateFields(ctx, req)
	if err != nil {
		return nil, err
	}
	return c.submitSettlement(ctx, V2SettlementSurrogatePath, data, req.Original())
}
