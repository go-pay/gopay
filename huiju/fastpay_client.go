package huiju

// ============================================================================
// 汇聚「快捷支付家族」网关客户端(api.joinpay.com,JSON envelope)。
// 流程对照官方 PHP RequestUtil::doRequest:
//   data(业务字段)→JSON 串 → envelope{method,version,data,rand_str,sign_type=2,mch_no}
//   → 待签名串(字典序、排除 sign/sec_key)→ 商户私钥 MD5withRSA 加签 → sign
//   → (有敏感字段时)16 位明文 AES 密钥用平台公钥 PKCS1 加密 → sec_key
//   → POST JSON → 响应按【收到的原始字段值】重建待签名串、平台公钥验签 → 解析 data。
//
// ⚠️ 签名自洽:我对【发出去的确切 data 串】加签、joinpay 用同串验签;响应同理用【收到的确切串】。
// 故不必逐字节复刻 PHP 的 json_encode 转义,Go 用 SetEscapeHTML(false) 输出原始 UTF-8 即可。
// ============================================================================

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"strings"
	"time"

	"github.com/go-pay/gopay"
	"github.com/go-pay/gopay/internal/paywire"
)

// FastpayBaseURL 快捷支付家族网关(网银/快捷协议/快捷直接共用域名,path 各异)。
const FastpayBaseURL = "https://api.joinpay.com"

// FastpayClient 快捷支付网关客户端。持商户私钥(加签/解 sec_key)+ 平台公钥(验签/加 sec_key)。
type FastpayClient struct {
	security    FastpaySecurity
	MchNo       string
	priv        *rsa.PrivateKey
	platformPub *rsa.PublicKey
	baseURL     string
	httpClient  *http.Client
	requestCtx  context.Context
	signType    string
	entropy     io.Reader
	// NotifyURL 异步通知回调地址(公网),由 init 从配置注入;快捷直接支付未显式传 callback_url 时用它兜底。
	// 后端权威设置(不信前端),确保汇聚把支付结果 POST 回我们的 /pay/huijuFastpay/notify 触发入账。
	NotifyURL string
}

// NewFastpayClient accepts PEM or base64 DER merchant and platform keys.
func NewFastpayClient(mchNo, merchantPrivPEM, platformPubPEM, baseURL string) (*FastpayClient, error) {
	if mchNo == "" || strings.TrimSpace(mchNo) != mchNo || baseURL != "" && !paywire.BaseURL(baseURL) {
		return nil, errors.New("汇聚快捷:商户号(mch_no)为空")
	}
	priv, err := ParseRsaPrivateKey(merchantPrivPEM)
	if err != nil {
		return nil, fmt.Errorf("汇聚快捷:商户私钥解析失败: %w", err)
	}
	pub, err := ParseRsaPublicKey(platformPubPEM)
	if err != nil {
		return nil, fmt.Errorf("汇聚快捷:平台公钥解析失败: %w", err)
	}
	if baseURL == "" {
		baseURL = FastpayBaseURL
	}
	return &FastpayClient{
		MchNo: mchNo, priv: priv, platformPub: pub, baseURL: strings.TrimRight(baseURL, "/"),
		httpClient: &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
	}, nil
}

// WithTransport returns a client copy for a product-specific network path.
// Its request timeout and redirect policy are unchanged. It does not mutate
// the parent client, even when other products share the same credentials.
func (c *FastpayClient) WithTransport(rt http.RoundTripper) (*FastpayClient, error) {
	if c == nil || c.httpClient == nil || rt == nil {
		return nil, errors.New("汇聚客户端或传输配置无效")
	}
	client := *c
	hc := *c.httpClient
	hc.Transport = rt
	client.httpClient = &hc
	return &client, nil
}

// WithSignType selects the signature agreed with JoinPay. Existing clients use RSA (2).
// JoinPay RSA2 (3) uses SHA-512, including for callbacks.
func (c *FastpayClient) WithSignType(signType string) (*FastpayClient, error) {
	if c == nil || c.security != nil || (signType != "" && signType != "2" && signType != "3") {
		return nil, errors.New("汇聚快捷签名类型无效")
	}
	cloned := *c
	cloned.signType = signType
	return &cloned, nil
}

func (c *FastpayClient) signatureType() string {
	if c.signType == "" {
		return "2"
	}
	return c.signType
}

func (c *FastpayClient) signMessage(data string) (string, error) {
	if c.signatureType() == "2" {
		return RsaSignMD5(data, c.priv)
	}
	if c.priv == nil || c.priv.N == nil || c.priv.D == nil {
		return "", ErrInput
	}
	digest := sha512.Sum512([]byte(data))
	sig, err := rsa.SignPKCS1v15(rand.Reader, c.priv, crypto.SHA512, digest[:])
	return base64.StdEncoding.EncodeToString(sig), err
}

