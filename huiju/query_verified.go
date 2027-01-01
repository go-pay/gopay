package huiju

import (
	"context"
	"crypto/hmac"
	"crypto/md5"
	"crypto/rsa"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/go-pay/gopay"
	"github.com/go-pay/gopay/internal/paywire"
)

const verifiedOrderQueryURL = "https://trade.joinpay.com/tradeRt/queryOrder"

// OrderQueryEvidence contains only fields authenticated by the query protocol.
// Query and notification signatures have different field orders and cannot be interchanged.
type OrderQueryEvidence map[string]string

// Official query specification: https://b.joinpay.com/apis/public/getOpenApiArticle?menuId=63&isPreview=false
var orderQuerySignFields = []string{
	"r0_Version", "r1_MerchantNo", "r2_OrderNo", "r3_Amount", "r4_ProductName",
	"r5_TrxNo", "r6_BankTrxNo", "r7_Fee", "r8_FrpCode", "ra_Status", "rb_Code",
	"rc_CodeMsg", "rd_OpenId", "re_DiscountAmount", "rf_PayTime", "rh_cardType",
	"rj_BankCode", "rl_ContractId", "rm_SpecialInfo", "ro_SettleAmount",
}

var defaultTradeTransport = newOrderQueryHTTPClient()

func newOrderQueryHTTPClient() *http.Client {
	return &http.Client{
		Timeout:   30 * time.Second,
		Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}},
		// No redirects: credentials and signed requests are restricted to the fixed query endpoint.
		CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("汇聚查单不允许重定向") },
	}
}

// AggregateSecurity signs the ordered values without disclosing the shared
// secret. Remote implementations must authenticate the caller and restrict
// merchant, operation, direction and key generation before processing.
type AggregateSecurity interface {
	SignAggregate(ctx context.Context, merchant, operation, values string) (string, error)
	VerifyAggregate(ctx context.Context, merchant, operation, values, signature string) error
}

type md5Security struct{ key string }

