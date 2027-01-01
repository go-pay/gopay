package huiju

import (
	"context"
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/go-pay/gopay/internal/paywire"
)

var (
	kSuccess = []byte("success")
)

type JoinClient struct {
	MerchantNo string
	apiKey     string
	aggregate  AggregateSecurity
	isProd     bool
	BaseURL    string // 可选：覆盖默认基地址，实现环境切换
	logger     Logger
	requestCtx context.Context
	httpClient *http.Client
}

// Configured reports whether the client has the merchant identity and the
// signing material required for authenticated JoinPay operations. It never
// exposes the API key to callers.
func (c *JoinClient) Configured() bool {
	return c != nil && strings.TrimSpace(c.MerchantNo) != "" && c.apiKey != ""
}

// VerifyNotification verifies a legacy short-form callback with this client's
// signing material. The signing key remains inside the SDK boundary.
func (c *JoinClient) VerifyNotification(notify *JoinNotifyRequest, signType string) (bool, string) {
	if !c.Configured() || notify == nil || notify.R1MerchantNo != c.MerchantNo {
		return false, ""
	}
	return VerifyPayResultSign(c.apiKey, signType, notify)
}

// VerifyResponse verifies a legacy payment response with this client's
// signing material. The signing key remains inside the SDK boundary.
func (c *JoinClient) VerifyResponse(response Response) (bool, string) {
	if !c.Configured() {
		return false, ""
	}
	switch r := response.(type) {
	case *Notify:
		if r == nil || r.R1MerchantNo != c.MerchantNo {
			return false, ""
		}
	case *RefundNotifyResponse:
		if r == nil || r.R1MerchantNo != c.MerchantNo {
			return false, ""
		}
	case *LegacyPayoutNotify:
		if r == nil || r.UserNo != c.MerchantNo {
			return false, ""
		}
	}
	return Verify(response, c.apiKey)
}

// VerifyPaymentEnvelope verifies a legacy payment envelope using the product
// signature contract selected by kind. The caller supplies only the raw
// response and the documented product kind.
func (c *JoinClient) VerifyPaymentEnvelope(raw []byte, kind string) (bool, string, error) {
	return c.VerifyPaymentResponse(raw, kind)
}

// VerifyBalanceResponse verifies a menu-108 account or advance balance
// response without exposing the client's signing key to the caller.
func (c *JoinClient) VerifyBalanceResponse(raw []byte, product string) (bool, string, error) {
	switch product {
	case "withdrawable":
		return c.VerifyPaymentEnvelope(raw, "account")
	case "receipt":
		return c.VerifyPaymentEnvelope(raw, "advance")
	default:
		return false, "", ErrInput
	}
}

// Logger is configured before concurrent use and receives only safe metadata.
type Logger interface {
	Printf(format string, args ...any)
}

// SetLogger sets an optional logger before the client starts serving requests.
func (c *JoinClient) SetLogger(logger Logger) { c.logger = logger }

// SetHTTPClient configures transport before concurrent use.
func (c *JoinClient) SetHTTPClient(client *http.Client) {
	if c != nil && client != nil {
		c.httpClient = client
	}
}

// WithHTTPClient returns a request-client copy using the supplied HTTP policy.
// The parent client remains unchanged, which is useful when different product
// families use different egress or timeout policies.
func (c *JoinClient) WithHTTPClient(client *http.Client) (*JoinClient, error) {
	if c == nil || client == nil {
		return nil, errors.New("汇聚HTTP客户端配置为空")
	}
	copyClient := *c
	copyClient.httpClient = client
	return &copyClient, nil
}

// WithContext returns a request-scoped copy; it never changes the shared client.
func (c *JoinClient) WithContext(ctx context.Context) *JoinClient {
	if c == nil {
		return nil
	}
	copyClient := *c
	copyClient.requestCtx = ctx
	return &copyClient
}

func (c *JoinClient) context() context.Context {
	if c != nil && c.requestCtx != nil {
		return c.requestCtx
	}
	return context.Background()
}

func (c *JoinClient) logf(format string, args ...any) {
	if c.logger != nil {
		c.logger.Printf(format, args...)
	}
}

// New 保留旧版无错误返回值的构造函数。新接入推荐使用 NewClient。
func New(merchantNo, apiKey string, isProd bool) *JoinClient {
	client := &JoinClient{MerchantNo: merchantNo, apiKey: apiKey, isProd: isProd}
	if apiKey != "" {
		client.aggregate = md5Security{key: apiKey}
	}
	return client
}

