package yeepay

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-pay/gopay/internal/paywire"
)

// unsignedRequest applies the same path and host restrictions to form and JSON requests.
// The caller maps all construction failures to ErrEndpoint without disclosing the URL.
func (c *Client) unsignedRequest(ctx context.Context, method, route, body string) (*http.Request, error) {
	if !paywire.Path(route) || !paywire.BaseURL(c.ServerRoot) || method != http.MethodPost && method != http.MethodGet {
		return nil, paywire.ErrEndpoint
	}
	return http.NewRequestWithContext(ctx, method, c.ServerRoot+route, strings.NewReader(body))
}

// BuildJSONRequest 按 YOP v3 对 JSON 正文字节签名，不联网。body 必须是一份完整的 JSON 对象。
// 使用与请求相同的原始正文计算摘要，不按表单规则重排、转义或转换金额。
func (c *Client) BuildJSONRequest(ctx context.Context, route string, body []byte) (*http.Request, error) {
	req, _, err := c.buildJSONRequest(ctx, route, body)
	return req, err
}

// PostJSONContext 发送一次 JSON 请求并验证响应签名。通用入口不推断未知产品的状态。
func (c *Client) PostJSONContext(ctx context.Context, route string, body []byte) (json.RawMessage, error) {
	req, params, err := c.buildJSONRequest(ctx, route, body)
	if err != nil {
		return nil, err
	}
	return c.sendRequest(req, route, params)
}

func (c *Client) buildJSONRequest(ctx context.Context, route string, body []byte) (*http.Request, map[string]string, error) {
	if c == nil || ctx == nil || c.security == nil {
		return nil, nil, ErrConfig
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}

	var fields map[string]json.RawMessage
	if err := paywire.DecodeObject(body, paywire.Limit, &fields); err != nil {
		return nil, nil, err
	}
	if len(fields) == 0 || !canonicalResultFields(fields) {
		return nil, nil, ErrInput
	}
	params := make(map[string]string)
	for _, key := range []string{"merchantNo", "parentMerchantNo", "requestNo", "orderNo", "orderId", "uniqueOrderNo", "refundRequestId", "batchNo"} {
		if v, ok := fields[key]; ok {
			var id string
			if json.Unmarshal(v, &id) != nil || !tokenID.MatchString(id) {
				return nil, nil, ErrInput
			}
			if key == "merchantNo" && id != c.MerchantNo || key == "parentMerchantNo" && id != c.ParentMerchantNo {
				return nil, nil, ErrIdentity
			}
			params[key] = id
		}
	}
	text := string(body)
	req, err := c.unsignedRequest(ctx, http.MethodPost, route, text)
	if err != nil {
		return nil, nil, paywire.ErrEndpoint
	}
	req.Header.Set("Content-Type", "application/json")
	req, err = c.signRequest(req, route, "", text)
	if err != nil {
		return nil, nil, err
	}
	return req, params, nil
}