func orderQueryDigest(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

func (s md5Security) SignAggregate(ctx context.Context, merchant, op, v string) (string, error) {
	if s.key == "" {
		return "", ErrInput
	}
	return orderQueryDigest(v + s.key), nil
}
func (s md5Security) VerifyAggregate(ctx context.Context, merchant, op, v, signature string) error {
	if s.key == "" || !hmac.Equal([]byte(strings.ToLower(signature)), []byte(orderQueryDigest(v+s.key))) {
		return gopay.VerifySignatureErr
	}
	return nil
}

// NewAggregateClient 支持 tradeRt 和 LegacyClose。仍需本地 apiKey 的旧方法不通过此入口调用。
func NewAggregateClient(merchant string, keys AggregateSecurity, client *http.Client) (*JoinClient, error) {
	if keys == nil || strings.TrimSpace(merchant) != merchant || merchant == "" {
		return nil, ErrInput
	}
	return &JoinClient{MerchantNo: merchant, aggregate: keys, isProd: true, httpClient: paywire.Client(client)}, nil
}

// NewAggregateMD5 binds the merchant's configured legacy MD5 protocol.
func NewAggregateMD5(key string) (AggregateSecurity, error) {
	if key == "" || strings.TrimSpace(key) != key {
		return nil, ErrInput
	}
	return md5Security{key: key}, nil
}

// NewAggregateRSA uses the explicitly negotiated aggregate RSA profile.
// It must never silently replace a failed MD5 verification or vice versa.
func NewAggregateRSA(private, platform string) (AggregateSecurity, error) {
	priv, err := ParseRsaPrivateKey(private)
	if err != nil {
		return nil, err
	}
	pub, err := ParseRsaPublicKey(platform)
	if err != nil {
		return nil, err
	}
	return &rsaAggregate{priv, pub}, nil
}

type rsaAggregate struct {
	private  *rsa.PrivateKey
	platform *rsa.PublicKey
}

func (s *rsaAggregate) SignAggregate(ctx context.Context, merchant, op, v string) (string, error) {
	return RsaSignMD5(v, s.private)
}
func (s *rsaAggregate) VerifyAggregate(ctx context.Context, merchant, op, v, sig string) error {
	if !RsaVerifyMD5(v, sig, s.platform) {
		return gopay.VerifySignatureErr
	}
	return nil
}

func (c *JoinClient) QueryOrderVerified(orderNo string) (OrderQueryEvidence, error) {
	return c.AggregateQuery(c.context(), orderNo)
}
func (c *JoinClient) QueryOrderVerifiedContext(ctx context.Context, orderNo string) (OrderQueryEvidence, error) {
	return c.AggregateQuery(ctx, orderNo)
}
func (c *JoinClient) queryOrderVerifiedWithClient(h *http.Client, orderNo string) (OrderQueryEvidence, error) {
	v, err := c.WithHTTPClient(h)
	if err != nil {
		return nil, err
	}
	return v.QueryOrderVerified(orderNo)
}

func (c *JoinClient) verifiedTradeRt(ctx context.Context, op string, form url.Values, fields []string) (OrderQueryEvidence, error) {
	req, err := c.tradeRequest(ctx, op, form)
	if err != nil {
		return nil, err
	}
	return c.sendAggregate(req, op, fields)
}

func (c *JoinClient) tradeRequest(ctx context.Context, op string, form url.Values) (*http.Request, error) {
	if c == nil || ctx == nil || c.aggregate == nil || c.MerchantNo == "" || form.Get("p1_MerchantNo") != c.MerchantNo {
		return nil, ErrInput
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	base := "https://trade.joinpay.com"
	if c.BaseURL != "" {
		u, e := url.Parse(c.BaseURL)
		if e != nil || !paywire.BaseURL(c.BaseURL) || strings.Trim(u.Path, "/") != "" {
			return nil, paywire.ErrEndpoint
		}
		base = strings.TrimSuffix(c.BaseURL, "/")
	} else if !c.isProd {
		return nil, paywire.ErrEndpoint
	}
	keys := make([]string, 0, len(form))
	for key := range form {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	if op == "uniPay" {
		keys = prepayRequestFields
	}
	return c.buildAggregatePost(ctx, base+"/tradeRt/"+op, op, form, keys)
}

// verifiedAggregatePost 共用有界传输和商户签验服务，字段顺序由具体协议入口确定。
func (c *JoinClient) verifiedAggregatePost(ctx context.Context, endpoint, op string, form url.Values, keys, fields []string) (OrderQueryEvidence, error) {
	req, err := c.buildAggregatePost(ctx, endpoint, op, form, keys)
	if err != nil {
		return nil, err
	}
	return c.sendAggregate(req, op, fields)
}

func (c *JoinClient) buildAggregatePost(ctx context.Context, endpoint, op string, form url.Values, keys []string) (*http.Request, error) {
	// url.Values.Get signs only the first value. Refuse ambiguous fields before
	// signing so the transmitted form cannot contain additional values.
	for _, values := range form {
		if len(values) != 1 {
			return nil, paywire.ErrMessage
		}
	}
	var buf strings.Builder
	for _, k := range keys {
		buf.WriteString(form.Get(k))
	}
	sig, err := c.aggregate.SignAggregate(ctx, c.MerchantNo, op, buf.String())
	if err != nil || sig == "" {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, gopay.SignatureErr
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	form.Set("hmac", sig)
	body := form.Encode()
	if len(body) > 2<<20 {
		return nil, paywire.ErrTooLarge
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(body))
	if err != nil {
		return nil, paywire.ErrEndpoint
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return req, nil
}

func (c *JoinClient) sendAggregate(req *http.Request, op string, fields []string) (OrderQueryEvidence, error) {
	h := c.httpClient
	if h == nil {
		h = defaultTradeTransport
	}
	status, _, data, err := paywire.Do(h, req, 2<<20)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, &GatewayHTTPError{StatusCode: status}
	}
	return c.verifyAggregate(req.Context(), op, data, fields)
}

func (c *JoinClient) verifyAggregate(ctx context.Context, op string, body []byte, fields []string) (OrderQueryEvidence, error) {
	var m map[string]any
	if err := paywire.DecodeObject(body, 2<<20, &m); err != nil {
		return nil, err
	}
	return c.verifyAggregateFields(ctx, op, m, fields)
}

// verifyAggregateFields authenticates decoded form or JSON values in protocol order.
func (c *JoinClient) verifyAggregateFields(ctx context.Context, op string, m map[string]any, fields []string) (OrderQueryEvidence, error) {
	if ctx == nil || c == nil || c.aggregate == nil || c.MerchantNo == "" {
		return nil, ErrInput
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	signature, ok := m["hmac"].(string)
	if !ok || signature == "" {
		return nil, gopay.VerifySignatureErr
	}
	out := OrderQueryEvidence{}
	var values strings.Builder
	for _, name := range fields {
		switch v := m[name].(type) {
		case nil:
		case string:
			out[name] = v
		case json.Number:
			if name == "rc_Result" {
				return nil, paywire.ErrMessage
			}
			out[name] = v.String()
		default:
			return nil, paywire.ErrMessage
		}
		values.WriteString(out[name])
	}
	if out["r1_MerchantNo"] != c.MerchantNo {
		return nil, ErrIdentity
	}
	// A later decode into a Go struct would accept differently cased names
	// that were not present in the protocol's ordered signature fields.
	for key := range m {
		if _, signed := out[key]; signed || key == "hmac" {
			continue
		}
		for _, field := range fields {
			if key != field && strings.EqualFold(key, field) {
				return nil, paywire.ErrMessage
			}
		}
	}
	if err := c.aggregate.VerifyAggregate(ctx, c.MerchantNo, op, values.String(), signature); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, gopay.VerifySignatureErr
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