// NewClient 配置汇聚聚合支付客户端。非生产环境应另行设置受控网关地址。
func NewClient(merchantNo, apiKey string, isProd bool) (*JoinClient, error) {
	if strings.TrimSpace(merchantNo) == "" {
		return nil, errors.New("汇聚商户号不能为空")
	}
	if strings.TrimSpace(apiKey) == "" {
		return nil, errors.New("汇聚商户密钥不能为空")
	}
	if strings.TrimSpace(apiKey) != apiKey || strings.TrimSpace(merchantNo) != merchantNo {
		return nil, ErrInput
	}
	return New(merchantNo, apiKey, isProd), nil
}

// UniPayApi is the historical .action prepay. Prefer AggregatePrepay.
// For ALIPAY_H5 only, ASCII pluses in the product name and description
// become full-width pluses before signing. The caller's input stays intact.
func (c *JoinClient) UniPayApi(input BodyMap) (*UniPayApiResponse, error) {
	if c == nil || c.apiKey == "" {
		return nil, ErrInput
	}
	if err := c.context().Err(); err != nil {
		return nil, err
	}
	f, err := c.prepayForm(input)
	if err != nil {
		return nil, err
	}
	b := BodyMap{}
	for k, v := range f {
		value := v[0]
		if f.Get("q1_FrpCode") == TradeType_Ali_H5 && (k == "p5_ProductName" || k == "p6_ProductDesc") {
			if !utf8.ValidString(value) {
				return nil, ErrInput
			}
			// A second form decode at a legacy gateway can turn '+' into a
			// space. Sign and send the very same display text, without escaping it here.
			value = strings.ReplaceAll(value, "+", "＋")
		}
		b[k] = value
	}
	raw, err := c.legacyFormWithSigner(joinURL_UniPayApi, b, unionPrepayFields, func(values BodyMap) string {
		return buildUniPayReqSign(values, c.apiKey)
	})
	if err != nil {
		return nil, err
	}
	var out UniPayApiResponse
	if json.Unmarshal(raw, &out) != nil || out.R6FrpCode != b.Get("q1_FrpCode") || out.R4Cur != "1" || aggregateCents(out.R3Amount) != aggregateCents(b.Get("p3_Amount")) {
		return nil, ErrIdentity
	}
	return &out, nil
}

// Refund verifies the legacy gateway result. New integrations use SubmitRefund.
func (c *JoinClient) Refund(input BodyMap) (*RefundResponse, error) {
	if !aggregateOrder.MatchString(input.Get("p2_OrderNo")) || !aggregateOrder.MatchString(input.Get("p3_RefundOrderNo")) || len(input.Get("p3_RefundOrderNo")) > 30 || aggregateCents(input.Get("p4_RefundAmount")) == "" {
		return nil, ErrInput
	}
	raw, err := c.legacyForm(joinURL_Refund, input, legacyRefundResponseFields)
	if err != nil {
		return nil, err
	}
	var out RefundResponse
	if json.Unmarshal(raw, &out) != nil || out.R3RefundOrderNo != input.Get("p3_RefundOrderNo") || aggregateCents(out.R4RefundAmount) != aggregateCents(input.Get("p4_RefundAmount")) {
		return nil, ErrIdentity
	}
	return &out, nil
}

// VerifyPayResultSign verifies only the legacy short form and never returns
// a calculated signature for a failed verification.
func VerifyPayResultSign(apiKey string, signType string, notifyRsp *JoinNotifyRequest) (ok bool, sign string) {
	sign, err := buildPayResultSign(apiKey, signType, notifyRsp)
	if err != nil {
		return false, ""
	}
	ok = hmac.Equal([]byte(sign), []byte(strings.ToUpper(notifyRsp.Hmac)))
	if !ok {
		return false, ""
	}
	return true, sign
}

// BuildNotificationSignature creates the protocol signature for a legacy
// short-form callback without exposing the client's API key.
func (c *JoinClient) BuildNotificationSignature(notify *JoinNotifyRequest, signType string) (string, error) {
	if !c.Configured() || notify == nil {
		return "", ErrInput
	}
	if notify.R1MerchantNo != c.MerchantNo {
		return "", ErrIdentity
	}
	return buildPayResultSign(c.apiKey, signType, notify)
}

