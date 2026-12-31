// Package huifu 封装汇付天下 BSPay 协议。
package huifu

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-pay/gopay/internal/paywire"
	"github.com/huifurepo/bspay-go-sdk/BsPaySdk"
)

const (
	SignTypeRSA = BsPaySdk.SIGN_TYPE_RSA
	SignTypeSM2 = BsPaySdk.SIGN_TYPE_SM2

	ResponseSignRaw    = "raw"    // BSPay Go SDK v1.0.36 的同步 data 原文
	ResponseSignSorted = "sorted" // 斗拱 V2 开发指南的同步字段排序

	// ProductionBaseURL is Huifu's production API host.
	ProductionBaseURL = BsPaySdk.BASE_API_URL_V2
	// TestBaseURL is Huifu's integration environment host.
	TestBaseURL = BsPaySdk.BASE_API_TEST_URL_V2
	// MaxResponseBody limits a single Huifu response before JSON parsing.
	MaxResponseBody = 4 << 20
	requestTimeout  = time.Minute
)

// Config contains merchant identity, signing keys, and transport policy.
// RSA is the default signing mode. Set SignType to SignTypeSM2 and
// provide the SM2 fields when the merchant contract explicitly requires SM2.
type Config struct {
	IsProd  bool
	BaseURL string

	ProductID string
	SysID     string
	// HuifuID 可显式绑定交易商户，渠道模式下与 SysID 不同。
	HuifuID string

	RsaMerchantPrivateKey string
	RsaHuifuPublicKey     string
	// RsaEncryptPublicKey 指定平台的敏感字段加密公钥。RSA 签名时可复用同一平台公钥。
	// SM2 签名的银行卡代发必须明确提供该 RSA 公钥。
	RsaEncryptPublicKey   string
	Sm2MerchantPrivateKey string
	Sm2HuifuPublicKey     string
	SignType              string
	// ResponseSignMode 仅对同步应答生效。空值沿用 raw，不按验签结果自动切换。
	ResponseSignMode string

	HTTPClient *http.Client
}

// Client is a Huifu protocol client. Configure it before concurrent use.
type Client struct {
	ProductID        string
	SysID            string
	baseURL          string
	huifuID          string
	responseSignMode string

	keys       *signKeys
	httpClient *http.Client
}

// HTTPError identifies a non-successful gateway response without copying the
// response body into an error string.
type HTTPError struct {
	StatusCode int
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("汇付HTTP错误: status=%d", e.StatusCode)
}

// SignatureError reports missing or invalid provider signatures.
type SignatureError struct {
	Message string
}

func (e *SignatureError) Error() string { return "汇付签名错误: " + e.Message }

// Response contains the exact signed data and its decoded view. DataRaw is the
// exact JSON value received in the outer response's data field. Callers that
// need financial evidence should retain it with Raw and avoid re-marshalling
// Data before audit or verification.
type Response struct {
	HTTPStatus int
	Raw        json.RawMessage
	DataRaw    json.RawMessage
	Data       map[string]any
	Sign       string
	SysID      string
	ProductID  string
}

func (cfg Config) validateIdentity() error {
	if strings.TrimSpace(cfg.ProductID) == "" {
		return errors.New("汇付 ProductID 不能为空")
	}
	if strings.TrimSpace(cfg.SysID) == "" {
		return errors.New("汇付 SysID 不能为空")
	}
	if cfg.HuifuID != "" && (strings.TrimSpace(cfg.HuifuID) != cfg.HuifuID || len(cfg.HuifuID) > 32) {
		return errors.New("汇付商户号无效")
	}
	if cfg.SignType != "" && cfg.SignType != SignTypeRSA && cfg.SignType != SignTypeSM2 {
		return errors.New("汇付签名类型无效")
	}
	if cfg.ResponseSignMode != "" && cfg.ResponseSignMode != ResponseSignRaw && cfg.ResponseSignMode != ResponseSignSorted {
		return errors.New("汇付同步验签模式无效")
	}
	return nil
}

