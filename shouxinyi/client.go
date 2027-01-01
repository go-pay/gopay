// Package shouxinyi 封装首信易支付的加密请求、签名响应和异步通知。
package shouxinyi

import (
	"context"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"regexp"
	"strconv"
	"strings"

	"github.com/go-pay/gopay"
	"github.com/go-pay/gopay/internal/paywire"
	"github.com/go-pay/gopay/shouxinyi/utils"
)

const maxResponseBody = paywire.Limit

// ErrIdentity 表示商户、服务商、请求号或金额与本次操作不符。
var ErrIdentity = errors.New("首信易订单身份不一致")

// ErrInput 表示请求格式或产品参数错误。
var ErrInput = errors.New("首信易请求参数无效")

var headerID = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,128}$`)
var errorCode = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)

// HTTPError reports a failed gateway HTTP response without exposing its body.
type HTTPError struct {
	StatusCode int
	RequestID  string
	Code       string
	Message    string
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("首信易HTTP错误: status=%d code=%s", e.StatusCode, e.Code)
}

type Client struct {
	MerchantID string
	PartnerID  string

	privateKey *rsa.PrivateKey
	publicKey  *rsa.PublicKey
	httpClient *http.Client
	baseURL    string
}

// SetHTTPClient configures transport before the client is used.
func (c *Client) SetHTTPClient(client *http.Client) {
	if c != nil && client != nil {
		c.httpClient = paywire.Client(client)
	}
}

// WithHTTPClient returns a client copy with an independent transport policy.
func (c *Client) WithHTTPClient(client *http.Client) (*Client, error) {
	if c == nil || client == nil {
		return nil, errors.New("首信易HTTP客户端配置为空")
	}
	copyClient := *c
	copyClient.httpClient = paywire.Client(client)
	return &copyClient, nil
}

// New 保留旧版初始化入口。新接入请调用 NewClient，在初始化时检查配置。
func (c *Client) New(MerchantID, PartnerID string, privateKey *rsa.PrivateKey, publicKey *rsa.PublicKey) {
	c.MerchantID = MerchantID
	c.PartnerID = PartnerID
	c.privateKey = privateKey
	c.publicKey = publicKey
	if c.baseURL == "" {
		c.baseURL = BaseUrl
	}
}

// NewClient is the idiomatic constructor for a configured 首信易 client.
func NewClient(merchantID, partnerID string, privateKey *rsa.PrivateKey, publicKey *rsa.PublicKey, baseURL string) (*Client, error) {
	if !validHeaderIdentity(merchantID, true) || !validHeaderIdentity(partnerID, false) {
		return nil, ErrInput
	}
	if !validKeys(privateKey, publicKey) || privateKey.Validate() != nil {
		return nil, errors.New("首信易RSA密钥不能为空")
	}
	if strings.TrimSpace(baseURL) == "" {
		baseURL = BaseUrl
	}
	if !paywire.BaseURL(baseURL) {
		return nil, errors.New("首信易网关地址无效")
	}
	return &Client{
		MerchantID: merchantID,
		PartnerID:  partnerID,
		privateKey: privateKey,
		publicKey:  publicKey,
		baseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: paywire.Client(nil),
	}, nil
}

// SetBaseURL overrides the provider origin for a controlled test or approved
// environment. Production should keep the official HTTPS origin.
func (c *Client) SetBaseURL(baseURL string) {
	baseURL = strings.TrimSpace(baseURL)
	if c != nil && baseURL != "" {
		if !paywire.BaseURL(baseURL) {
			c.baseURL = "invalid:"
			return
		}
		c.baseURL = strings.TrimRight(baseURL, "/")
	}
}

// BaseURL returns the current provider origin.
func (c *Client) BaseURL() string {
	if c == nil || c.baseURL == "" {
		return BaseUrl
	}
	return c.baseURL
}

// GetPrivateKey 获取私钥
func (c *Client) GetPrivateKey() *rsa.PrivateKey {
	return c.privateKey
}

// GetPublicKey 获取公钥
func (c *Client) GetPublicKey() *rsa.PublicKey {
	return c.publicKey
}

func validHeaderIdentity(value string, required bool) bool {
	return !required && value == "" || headerID.MatchString(value)
}

func (c *Client) configured() bool {
	return c != nil && validKeys(c.privateKey, c.publicKey) && validHeaderIdentity(c.MerchantID, true) && validHeaderIdentity(c.PartnerID, false)
}

func validKeys(privateKey *rsa.PrivateKey, publicKey *rsa.PublicKey) bool {
	return privateKey != nil && privateKey.N != nil && privateKey.D != nil && len(privateKey.Primes) >= 2 &&
		publicKey != nil && publicKey.N != nil && publicKey.N.Sign() > 0 && publicKey.E >= 3
}

func isNilValue(value any) bool {
	if value == nil {
		return true
	}
	switch v := reflect.ValueOf(value); v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return v.IsNil()
	}
	return false
}

// BuildRequest 生成一次完整加密请求，不修改调用方对象，不发起网络调用。
func (c *Client) BuildRequest(ctx context.Context, path string, req Request) (*http.Request, error) {
	if !c.configured() || ctx == nil || isNilValue(req) {
		return nil, ErrInput
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	id := req.ReqID()
	if !validRequestID(id) {
		return nil, ErrInput
	}
	return c.buildEnvelope(ctx, path, id, req)
}

// 只有商户余额和日终快照协议允许不带 requestId。交易接口仍由 BuildRequest 强制检查。
func (c *Client) buildEnvelope(ctx context.Context, path, id string, req any) (*http.Request, error) {
	if !c.configured() || ctx == nil || isNilValue(req) {
		return nil, ErrInput
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !(id == "" && (path == BalanceQuery || path == AccountSnapshotQuery)) && !validRequestID(id) {
		return nil, ErrInput
	}
	raw, err := json.Marshal(req)
	if err != nil {
		return nil, ErrInput
	}
	var fields map[string]json.RawMessage
	if paywire.DecodeObject(raw, maxResponseBody, &fields) != nil || !validWireNames(fields) {
		return nil, ErrInput
	}
	var identity struct{ MerchantID, PartnerID, RequestID string }
	if json.Unmarshal(raw, &identity) != nil || identity.RequestID != id ||
		(fields["merchantId"] != nil && identity.MerchantID != c.MerchantID) ||
		(fields["partnerId"] != nil && identity.PartnerID != c.PartnerID) {
		return nil, ErrIdentity
	}
	// 先冻结序列化结果，再排除旧 hmac。签名和加密使用这同一份字段。
	signature, err := c.signJSON(raw)
	if err != nil {
		return nil, gopay.SignatureErr
	}
	// Sign produces standard Base64. Marshal the complete object once, retaining
	// the exact numeric values from the original request.
	fields["hmac"] = json.RawMessage(strconv.Quote(signature))
	plain, err := json.Marshal(fields)
	if err != nil || len(plain) > maxResponseBody {
		return nil, ErrInput
	}
	encryptedKey, encryptedBody, err := c.encryptRequest(plain, utils.GenerateRandomString)
	if err != nil {
		return nil, err
	}
	r, err := c.newPostRequest(ctx, path, encryptedBody)
	if err != nil {
		return nil, paywire.ErrEndpoint
	}
	r.Header.Set("Content-Type", ContentType)
	r.Header.Set("encryptKey", encryptedKey)
	r.Header.Set("merchantId", c.MerchantID)
	if id != "" {
		r.Header.Set("requestId", id)
	}
	if c.PartnerID != "" {
		r.Header.Set("partnerId", c.PartnerID)
	}
	return r, nil
}

// encryptRequest creates a new session per request and returns neither field
// unless both the header and the body are ready.
func (c *Client) encryptRequest(plain []byte, session func(int) (string, error)) (string, string, error) {
	key, err := session(AesKeyLength)
	if err != nil {
		return "", "", gopay.SignatureErr
	}
	header, err := utils.PublicEncrypt(key, c.publicKey)
	if err != nil {
		return "", "", gopay.SignatureErr
	}
	body, err := utils.AesECBEncrypt(string(plain), key)
	if err != nil || len(key) != AesKeyLength {
		return "", "", gopay.SignatureErr
	}
	return header, body, nil
}

func (c *Client) newPostRequest(ctx context.Context, path, body string) (*http.Request, error) {
	base := c.BaseURL()
	if !paywire.Path(path) || !paywire.BaseURL(base) {
		return nil, paywire.ErrEndpoint
	}
	return http.NewRequestWithContext(ctx, http.MethodPost, base+path, strings.NewReader(body))
}

// ExecuteRequest 保留无 context 的请求入口。
func (c *Client) ExecuteRequest(path string, req Request, dst Response) error {
	return c.ExecuteRequestContext(context.Background(), path, req, dst)
}

// ExecuteRequestContext 发送一次请求。只把验签和身份核对通过的数据交给调用方。
func (c *Client) ExecuteRequestContext(ctx context.Context, path string, req Request, dst Response) error {
	if isNilValue(dst) || reflect.ValueOf(dst).Kind() != reflect.Pointer {
		return ErrInput
	}
	r, err := c.BuildRequest(ctx, path, req)
	if err != nil {
		return err
	}
	id := r.Header.Get("requestId")
	body, encryptKey, err := c.sendEnvelope(r)
	if err != nil {
		return err
	}
	return c.VerifyResponse(body, encryptKey, id, dst)
}

func (c *Client) sendEnvelope(r *http.Request) ([]byte, string, error) {
	id := r.Header.Get("requestId")
	status, header, body, err := paywire.Do(c.httpClient, r, maxResponseBody)
	if errors.Is(err, paywire.ErrTooLarge) {
		return nil, "", fmt.Errorf("首信易响应超过1MiB限制: %w", err)
	}
	if err != nil {
		return nil, "", err
	}
	if status != http.StatusOK {
		return nil, "", &HTTPError{StatusCode: status, RequestID: id, Code: "HTTP_ERROR", Message: "gateway rejected request"}
	}
	if len(header.Values("encryptKey")) != 1 {
		return nil, "", errors.New("首信易响应缺少encryptKey或包含重复值")
	}
	return body, header.Get("encryptKey"), nil
}

// VerifyResponse 解密并验证原始同步响应。ERROR 可缺签，只作为诊断错误返回。
func (c *Client) VerifyResponse(body []byte, encryptKey, requestID string, dst Response) error {
	if !c.configured() || !validHeaderIdentity(requestID, true) || isNilValue(dst) || reflect.ValueOf(dst).Kind() != reflect.Pointer {
		return ErrInput
	}
	raw, err := c.openEnvelope(body, encryptKey)
	if err != nil {
		return err
	}
	if err = c.authenticate(raw, true); err != nil {
		return err
	}
	if err = businessResponseError(string(raw), c.MerchantID, c.PartnerID, requestID); err != nil {
		return err
	}
	if err = bindResponseIdentity(string(raw), c.MerchantID, c.PartnerID, requestID); err != nil {
		return err
	}
	if err := checkResponseKind(raw, dst); err != nil {
		return err
	}
	// 解到新对象中，防止复用 dst 时残留上次响应中的可选字段。
	target := reflect.ValueOf(dst).Elem()
	next := reflect.New(target.Type())
	if err := json.Unmarshal(raw, next.Interface()); err != nil {
		return paywire.ErrMessage
	}
	target.Set(next.Elem())
	return nil
}

func bindResponseIdentity(raw, merchantID, partnerID, requestID string) error {
	var response struct{ MerchantID, PartnerID, RequestID, Status string }
	if err := paywire.DecodeObject([]byte(raw), maxResponseBody, &response); err != nil {
		return err
	}
	if response.MerchantID != merchantID || response.PartnerID != "" && response.PartnerID != partnerID || response.RequestID != requestID || response.Status == "" {
		return ErrIdentity
	}
	return nil
}

// 核对收单和代付协议中不同的金额字段。同步回包不含产品标记时仍须依赖原请求路由。
func checkResponseKind(raw []byte, dst Response) error {
	var fields struct {
		AvailableTransferBalance json.RawMessage `json:"availableTransferBalance"`
		AccountList              json.RawMessage `json:"accountList"`
		QueryStatus              json.RawMessage `json:"queryStatus"`
		SnapshotBalance          json.RawMessage `json:"snapshotBalance"`
		WithdrawAmount           json.RawMessage `json:"withdrawAmount"`
		ReceivedAmount           json.RawMessage `json:"receivedAmount"`
		WithdrawStatus           json.RawMessage `json:"withdrawStatus"`
		SerialNumber             json.RawMessage `json:"serialNumber"`
		OrderID                  json.RawMessage `json:"orderId"`
		Reason                   json.RawMessage `json:"reason"`
		Amount                   json.RawMessage `json:"amount"`
		Currency                 json.RawMessage `json:"currency"`
		OrderAmount              json.RawMessage `json:"orderAmount"`
		OrderCurrency            json.RawMessage `json:"orderCurrency"`
	}
	if err := json.Unmarshal(raw, &fields); err != nil {
		return paywire.ErrMessage
	}
	payment := fields.OrderAmount != nil || fields.OrderCurrency != nil
	other := fields.Amount != nil || fields.Currency != nil
	withdraw := fields.WithdrawAmount != nil || fields.WithdrawStatus != nil || fields.ReceivedAmount != nil
	balance := fields.AccountList != nil || fields.QueryStatus != nil || fields.SnapshotBalance != nil
	if _, ok := dst.(*TransferBalance); ok {
		if fields.AvailableTransferBalance == nil || balance || payment || other || withdraw || fields.Reason != nil || fields.OrderID != nil || fields.SerialNumber != nil {
			return ErrIdentity
		}
		return nil
	}
	if balance || fields.AvailableTransferBalance != nil {
		switch dst.(type) {
		case *WithdrawResponse, *withdrawResponse, *PayOrderBacks, *OrderResponse, *TransferQueryResponse, *TransferOrderResponse, *RefundResponse, *CancelOrderResponse:
			return ErrIdentity
		}
	}
	switch dst.(type) {
	case *WithdrawResponse:
		if payment || other || withdraw || fields.Reason != nil || fields.SerialNumber != nil || fields.OrderID == nil {
			return ErrIdentity
		}
	case *withdrawResponse:
		if payment || other || fields.Reason != nil || fields.SerialNumber != nil || fields.WithdrawAmount == nil || fields.WithdrawStatus == nil {
			return ErrIdentity
		}
	case *PayOrderBacks, *OrderResponse:
		if other || withdraw {
			return ErrIdentity
		}
		if fields.OrderAmount != nil && (string(fields.OrderAmount) == "null" || string(fields.OrderAmount) == `""`) ||
			fields.OrderCurrency != nil && (string(fields.OrderCurrency) == "null" || string(fields.OrderCurrency) == `""`) {
			return ErrIdentity
		}
	case *TransferQueryResponse, *TransferOrderResponse, *RefundResponse:
		if payment || withdraw || fields.Reason != nil {
			return ErrIdentity
		}
		if _, refund := dst.(*RefundResponse); !refund && fields.OrderID != nil {
			return ErrIdentity
		}
	case *CancelOrderResponse:
		if payment || other || withdraw || fields.OrderID != nil {
			return ErrIdentity
		}
	}
	return nil
}