func buildPayResultSign(apiKey string, signType string, notifyRsp *JoinNotifyRequest) (string, error) {
	if apiKey == "" || notifyRsp == nil || signType != SignType_MD5 && signType != SignType_HMAC_SHA256 {
		return "", ErrInput
	}
	body := make(BodyMap)
	body.Set("r1_MerchantNo", notifyRsp.R1MerchantNo)
	body.Set("r2_OrderNo", notifyRsp.R2OrderNo)
	body.Set("r3_Amount", notifyRsp.R3Amount)
	body.Set("r4_Cur", notifyRsp.R4Cur)
	body.Set("r5_Mp", notifyRsp.R5Mp)
	body.Set("r6_Status", notifyRsp.R6Status)
	body.Set("r7_TrxNo", notifyRsp.R7TrxNo)
	body.Set("r8_BankOrderNo", notifyRsp.R8BankOrderNo)
	body.Set("r9_BankTrxNo", notifyRsp.R9BankTrxNo)
	body.Set("ra_PayTime", notifyRsp.RaPayTime)
	body.Set("rb_DealTime", notifyRsp.RbDealTime)
	body.Set("rc_BankCode", notifyRsp.RcBankCode)

	signStr := SortJoinSignParams(apiKey, body)
	var hashSign []byte
	if signType == SignType_MD5 {
		hash := md5.New()
		hash.Write([]byte(signStr))
		hashSign = hash.Sum(nil)
	} else {
		hash := hmac.New(sha256.New, []byte(apiKey))
		hash.Write([]byte(signStr))
		hashSign = hash.Sum(nil)
	}
	return strings.ToUpper(hex.EncodeToString(hashSign)), nil
}

// ParseJoinNotifyResult parses only the legacy, short-form callback.
// For tradeRt use VerifyPaymentNotify instead.
func ParseJoinNotifyResult(req *http.Request) (*JoinNotifyRequest, error) {
	if req == nil || req.URL == nil {
		return nil, ErrInput
	}
	var raw []byte
	switch req.Method {
	case "GET":
		raw = []byte(req.URL.RawQuery)
	case "POST":
		ct, _, err := mime.ParseMediaType(req.Header.Get("Content-Type"))
		if err != nil || ct != "application/x-www-form-urlencoded" || req.URL.RawQuery != "" || req.Body == nil {
			return nil, ErrInput
		}
		raw, err = io.ReadAll(io.LimitReader(req.Body, maxGatewayBody+1))
		if err != nil {
			return nil, paywire.ErrMessage
		}
	default:
		return nil, ErrInput
	}
	v, err := paywire.Form(raw)
	if err != nil {
		return nil, err
	}
	for k := range v {
		if k != "hmac" && !slices.Contains(payNoticeFields[1:13], k) {
			return nil, ErrInput
		}
	}
	n := JoinNotifyRequest{
		R1MerchantNo: v.Get("r1_MerchantNo"), R2OrderNo: v.Get("r2_OrderNo"),
		R3Amount: v.Get("r3_Amount"), R4Cur: v.Get("r4_Cur"), R5Mp: v.Get("r5_Mp"),
		R6Status: v.Get("r6_Status"), R7TrxNo: v.Get("r7_TrxNo"),
		R8BankOrderNo: v.Get("r8_BankOrderNo"), R9BankTrxNo: v.Get("r9_BankTrxNo"),
		RaPayTime: v.Get("ra_PayTime"), RbDealTime: v.Get("rb_DealTime"),
		RcBankCode: v.Get("rc_BankCode"), Hmac: v.Get("hmac"),
	}
	if n.R1MerchantNo == "" || n.R2OrderNo == "" || n.R4Cur != "1" || aggregateCents(n.R3Amount) == "" || n.R6Status == "" || n.Hmac == "" {
		return nil, ErrInput
	}
	return &n, nil
}

func AckNotification(w http.ResponseWriter) {
	w.WriteHeader(http.StatusOK)
	w.Write(kSuccess)
}

func (c *JoinClient) postJSON(reqURL string, body BodyMap) (bytes []byte, err error) {
	bm, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	return c.send(reqURL, "application/json", bm)
}

func (c *JoinClient) postForm(reqURL string, body BodyMap) (bytes []byte, err error) {
	values := url.Values{}
	for k := range body {
		values.Set(k, body.Get(k))
	}
	return c.send(reqURL, "application/x-www-form-urlencoded", []byte(values.Encode()))
}

func md5Upper(s string) string {
	sum := md5.Sum([]byte(s))
	return strings.ToUpper(hex.EncodeToString(sum[:]))
}