// NewClient validates the minimum merchant configuration and creates a client
// with redirects disabled by default.
func NewClient(cfg Config) (*Client, error) {
	if err := cfg.validateIdentity(); err != nil {
		return nil, err
	}
	keys, err := newSignKeys(cfg)
	if err != nil {
		return nil, err
	}
	keys.encryption = keys.public
	if cfg.RsaEncryptPublicKey != "" {
		keys.encryption, err = paywire.RSAPublicKey([]byte(cfg.RsaEncryptPublicKey))
		if err != nil {
			return nil, errors.New("汇付RSA字段加密公钥无效")
		}
	}

	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		if cfg.IsProd {
			baseURL = ProductionBaseURL
		} else {
			baseURL = TestBaseURL
		}
	}
	if !paywire.BaseURL(baseURL) {
		return nil, errors.New("汇付网关地址无效")
	}
	httpClient := huifuHTTPClient(cfg.HTTPClient)

	return &Client{
		ProductID:        strings.TrimSpace(cfg.ProductID),
		SysID:            strings.TrimSpace(cfg.SysID),
		baseURL:          baseURL,
		huifuID:          cfg.HuifuID,
		responseSignMode: cfg.ResponseSignMode,
		keys:             keys,
		httpClient:       httpClient,
	}, nil
}

// SetHttpClient configures the transport for subsequent calls.
func (c *Client) SetHttpClient(httpClient *http.Client) *Client {
	if c != nil && httpClient != nil {
		c.httpClient = huifuHTTPClient(httpClient)
	}
	return c
}

// WithHttpClient returns a shallow client copy using another HTTP policy.
func (c *Client) WithHttpClient(httpClient *http.Client) (*Client, error) {
	if c == nil || httpClient == nil {
		return nil, errors.New("汇付HTTP客户端配置为空")
	}
	copyClient := *c
	copyClient.httpClient = huifuHTTPClient(httpClient)
	return &copyClient, nil
}

func huifuHTTPClient(input *http.Client) *http.Client {
	return paywire.ClientWithTimeout(input, requestTimeout)
}

// BaseURL returns the configured gateway origin.
func (c *Client) BaseURL() string {
	if c == nil {
		return ""
	}
	return c.baseURL
}

// Execute 签名、发送并校验一次同步响应。
func (c *Client) Execute(ctx context.Context, path string, request any) (*Response, error) {
	req, expected, err := c.buildRequest(ctx, path, request)
	if err != nil {
		return nil, err
	}
	status, _, raw, err := paywire.DoWithTimeout(c.httpClient, req, MaxResponseBody, requestTimeout)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, &HTTPError{StatusCode: status}
	}
	return c.verifyResponse(raw, expected)
}

// VerifyDataSignature 对原始 data 或 resp_data 做验签和 JSON 结构检查。
// 此方法不核对交易身份，订单请使用 VerifyResponse 或 VerifyCallback。
func (c *Client) VerifyDataSignature(data []byte, sign string) error {
	if c == nil || c.keys == nil {
		return errors.New("汇付客户端未初始化")
	}
	if strings.TrimSpace(sign) == "" {
		return &SignatureError{Message: "缺少sign"}
	}
	if err := paywire.Object(data, MaxResponseBody); err != nil {
		return &SignatureError{Message: "data JSON不合法"}
	}
	return c.verifyRawData(data, sign)
}

// verifyRawData 仅用于已完成 JSON 结构检查的原始字节。
func (c *Client) verifyRawData(data []byte, sign string) error {
	if c.verifyContent(sign, string(data)) {
		return nil
	}
	// BSPay 老版本使用去除 HTML 转义的数据签名。只还原真正的 JSON
	// 转义，不改动双反斜杠表示的字面量、字段顺序、空格或金额尾零。
	if text := unescapeHTML(data); !bytes.Equal(text, data) && c.verifyContent(sign, string(text)) {
		return nil
	}
	return &SignatureError{Message: "data验签失败"}
}
func unescapeHTML(raw []byte) []byte {
	if !bytes.Contains(raw, []byte("\\u00")) {
		return raw
	}
	out := make([]byte, 0, len(raw))
	for len(raw) > 0 {
		if raw[0] == '\\' && len(raw) >= 2 {
			if len(raw) >= 6 {
				switch string(raw[:6]) {
				case "\\u003c":
					out = append(out, '<')
					raw = raw[6:]
					continue
				case "\\u003e":
					out = append(out, '>')
					raw = raw[6:]
					continue
				case "\\u0026":
					out = append(out, '&')
					raw = raw[6:]
					continue
				}
			}
			out = append(out, raw[:2]...)
			raw = raw[2:]
			continue
		}
		out = append(out, raw[0])
		raw = raw[1:]
	}
	return out
}
