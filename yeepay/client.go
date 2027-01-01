// Package yeepay implements signed YOP v3 requests and notifications.
// It does not configure a global logger or HTTP client.
package yeepay

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-pay/gopay"
	"github.com/go-pay/gopay/internal/paywire"
	"github.com/yop-platform/yop-go-sdk/yop/request"
	"github.com/yop-platform/yop-go-sdk/yop/utils"
)

const (
	YeepaySuccessCode    = "00000"
	ProductNotOpenedCode = "00012"
	Gateway              = request.SERVER_ROOT
)

var (
	ErrIdentity = errors.New("yeepay: response identity mismatch")
	ErrConfig   = errors.New("yeepay: invalid client or key configuration")
	ErrGateway  = errors.New("yeepay: gateway did not confirm success")
	tokenID     = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,128}$`)
)

type BusinessError struct {
	Code    string
	Message string `json:"-"`
}

func (e *BusinessError) Error() string {
	if e == nil || !tokenID.MatchString(e.Code) {
		return "易宝业务失败"
	}
	return "易宝业务失败: code=" + e.Code
}

type HTTPError struct{ StatusCode int }

func (e *HTTPError) Error() string { return fmt.Sprintf("yeepay: HTTP %d", e.StatusCode) }

// Config holds routing metadata only. Bind a separate security implementation
// per app, merchant, environment and key generation.
type Config struct {
	AppKey, MerchantNo, ParentMerchantNo, ServerRoot string
	HTTPClient                                       *http.Client
}

type Client struct {
	AppKey, MerchantNo, ParentMerchantNo, ServerRoot string
	security                                         Security
	httpClient                                       *http.Client
}

// RequestEvidence contains the authenticated result of a product request.
// Result is exposed only after the SDK has applied the response envelope and
// signature policy. Key material stays inside Client.
type RequestEvidence struct {
	Result               json.RawMessage
	RequestAuthenticated bool
	ResponseSigned       bool
}

// Configured reports whether the client has a usable merchant identity and
// security implementation. It never exposes private or platform key material.
func (c *Client) Configured() bool {
	return c != nil && c.security != nil && tokenID.MatchString(c.AppKey) && tokenID.MatchString(c.MerchantNo) && tokenID.MatchString(c.ParentMerchantNo) && paywire.BaseURL(c.ServerRoot)
}

// AuthenticatedEndpoint reports whether this client uses the official YOP
// endpoint with the standard certificate-verifying HTTPS transport. A custom
// RoundTripper or TLS dialer cannot establish that policy from the URL alone.
func (c *Client) AuthenticatedEndpoint() bool {
	if c == nil || c.httpClient == nil || strings.TrimRight(c.ServerRoot, "/") != strings.TrimRight(Gateway, "/") {
		return false
	}
	base := c.httpClient.Transport
	if base == nil {
		base = http.DefaultTransport
	}
	transport, ok := base.(*http.Transport)
	if !ok || transport == nil || transport.DialTLS != nil || transport.DialTLSContext != nil {
		return false
	}
	cfg := transport.TLSClientConfig
	if cfg == nil {
		return true
	}
	endpoint, err := url.Parse(Gateway)
	return err == nil && endpoint.Scheme == "https" && !cfg.InsecureSkipVerify &&
		(cfg.ServerName == "" || strings.EqualFold(cfg.ServerName, endpoint.Hostname()))
}

// NewClient uses parsed merchant and platform keys locally. For an isolated
// key service use NewClientWithSecurity. No private material is exported.
func NewClient(appKey, merchantNo, parentMerchantNo, isvPrivateKey, platformPublicKey, serverRoot string) (*Client, error) {
	keys, err := NewRSA(isvPrivateKey, platformPublicKey)
	if err != nil {
		return nil, err
	}
	return NewClientWithSecurity(Config{AppKey: appKey, MerchantNo: merchantNo, ParentMerchantNo: parentMerchantNo, ServerRoot: serverRoot}, keys)
}

func NewClientWithSecurity(cfg Config, keys Security) (*Client, error) {
	if cfg.ParentMerchantNo == "" {
		cfg.ParentMerchantNo = cfg.MerchantNo
	}
	if cfg.ServerRoot == "" {
		cfg.ServerRoot = Gateway
	}
	if keys == nil || !tokenID.MatchString(cfg.AppKey) || !tokenID.MatchString(cfg.MerchantNo) || !tokenID.MatchString(cfg.ParentMerchantNo) || !paywire.BaseURL(cfg.ServerRoot) {
		return nil, ErrConfig
	}
	return &Client{AppKey: cfg.AppKey, MerchantNo: cfg.MerchantNo, ParentMerchantNo: cfg.ParentMerchantNo, ServerRoot: strings.TrimSuffix(cfg.ServerRoot, "/"), security: keys, httpClient: paywire.Client(cfg.HTTPClient)}, nil
}

// SetHttpClient configures a client before concurrent use.
func (c *Client) SetHttpClient(h *http.Client) *Client {
	if c != nil && h != nil {
		c.httpClient = paywire.Client(h)
	}
	return c
}

func (c *Client) WithHttpClient(h *http.Client) (*Client, error) {
	if c == nil || h == nil {
		return nil, ErrConfig
	}
	clone := *c
	return clone.SetHttpClient(h), nil
}

// BuildRequest validates and signs without sending. Signing uses the
// canonical query (single RFC 3986 encoding), while the form on the wire
// follows the official Go SDK's additional value encoding.
func (c *Client) BuildRequest(ctx context.Context, method, route string, params map[string]string) (*http.Request, error) {
	if ctx == nil || c == nil || c.security == nil {
		return nil, ErrConfig
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	values, wire := url.Values{}, url.Values{}
	seen := make(map[string]bool, len(params))
	for name, v := range params {
		if v == "" {
			continue
		}
		k := strings.ToLower(name)
		if !tokenID.MatchString(name) || seen[k] || !utf8.ValidString(v) {
			return nil, ErrInput
		}
		seen[k] = true
		if k == "merchantno" && (v != c.MerchantNo || name != "merchantNo") ||
			k == "parentmerchantno" && (v != c.ParentMerchantNo || name != "parentMerchantNo") {
			return nil, ErrIdentity
		}
		values.Set(name, v)
		if method == http.MethodPost {
			wire.Set(name, url.QueryEscape(v))
		} else {
			wire.Set(name, normalize(v))
		}
	}
	// YOP v3 按已编码的完整 key=value 排序。键名互为前缀时，按键排序会产生不同的摘要。
	canon := utils.GetCanonicalQueryString(values)
	var payload, query, post string
	if method == "POST" {
		payload = canon
		post = wire.Encode()
	} else {
		query = canon
	}
	req, err := c.unsignedRequest(ctx, method, route, post)
	if err != nil {
		return nil, paywire.ErrEndpoint
	}
	if method == "POST" {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded;charset=utf-8")
	} else {
		req.URL.RawQuery = wire.Encode()
	}
	return c.signRequest(req, route, query, payload)
}

func (c *Client) signRequest(req *http.Request, route, query, payload string) (*http.Request, error) {
	ctx := req.Context()
	var id [16]byte
	// crypto/rand.Read always fills the slice on the supported Go toolchains.
	rand.Read(id[:])
	id[6] = id[6]&0x0f | 0x40
	id[8] = id[8]&0x3f | 0x80
	requestID := fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:])
	hash := sha256.Sum256([]byte(payload))
	timestamp := time.Now().UTC().Format(time.RFC3339)
	input := SignInput{AppKey: c.AppKey, MerchantNo: c.MerchantNo, Method: req.Method, Path: route, Timestamp: timestamp, RequestID: requestID, Query: query, ContentSHA256: hex.EncodeToString(hash[:])}
	signature, err := c.security.SignRequest(ctx, input)
	if err != nil || len(signature) == 0 {
		return nil, securityError(ctx, gopay.SignatureErr)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	req.Header.Set("x-yop-appkey", input.AppKey)
	req.Header.Set("x-yop-request-id", input.RequestID)
	req.Header.Set("x-yop-content-sha256", input.ContentSHA256)
	req.Header.Set("Authorization", "YOP-RSA2048-SHA256 "+input.auth()+"/"+signedHeaders+"/"+base64.RawURLEncoding.EncodeToString(signature)+"$SHA256")
	return req, nil
}

func normalize(s string) string { return strings.ReplaceAll(url.QueryEscape(s), "+", "%20") }

func securityError(ctx context.Context, fallback error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return fallback
}

func (c *Client) PostForm(route string, params map[string]string) (json.RawMessage, error) {
	return c.PostFormContext(context.Background(), route, params)
}
func (c *Client) PostFormContext(ctx context.Context, route string, params map[string]string) (json.RawMessage, error) {
	return c.execute(ctx, "POST", route, params)
}
func (c *Client) GetQuery(route string, params map[string]string) (json.RawMessage, error) {
	return c.GetQueryContext(context.Background(), route, params)
}
func (c *Client) GetQueryContext(ctx context.Context, route string, params map[string]string) (json.RawMessage, error) {
	return c.execute(ctx, "GET", route, params)
}

// RequestContext sends a product request through the SDK's signing, transport,
// response-size and response-verification boundaries. It is intended for
// products whose business adapter needs the original verified result while
// keeping key material private to the SDK.
func (c *Client) RequestContext(ctx context.Context, method, route string, params map[string]string, requireResponseSignature bool) (RequestEvidence, error) {
	if ctx == nil || c == nil || !c.Configured() {
		return RequestEvidence{}, ErrConfig
	}
	req, err := c.BuildRequest(ctx, method, route, params)
	if err != nil {
		return RequestEvidence{}, err
	}
	status, headers, raw, err := paywire.Do(c.httpClient, req, paywire.Limit)
	if err != nil {
		return RequestEvidence{}, err
	}
	if status != http.StatusOK {
		return RequestEvidence{}, &HTTPError{StatusCode: status}
	}
	signatures := headers.Values("X-Yop-Sign")
	if len(signatures) > 1 {
		return RequestEvidence{}, gopay.VerifySignatureErr
	}
	if len(signatures) == 1 {
		result, verifyErr := c.VerifyResponse(ctx, headers, raw)
		if verifyErr != nil {
			return RequestEvidence{}, verifyErr
		}
		return RequestEvidence{Result: result, RequestAuthenticated: c.AuthenticatedEndpoint(), ResponseSigned: true}, nil
	}
	if requireResponseSignature {
		return RequestEvidence{}, gopay.VerifySignatureErr
	}
	result, decodeErr := decodeEnvelope(raw)
	if decodeErr != nil {
		return RequestEvidence{}, decodeErr
	}
	return RequestEvidence{Result: result, RequestAuthenticated: c.AuthenticatedEndpoint()}, nil
}

func (c *Client) execute(ctx context.Context, method, route string, params map[string]string) (json.RawMessage, error) {
	req, err := c.BuildRequest(ctx, method, route, params)
	if err != nil {
		return nil, err
	}
	return c.sendRequest(req, route, params)
}

func (c *Client) sendRequest(req *http.Request, route string, params map[string]string) (json.RawMessage, error) {
	status, h, raw, err := paywire.Do(c.httpClient, req, paywire.Limit)
	if err != nil {
		return nil, err
	}
	if status != 200 {
		return nil, &HTTPError{status}
	}
	result, err := c.VerifyResponse(req.Context(), h, raw)
	if err != nil {
		return nil, err
	}
	return c.checkResult(route, params, result)
}

// VerifyResponse authenticates the entire YOP envelope before exposing result.
// The operation-specific methods additionally bind the original identifiers.
func (c *Client) VerifyResponse(ctx context.Context, h http.Header, raw []byte) (json.RawMessage, error) {
	if c == nil || c.security == nil || ctx == nil {
		return nil, ErrConfig
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(raw) > paywire.Limit {
		return nil, paywire.ErrTooLarge
	}
	if len(h.Values("X-Yop-Sign")) != 1 || len(h.Values("X-Yop-Sign-Serial-No")) > 1 {
		return nil, gopay.VerifySignatureErr
	}
	signature := h.Get("X-Yop-Sign")
	if signature == "" || len(signature) > 2048 || c.security.VerifyResponse(ctx, h.Get("X-Yop-Sign-Serial-No"), raw, signature) != nil {
		return nil, securityError(ctx, gopay.VerifySignatureErr)
	}
	return decodeEnvelope(raw)
}

func decodeEnvelope(raw []byte) (json.RawMessage, error) {
	var envelope struct {
		State  string
		Result json.RawMessage
		Error  json.RawMessage
	}
	if err := paywire.DecodeObject(raw, paywire.Limit, &envelope); err != nil {
		return nil, err
	}
	if envelope.State != "" && envelope.State != "SUCCESS" || len(envelope.Error) != 0 && string(envelope.Error) != "null" {
		return nil, ErrGateway
	}
	if len(envelope.Result) == 0 || envelope.Result[0] != '{' {
		return nil, paywire.ErrMessage
	}
	return envelope.Result, nil
}

type resultFields struct {
	OrderAmount, RefundAmount                                                        json.RawMessage
	Code, Message, ReturnCode, ReturnMsg, ErrorCode, ErrorMsg, BatchNo, Status       string
	MerchantNo, ParentMerchantNo, OrderID, RequestNo, RefundRequestID, UniqueOrderNo string
}

func (c *Client) checkResult(route string, input map[string]string, raw json.RawMessage) (json.RawMessage, error) {
	var f resultFields
	if json.Unmarshal(raw, &f) != nil {
		return nil, paywire.ErrMessage
	}
	if f.MerchantNo != "" && f.MerchantNo != c.MerchantNo || f.ParentMerchantNo != "" && f.ParentMerchantNo != c.ParentMerchantNo {
		return nil, ErrIdentity
	}
	for k, v := range map[string]string{"orderId": f.OrderID, "requestNo": f.RequestNo, "refundRequestId": f.RefundRequestID, "uniqueOrderNo": f.UniqueOrderNo} {
		if v != "" && input[k] != "" && v != input[k] {
			return nil, ErrIdentity
		}
	}
	if err := resultCode(route, f); err != nil {
		var business *BusinessError
		if errors.As(err, &business) {
			return raw, err
		}
		return nil, err
	}
	switch route {
	case accountBalancePath, allBalancesPath, accountBookQueryPath:
		if err := c.checkAccountIdentity(raw, input); err != nil {
			return nil, err
		}
	case aggregateClosePath, tradeClosePath:
		if err := checkCloseResult(raw); err != nil {
			return nil, err
		}
	case cashierPath, aggregatePath, orderPath, yjzfRoot + "firstpayrequest", yjzfRoot + "bindpayrequest", yjzfRoot + "sendsms", yjzfRoot + "paymentconfirm":
		if err := checkOrderResult(route, input, raw); err != nil {
			return nil, err
		}
	case accountPayoutPath, supplierPayoutPath:
		// 企业付款应答回传商户请求号。商户号和付款金额属于查询及通知，
		// 如应答一并返回则核对原值，不能把本地金额补到报文中。
		if f.RequestNo == "" || f.RequestNo != input["requestNo"] ||
			!matchesAmountEcho(f.OrderAmount, input["orderAmount"]) {
			return nil, ErrIdentity
		}
	case "/rest/v1.0/balance/transfer_send":
		if f.BatchNo == "" || f.BatchNo != input["batchNo"] || f.OrderID == "" || f.OrderID != input["orderId"] {
			return nil, ErrIdentity
		}
	case refundPath:
		if f.RefundRequestID == "" || f.RefundRequestID != input["refundRequestId"] {
			return nil, ErrIdentity
		}
		if !matchesAmountEcho(f.RefundAmount, input["refundAmount"]) {
			return nil, ErrIdentity
		}
	case orderQueryPath, refundQueryPath, accountPayoutQueryPath:
		if f.MerchantNo != c.MerchantNo || f.Status == "" {
			return nil, ErrIdentity
		}
		if route == accountPayoutQueryPath {
			if f.RequestNo == "" || f.RequestNo != input["requestNo"] {
				return nil, ErrIdentity
			}
		} else if f.OrderID == "" || f.OrderID != input["orderId"] || route == refundQueryPath && (f.RefundRequestID == "" || f.RefundRequestID != input["refundRequestId"]) {
			return nil, ErrIdentity
		}
	}
	return raw, nil
}

func resultCode(route string, f resultFields) error {
	expected := ""
	code, message := f.Code, f.Message
	switch route {
	case orderPath, orderQueryPath, refundPath, refundQueryPath, tradeClosePath:
		expected = "OPR00000"
	case "/rest/v1.0/balance/transfer_send", "/rest/v1.0/balance/transfer_query":
		expected, code, message = "BAC001", f.ErrorCode, f.ErrorMsg
	case cashierPath, aggregatePath, aggregateClosePath:
		expected = YeepaySuccessCode
	case yjzfRoot + "firstpayrequest", yjzfRoot + "bindpayrequest", yjzfRoot + "sendsms", yjzfRoot + "paymentconfirm":
		expected = "CAS00000"
	case cardBINPath:
		expected = "NOP00000"
	case accountPayoutPath, accountPayoutQueryPath, supplierPayoutPath, rechargePath, rechargeQueryPath,
		accountBalancePath, allBalancesPath, accountBookQueryPath:
		if f.Code != "" && f.Code != YeepaySuccessCode {
			return ErrGateway
		}
		expected, code, message = "UA00000", f.ReturnCode, f.ReturnMsg
		if route == accountBookQueryPath {
			expected = "AM00000"
		}
	default:
		// Generic endpoints may use a product-specific returnCode. No terminal
		// status is inferred from a missing code.
		if code == "" || code == YeepaySuccessCode || code == "OPR00000" || code == "CAS00000" {
			return nil
		}
	}
	if code == "" {
		return paywire.ErrMessage
	}
	if code != expected {
		return &BusinessError{Code: code, Message: message}
	}
	return nil
}