// OnlinePay returns a legacy gateway launch page, never payment evidence.
func (c *JoinClient) OnlinePay(body BodyMap) ([]byte, error) {
	return c.legacyForm(joinURL_OnlinePay, body, nil)
}

func (c *JoinClient) QueryOrder(body BodyMap) ([]byte, error) {
	if !aggregateOrder.MatchString(body.Get("p2_OrderNo")) {
		return nil, ErrInput
	}
	return c.legacyForm(joinURL_QueryOrder, body, legacyOrderQueryResponseFields)
}

func (c *JoinClient) QueryRefund(body BodyMap) ([]byte, error) {
	if !aggregateOrder.MatchString(body.Get("p2_RefundOrderNo")) {
		return nil, ErrInput
	}
	return c.legacyForm(joinURL_QueryRefund, body, legacyRefundQueryResponseFields)
}

func (c *JoinClient) legacyForm(endpoint string, input BodyMap, fields []string) ([]byte, error) {
	return c.legacyFormWithSigner(endpoint, input, fields, func(values BodyMap) string {
		return md5Upper(SortJoinSignParams(c.apiKey, values))
	})
}

func (c *JoinClient) legacyFormWithSigner(endpoint string, input BodyMap, fields []string, signer func(BodyMap) string) ([]byte, error) {
	if c == nil || len(input) == 0 || c.apiKey == "" || c.MerchantNo == "" {
		return nil, ErrInput
	}
	if signer == nil {
		return nil, ErrInput
	}
	b := maps.Clone(input)
	if b.Get("p1_MerchantNo") != "" && b.Get("p1_MerchantNo") != c.MerchantNo {
		return nil, ErrIdentity
	}
	if _, exists := b["hmac"]; exists {
		return nil, ErrInput
	}
	for _, value := range b {
		switch value.(type) {
		case string, json.Number, int, int64, uint, uint64:
		default:
			return nil, ErrInput
		}
	}
	b.Set("p1_MerchantNo", c.MerchantNo)
	b.Set("hmac", signer(b))
	raw, err := c.postForm(c.url(endpoint), b)
	if err != nil {
		return nil, err
	}
	if fields == nil {
		return raw, nil
	}
	m, err := c.verifyAggregate(c.context(), endpoint, raw, fields)
	if err != nil {
		return nil, err
	}
	if endpoint == joinURL_QueryRefund {
		if m["r3_RefundOrderNo"] != b.Get("p2_RefundOrderNo") {
			return nil, ErrIdentity
		}
	} else if m["r2_OrderNo"] != b.Get("p2_OrderNo") {
		return nil, ErrIdentity
	}
	if endpoint == joinURL_UniPayApi && (m["r0_Version"] != "2.6" && m["r0_Version"] != "1.0" ||
		b.Get("p7_Mp") != "" && m["r5_Mp"] != b.Get("p7_Mp")) {
		return nil, ErrIdentity
	}
	return raw, nil
}

func (c *JoinClient) VerifyPaymentResponse(raw []byte, kind string) (bool, string, error) {
	if !c.Configured() {
		return false, "", ErrInput
	}
	r, ok, sig, err := signedPayment(raw, kind, c.apiKey)
	if !ok || err != nil {
		return false, "", err
	}
	if r.data["userNo"] != c.MerchantNo {
		return false, "", ErrIdentity
	}
	return true, sig, nil
}

// SetBaseURL 为当前商户指定受控网关地址。
func (c *JoinClient) SetBaseURL(base string) { c.BaseURL = base }

func (c *JoinClient) url(u string) string {
	if c.BaseURL != "" {
		return strings.Replace(u, wx_base_url, strings.TrimRight(c.BaseURL, "/")+"/", 1)
	}
	return u
}

// NotifyHandler 解析并验证旧聚合支付回调。只有 onOK 成功接收回调后才应答 success。
func (c *JoinClient) NotifyHandler(signType string, onOK func(*JoinNotifyRequest) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !c.Configured() || onOK == nil {
			http.Error(w, "fail", http.StatusServiceUnavailable)
			return
		}
		notify, err := ParseJoinNotifyResult(r)
		if err != nil {
			http.Error(w, "fail", http.StatusBadRequest)
			return
		}
		if ok, _ := c.VerifyNotification(notify, signType); !ok {
			http.Error(w, "invalid signature", http.StatusBadRequest)
			return
		}
		if err := onOK(notify); err != nil {
			http.Error(w, "fail", http.StatusInternalServerError)
			return
		}
		AckNotification(w)
	}
}