func (c *FastpayClient) verifyMessage(data, encoded string) bool {
	if c.platformPub == nil || c.platformPub.N == nil {
		return false
	}
	if c.signatureType() == "2" {
		return RsaVerifyMD5(data, encoded, c.platformPub)
	}
	sig, err := base64.StdEncoding.DecodeString(encoded)
	digest := sha512.Sum512([]byte(data))
	return err == nil && rsa.VerifyPKCS1v15(c.platformPub, crypto.SHA512, digest[:], sig) == nil
}

// WithContext returns a request-scoped copy without changing the shared client.
func (c *FastpayClient) WithContext(ctx context.Context) *FastpayClient {
	if c == nil {
		return nil
	}
	copyClient := *c
	copyClient.requestCtx = ctx
	return &copyClient
}

func (c *FastpayClient) context() context.Context {
	if c != nil && c.requestCtx != nil {
		return c.requestCtx
	}
	return context.Background()
}

// FastpayResp 解析+验签后的统一响应。
type FastpayResp struct {
	Method   string                 `json:"-"` // Signed notification kind, when provided.
	RespCode string                 // 受理响应码 SUCCESS/FAIL/UNKNOWN
	BizCode  string                 // 业务码
	BizMsg   string                 // 业务描述
	Data     map[string]interface{} `json:"-"` // data 内业务字段(已解 JSON)
	DataRaw  string                 `json:"-"` // data 原始 JSON 串
	Raw      string                 `json:"-"` // 整个响应原文(调试/落库)
}

// AcceptOK 受理成功(仅代表请求被受理,业务结果看 BizCode / 订单状态)。
func (r *FastpayResp) AcceptOK() bool { return r != nil && r.RespCode == "SUCCESS" }

// buildSignedParams 构造【已加签】的 envelope 参数(含 sign + 可选 sec_key)。
// 返回 map 便于两种用法:① JSON 报文(server-to-server 的 DoRequest);② 浏览器【表单提交】(网银/网关签约跳转银行页)。
// secKeyPlain 非空 = 本请求 data 里有 AES 加密的敏感字段,其 16 位明文 AES 密钥=secKeyPlain。
func (c *FastpayClient) buildSignedParams(method, version string, bizData map[string]interface{}, secKeyPlain string) (map[string]string, error) {
	if c == nil || c.MchNo == "" || len(secKeyPlain) != 0 && len(secKeyPlain) != 16 {
		return nil, ErrInput
	}
	dataJSON, err := marshalNoEscape(bizData)
	if err != nil {
		return nil, fmt.Errorf("data 序列化失败: %w", err)
	}
	rnd, err := c.randAlnum(32)
	if err != nil {
		return nil, err
	}
	signFields := map[string]string{
		"method":    method,
		"version":   version,
		"data":      dataJSON,
		"rand_str":  rnd,
		"sign_type": c.signatureType(),
		"mch_no":    c.MchNo,
	}
	sign, err := c.signMessage(FastpaySignString(signFields))
	if err != nil {
		return nil, fmt.Errorf("加签失败: %w", err)
	}
	params := map[string]string{
		"method": method, "version": version, "data": dataJSON,
		"rand_str": rnd, "sign_type": c.signatureType(), "mch_no": c.MchNo, "sign": sign,
	}
	if secKeyPlain != "" {
		secKeyEnc, e := RsaEncryptPKCS1(secKeyPlain, c.platformPub)
		if e != nil {
			return nil, fmt.Errorf("sec_key 加密失败: %w", e)
		}
		params["sec_key"] = secKeyEnc
	}
	return params, nil
}

// buildRequestBody 构造 JSON 报文(server-to-server 的 DoRequest 用)。抽出便于单测(不打 HTTP)。
func (c *FastpayClient) buildRequestBody(method, version string, bizData map[string]interface{}, secKeyPlain string) ([]byte, error) {
	params, err := c.buildSignedParams(method, version, bizData, secKeyPlain)
	if err != nil {
		return nil, err
	}
	body, err := marshalNoEscape(params)
	if err != nil {
		return nil, err
	}
	return []byte(body), nil
}

// DoRequest 完整一次调用:构造请求 → POST → 响应验签 + 解析。
func (c *FastpayClient) DoRequest(path, method, version string, bizData map[string]interface{}, secKeyPlain string) (*FastpayResp, error) {
	return c.DoRequestContext(c.context(), path, method, version, bizData, secKeyPlain)
}

