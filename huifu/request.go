package huifu

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/go-pay/gopay/internal/paywire"
)

// MaxRequestBody 限制单个 JSON 请求，不适用于文件上传。
const MaxRequestBody = 4 << 20

// BuildRequest 构造并签名单次 POST 请求，不发起网络调用。
// 独立发送时应禁用重定向、重试和报文日志，收到响应后调用 VerifyResponse。
func (c *Client) BuildRequest(ctx context.Context, path string, request any) (*http.Request, error) {
	req, _, err := c.buildRequest(ctx, path, request)
	return req, err
}

func (c *Client) buildRequest(ctx context.Context, path string, request any) (*http.Request, map[string]any, error) {
	if c == nil || c.keys == nil || c.keys.private == nil && c.keys.sm2Private == nil {
		return nil, nil, errors.New("汇付客户端未初始化")
	}
	if ctx == nil {
		return nil, nil, errors.New("汇付请求context为空")
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if !paywire.Path(path) {
		return nil, nil, errors.New("汇付请求路径无效")
	}
	data, err := requestMapForPath(path, request)
	if err != nil {
		return nil, nil, err
	}
	if err := c.checkRequestMerchant(data); err != nil {
		return nil, nil, err
	}
	raw, err := encodeJSON(data)
	if err != nil {
		return nil, nil, err
	}
	sign, err := c.signContent(string(raw))
	if err != nil {
		return nil, nil, err
	}
	body, err := encodeJSON(map[string]any{"data": json.RawMessage(raw), "sign": sign, "sys_id": c.SysID, "product_id": c.ProductID})
	if err != nil {
		return nil, nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return nil, nil, paywire.ErrEndpoint
	}
	req.Header.Set("Content-Type", "application/json")
	if c.keys.sm2Private != nil {
		req.Header.Set("signType", SignTypeSM2)
	}
	return req, data, nil
}

// 禁止全局替换反斜杠序列。商品名称中的字面量 \u0026 必须原样保留。
func encodeJSON(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, errors.New("汇付请求序列化失败")
	}
	raw := bytes.TrimSuffix(b.Bytes(), []byte{'\n'})
	if len(raw) > MaxRequestBody {
		return nil, paywire.ErrTooLarge
	}
	return raw, nil
}

// 先经标准 JSON 编码器检测循环引用，再以独立副本合并插件字段。
// 已存在的字段与扩展字段不能有大小写冲突，关键身份和交易证据只能在主体给出。
func requestMap(request any) (map[string]any, error) {
	return requestMapWithOptions(request, false)
}

func requestMapForPath(path string, request any) (map[string]any, error) {
	return requestMapWithOptions(request, path == BindCardinfoQueryPath)
}

func requestMapWithOptions(request any, allowProductID bool) (map[string]any, error) {
	raw, err := encodeJSON(request)
	if err != nil {
		return nil, err
	}
	var data map[string]any
	if err := paywire.DecodeObject(raw, MaxRequestBody, &data); err != nil {
		return nil, err
	}
	ext := data["extend_infos"]
	delete(data, "extend_infos")
	fields := make(map[string]bool, len(data))
	for k, v := range data {
		folded := strings.ToLower(k)
		if !validField(k) || envelopeField(folded) && !(allowProductID && folded == "product_id") || (evidenceField(folded) && k != folded) {
			return nil, errors.New("汇付请求字段无效")
		}
		fields[folded] = true
		if v == nil {
			delete(data, k)
		}
	}
	if ext != nil {
		extra, ok := ext.(map[string]any)
		if !ok {
			return nil, errors.New("汇付扩展字段格式无效")
		}
		// BSPay V2 线上退款把原交易日期和定位键都放在扩展对象里。
		// 只对指定模型按固定字段提取，不能让 map 遍历顺序影响校验。
		switch request.(type) {
		case OnlinePaymentRefundRequest, *OnlinePaymentRefundRequest:
			for _, k := range []string{"org_req_date", "org_req_seq_id", "org_hf_seq_id"} {
				if v, ok := extra[k]; ok {
					if k == "org_req_date" && !validDate(v) || k != "org_req_date" && !tradeID(v, 128) {
						return nil, errOnlineRefund
					}
					data[k] = v
					delete(extra, k)
				}
			}
		}
		for k, v := range extra {
			folded := strings.ToLower(k)
			if !validField(k) || fields[folded] || envelopeField(folded) || (evidenceField(folded) && !originalSelector(k, data)) {
				return nil, errors.New("汇付扩展字段无效或与请求冲突")
			}
			if v != nil {
				data[k] = v
			}
		}
	}
	if len(data) == 0 {
		return nil, errors.New("汇付请求为空")
	}
	return data, nil
}

// 官方 V3 退款、V2 关单结构只定义 OrgReqDate，原交易定位键在 ExtendInfos 中。
func originalSelector(key string, data map[string]any) bool {
	if key != "org_hf_seq_id" && key != "org_req_seq_id" && key != "org_party_order_id" {
		return false
	}
	date, _ := data["org_req_date"].(string)
	return date != "" && data["org_hf_seq_id"] == nil && data["org_req_seq_id"] == nil && data["org_party_order_id"] == nil
}

func (c *Client) checkRequestMerchant(data map[string]any) error {
	if c == nil || c.keys == nil {
		return errors.New("汇付客户端未初始化")
	}
	if v, ok := data["huifu_id"]; ok {
		id, valid := v.(string)
		if !valid || strings.TrimSpace(id) != id || c.huifuID != "" && c.huifuID != id {
			return errors.New("汇付请求商户号不匹配")
		}
	}
	return nil
}

func validField(key string) bool {
	return key != "" && !strings.ContainsFunc(key, func(r rune) bool { return r <= 32 || r > 126 })
}

func envelopeField(key string) bool {
	switch key {
	case "sign", "sys_id", "product_id", "extend_infos", "signtype", "sign_type":
		return true
	}
	return false
}

func evidenceField(key string) bool {
	switch key {
	case "huifu_id", "req_date", "req_seq_id", "hf_seq_id", "org_req_date", "org_req_seq_id", "org_hf_seq_id", "org_party_order_id", "trans_amt", "ord_amt":
		return true
	}
	return false
}
