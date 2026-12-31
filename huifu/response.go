package huifu

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/go-pay/gopay/internal/paywire"
)

// VerifyResponse 验证 HTTP 200 的原始 JSON 响应。独立发送时应先检查 HTTP 状态码。
// 核对指定请求的回显字段请使用 VerifyResponseFor。
func (c *Client) VerifyResponse(raw []byte) (*Response, error) {
	return c.decodeResponse(http.StatusOK, raw)
}

// VerifyResponseFor 同时校验签名和请求中非空字段的回显。
// request 应为构造请求时保存的参数，不能用响应里的值替代。
func (c *Client) VerifyResponseFor(request any, raw []byte) (*Response, error) {
	allowProductID := false
	switch request.(type) {
	case BindCardinfoQueryRequest, *BindCardinfoQueryRequest:
		allowProductID = true
	}
	expected, err := requestMapWithOptions(request, allowProductID)
	if err != nil {
		return nil, err
	}
	if err := c.checkRequestMerchant(expected); err != nil {
		return nil, err
	}
	return c.verifyResponse(raw, expected)
}

func (c *Client) verifyResponse(raw []byte, expected map[string]any) (*Response, error) {
	r, err := c.VerifyResponse(raw)
	if err != nil {
		return nil, err
	}
	if err := checkEcho(expected, r.Data); err != nil {
		return nil, err
	}
	return r, nil
}

func (c *Client) decodeResponse(status int, raw []byte) (*Response, error) {
	if c == nil || c.keys == nil {
		return nil, errors.New("汇付客户端未初始化")
	}
	var outer map[string]json.RawMessage
	if err := paywire.DecodeObject(raw, MaxResponseBody, &outer); err != nil {
		return nil, err
	}
	sys, product, err := c.checkEnvelope(outer)
	if err != nil {
		return nil, err
	}
	sign, err := envelopeString(outer, "sign")
	if err != nil || sign == "" {
		return nil, &SignatureError{Message: "响应签名无效"}
	}
	data, err := c.signedData(outer["data"], sign, c.responseSignMode)
	if err != nil {
		return nil, err
	}
	return &Response{
		HTTPStatus: status, Raw: append(json.RawMessage(nil), raw...),
		DataRaw: outer["data"], Data: data, Sign: sign, SysID: sys, ProductID: product,
	}, nil
}

func (c *Client) signedData(raw []byte, sign, mode string) (map[string]any, error) {
	// 在同一次解码中检查重复字段、大小限制和金额字面量。验签仍使用原始字节。
	var data map[string]any
	if err := paywire.DecodeObject(raw, MaxResponseBody, &data); err != nil {
		return nil, &SignatureError{Message: "data JSON不合法"}
	}
	if mode == ResponseSignSorted {
		source, err := sortedResponse(raw)
		if err != nil || !c.verifyContent(sign, string(source)) {
			return nil, &SignatureError{Message: "同步data排序验签失败"}
		}
	} else if err := c.verifyRawData(raw, sign); err != nil {
		return nil, err
	}
	for key, v := range data {
		name := strings.ToLower(key)
		if name == "sys_id" || name == "product_id" || name == "huifu_id" {
			id, ok := v.(string)
			if key != name || !ok || id == "" || strings.TrimSpace(id) != id ||
				name == "sys_id" && id != c.SysID ||
				name == "product_id" && id != c.ProductID ||
				name == "huifu_id" && c.huifuID != "" && id != c.huifuID {
				return nil, &SignatureError{Message: "签名内身份不匹配"}
			}
		}
	}
	return data, nil
}

func (c *Client) checkEnvelope(outer map[string]json.RawMessage) (sys, product string, err error) {
	sys, err = envelopeString(outer, "sys_id")
	if err != nil || sys != "" && sys != c.SysID {
		return "", "", &SignatureError{Message: "外层系统号不匹配"}
	}
	product, err = envelopeString(outer, "product_id")
	if err != nil || product != "" && product != c.ProductID {
		return "", "", &SignatureError{Message: "外层产品号不匹配"}
	}
	return sys, product, nil
}

// 缺失和空值不同。null、错类型及大小写变体不能冒充未返回的身份字段。
func envelopeString(m map[string]json.RawMessage, key string) (string, error) {
	raw, ok := m[key]
	if !ok {
		for k := range m {
			if strings.EqualFold(k, key) {
				return "", paywire.ErrMessage
			}
		}
		return "", nil
	}
	var s string
	if json.Unmarshal(raw, &s) != nil || strings.TrimSpace(s) == "" {
		return "", paywire.ErrMessage
	}
	return s, nil
}

func checkEcho(expected, data map[string]any) error {
	for key, value := range data {
		name := strings.ToLower(key)
		if !evidenceField(name) {
			continue
		}
		want, ok := expected[name]
		if !ok || want == nil || want == "" {
			continue
		}
		if key != name {
			return &SignatureError{Message: "响应字段名称不匹配"}
		}
		if name == "trans_amt" || name == "ord_amt" {
			a, b := amountText(value), amountText(want)
			if a != "" && a == b {
				continue
			}
		} else if v, ok := value.(string); ok && v == want {
			continue
		}
		return &SignatureError{Message: "响应与请求不匹配"}
	}
	return nil
}

// 不经过浮点转换。允许返回 1、1.00 和 1.000，拒绝小于分的非零部分。
func amountText(value any) string {
	var s string
	switch v := value.(type) {
	case string:
		s = v
	case json.Number:
		s = string(v)
	default:
		return ""
	}
	if len(s) == 0 || len(s) > 32 {
		return ""
	}
	whole, frac, dot := strings.Cut(s, ".")
	if whole == "" || len(whole) > 1 && whole[0] == '0' || dot && frac == "" {
		return ""
	}
	for _, r := range whole + frac {
		if r < '0' || r > '9' {
			return ""
		}
	}
	frac = strings.TrimRight(frac, "0")
	if len(frac) > 2 {
		return ""
	}
	return whole + "." + (frac + "00")[:2]
}