// DoRequestContext sends one signed request with caller cancellation.
func (c *FastpayClient) DoRequestContext(ctx context.Context, path, method, version string, bizData map[string]interface{}, secKeyPlain string) (*FastpayResp, error) {
	if err := c.ready(ctx, path); err != nil {
		return nil, err
	}
	if method == MethodBatchRemit {
		return nil, ErrInput
	}
	if secKeyPlain != "" {
		if checkPrivateFields(method, bizData, true) != nil {
			return nil, ErrInput
		}
		if c.security != nil {
			return nil, ErrInput
		}
		body, err := c.buildRequestBody(method, version, bizData, secKeyPlain)
		if err != nil {
			return nil, err
		}
		return c.sendSigned(ctx, path, method, bizData, body)
	}
	return c.protected(ctx, path, method, version, bizData, nil)
}

func (c *FastpayClient) ready(ctx context.Context, path string) error {
	if ctx == nil || c == nil || c.MchNo == "" {
		return ErrInput
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if !paywire.BaseURL(c.baseURL) || !paywire.Path(path) {
		return paywire.ErrEndpoint
	}
	return nil
}

func (c *FastpayClient) protected(ctx context.Context, path, method, version string, biz map[string]any, sensitive map[string]string) (*FastpayResp, error) {
	return c.protectedFor(ctx, path, method, version, biz, sensitive, biz)
}

func (c *FastpayClient) protectedFor(ctx context.Context, path, method, version string, biz map[string]any, sensitive map[string]string, expected map[string]any) (*FastpayResp, error) {
	if err := c.ready(ctx, path); err != nil {
		return nil, err
	}
	params, err := c.seal(ctx, method, version, biz, sensitive)
	if err != nil {
		return nil, err
	}
	body, err := marshalNoEscape(params)
	if err != nil {
		return nil, ErrInput
	}
	return c.sendSigned(ctx, path, method, expected, []byte(body))
}

func (c *FastpayClient) seal(ctx context.Context, method, version string, biz map[string]any, sensitive map[string]string) (map[string]string, error) {
	if err := validateProduct(method, biz, sensitive); err != nil {
		return nil, err
	}
	params, err := c.keyService().SealFastpay(ctx, method, version, maps.Clone(biz), maps.Clone(sensitive))
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, gopay.SignatureErr
	}
	if len(sensitive) > 0 && params["sec_key"] == "" || params["mch_no"] != c.MchNo || params["sign_type"] != c.signatureType() || params["method"] != method || params["version"] != version || params["sign"] == "" {
		return nil, ErrIdentity
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err := checkSealedData(params, biz, sensitive); err != nil {
		return nil, err
	}
	return params, nil
}

func (c *FastpayClient) sendSigned(ctx context.Context, path, method string, biz map[string]any, raw []byte) (*FastpayResp, error) {
	req, err := c.signedRequest(ctx, path, raw)
	if err != nil {
		return nil, err
	}
	return c.doSigned(req, method, biz)
}

func (c *FastpayClient) signedRequest(ctx context.Context, path string, raw []byte) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+path, bytes.NewReader(raw))
	if err != nil {
		return nil, ErrInput
	}
	req.Header.Set("Content-Type", "application/json;charset=UTF-8")
	return req, nil
}

func (c *FastpayClient) doSigned(req *http.Request, method string, biz map[string]any) (*FastpayResp, error) {
	ctx := req.Context()
	status, _, wire, err := paywire.Do(c.httpClient, req, maxGatewayBody)
	if err != nil {
		return nil, err
	}
	if status != 200 {
		return nil, &GatewayHTTPError{StatusCode: status}
	}
	r, err := c.verified(ctx, wire)
	if err != nil {
		return nil, err
	}
	if r.Method != "" && r.Method != method || r.RespCode != "SUCCESS" && r.RespCode != "FAIL" && r.RespCode != "UNKNOWN" {
		return nil, ErrIdentity
	}
	for _, name := range []string{"mch_order_no", "merchant_order_no", "refund_order_no", "org_mch_order_no", "jp_order_no", "mch_no_trade", "trade_merchant_no", "org_mch_req_time"} {
		if echo := r.Data[name]; echo != nil && echo != "" {
			v, ok := echo.(string)
			if !ok {
				return nil, ErrIdentity
			}
			if want, _ := biz[name].(string); want != "" && want != v {
				return nil, ErrIdentity
			}
			// 单笔委托付款查询只上送订单号，报备商户在 remitResult 中按原始指令核对。
			if (name == "mch_no_trade" || name == "trade_merchant_no" && method != MethodRemitQuery) && biz[name] == nil {
				return nil, ErrIdentity
			}
		}
	}
	if r.AcceptOK() && r.BizCode == "JS000000" {
		if err := validateFastpayReceipt(method, biz, r); err != nil {
			return nil, err
		}
		switch method {
		case MethodFastpayQuery, MethodNetbankQuery:
			if r.Data["mch_order_no"] == nil || r.Data["mch_order_no"] == "" {
				return nil, ErrIdentity
			}
		case MethodFastpayRefund, MethodNetbankRefund, MethodFastpayRefundQuery:
			if r.Data["refund_order_no"] != biz["refund_order_no"] || r.Data["refund_order_no"] == nil {
				return nil, ErrIdentity
			}
		}
	}
	for _, name := range []string{"order_amount", "refund_amount", "paid_amount"} {
		if amount, _ := biz[name].(string); amount != "" && r.Data[name] != nil {
			text := BodyMap(r.Data).Get(name)
			if aggregateCents(text) == "" || aggregateCents(text) != aggregateCents(amount) {
				return nil, ErrIdentity
			}
		}
	}
	return r, nil
}

