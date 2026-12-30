package huifu

import (
	"encoding/json"

	"github.com/go-pay/gopay/internal/paywire"
)

// sortedResponse 按斗拱 V2 指南只排列 data 第一层。数值保留原小数位，
// 嵌套 JSON 字符串中的空格、转义和字段相对顺序按原字符串处理。
func sortedResponse(raw []byte) ([]byte, error) {
	var fields map[string]json.RawMessage
	if err := paywire.DecodeObject(raw, MaxResponseBody, &fields); err != nil {
		return nil, err
	}
	for key, value := range fields {
		if !validField(key) {
			return nil, paywire.ErrMessage
		}
		if value[0] == '"' {
			var s string
			if json.Unmarshal(value, &s) != nil {
				return nil, paywire.ErrMessage
			}
			encoded, err := encodeJSON(s)
			if err != nil {
				return nil, err
			}
			fields[key] = encoded
		}
	}
	// encoding/json 以字符串的字典序输出 map 的键。输入字段名已限制为 ASCII。
	return encodeJSON(fields)
}