// parseAndVerify 解析响应、用平台公钥按【收到的原始字段值】重建待验签串验签、再解 data。抽出便于单测。
func (c *FastpayClient) parseAndVerify(raw []byte) (*FastpayResp, error) {
	return c.verified(c.context(), raw)
}

// verifiedFields normalizes sign_type once, before signature verification.
// The signed data string stays intact, including its escaping and monetary scale.
func (c *FastpayClient) verifiedFields(ctx context.Context, raw []byte) (map[string]string, error) {
	if ctx == nil || c == nil || c.MchNo == "" {
		return nil, ErrInput
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var fields map[string]json.RawMessage
	if err := paywire.DecodeObject(raw, maxGatewayBody, &fields); err != nil {
		return nil, err
	}
	params := map[string]string{}
	for k, v := range fields {
		if !aggregateOrder.MatchString(k) {
			return nil, paywire.ErrMessage
		}
		if len(v) == 0 || v[0] != '"' && string(v) != "null" && k != "sign_type" {
			return nil, paywire.ErrMessage
		}
		params[k] = rawJSONToString(v)
	}
	if _, present := params["resp_code"]; present && params["resp_code"] == "" {
		return nil, ErrIdentity
	}
	if params["mch_no"] != c.MchNo || params["sign_type"] != c.signatureType() || params["sign"] == "" || params["biz_code"] == "" {
		return nil, ErrIdentity
	}
	if err := c.keyService().VerifyFastpay(ctx, maps.Clone(params)); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, gopay.VerifySignatureErr
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return params, nil
}

func (c *FastpayClient) verified(ctx context.Context, raw []byte) (*FastpayResp, error) {
	params, err := c.verifiedFields(ctx, raw)
	if err != nil {
		return nil, err
	}
	r := &FastpayResp{Method: params["method"], RespCode: params["resp_code"], BizCode: params["biz_code"], BizMsg: params["biz_msg"], DataRaw: params["data"], Raw: string(raw)}
	if r.DataRaw != "" && r.DataRaw != "null" {
		if err := paywire.DecodeObject([]byte(r.DataRaw), maxGatewayBody, &r.Data); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// VerifyNotify accepts only an asynchronous signed envelope. It cannot be
// replaced by a synchronous response. Prefer product-specific parsers.
func (c *FastpayClient) VerifyNotify(raw []byte) (*FastpayResp, error) {
	r, err := c.parseAndVerify(raw)
	if err != nil {
		return nil, err
	}
	if r.RespCode != "" || r.Data == nil {
		return nil, ErrIdentity
	}
	return r, nil
}

// rawJSONToString 把响应一个字段的原始 JSON 值还原成参与签名的字符串:
// JSON 字符串→去引号(还原转义)、null→空串、数字/布尔→原样文本。务必用【收到的原始值】,不可重序列化。
func rawJSONToString(v json.RawMessage) string {
	s := string(bytes.TrimSpace(v))
	if s == "null" || s == "" {
		return ""
	}
	if s[0] == '"' {
		var str string
		if err := json.Unmarshal(v, &str); err == nil {
			return str
		}
	}
	return s
}

// marshalNoEscape JSON 序列化但不转义 HTML(<>&),输出原始 UTF-8(对齐 PHP JSON_UNESCAPED_UNICODE 风格)。
func marshalNoEscape(v interface{}) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "", err
	}
	// Encoder adds a newline that is not sent. The escaped outer envelope
	// can be larger than the signed data inside it.
	if buf.Len()-1 > maxGatewayBody {
		return "", paywire.ErrTooLarge
	}
	return string(bytes.TrimRight(buf.Bytes(), "\n")), nil
}

const fastpayAlnum = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"

// randAlnum 生成 n 位随机字母数字串(crypto/rand,非内存伪随机)。
func (c *FastpayClient) randAlnum(n int) (string, error) {
	reader := c.entropy
	if reader == nil {
		reader = rand.Reader
	}
	value := randomString(reader, n)
	if value == "" {
		return "", gopay.SignatureErr
	}
	return value, nil
}
