package utils

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/go-pay/gopay/internal/paywire"
)

// GetRandomString 保留原接口。新代码建议使用可检查错误的 GenerateRandomString。
func GetRandomString(l int) string {
	result, _ := GenerateRandomString(l)
	return result
}

// GetMapSortJson 按对象字段名排序，保留数组顺序，忽略 null 和空串。
func GetMapSortJson(raw string) (string, error) { return canonicalJSON(raw, "") }

// GetDelJson 仅排除指定的顶层字段，嵌套对象仍按原字段参与签名。
func GetDelJson(raw, name string) (string, error) { return canonicalJSON(raw, name) }

func canonicalJSON(raw, exclude string) (string, error) {
	var data map[string]any
	if err := paywire.DecodeObject([]byte(raw), paywire.Limit, &data); err != nil {
		return "", err
	}
	if exclude != "" {
		delete(data, exclude)
	}
	var b strings.Builder
	if err := appendValue(&b, data); err != nil {
		return "", err
	}
	return b.String(), nil
}

func appendValue(b *strings.Builder, value any) error {
	var text string
	switch v := value.(type) {
	case map[string]any:
		for _, key := range slices.Sorted(maps.Keys(v)) {
			if err := appendValue(b, v[key]); err != nil {
				return err
			}
		}
	case []any:
		for _, item := range v {
			if err := appendValue(b, item); err != nil {
				return err
			}
		}
	case string:
		text = v
	case bool:
		text = strconv.FormatBool(v)
	case json.Number:
		// 官方 Go 示例按普通十进制拼数值。去掉数值的小数尾零，字符串按原文拼，
		// 不经过 float64。分金额和商品数量不使用指数表示法。
		text = v.String()
		if strings.ContainsAny(text, "eE") {
			return paywire.ErrMessage
		}
		if strings.Contains(text, ".") {
			text = strings.TrimSuffix(strings.TrimRight(text, "0"), ".")
		}
	case nil:
	default:
		return paywire.ErrMessage
	}
	if text != "" {
		b.WriteString(text)
		b.WriteByte('#')
	}
	return nil
}

// IsNull 返回首项。保留旧版工具调用方式。
func IsNull(arr []string) string {
	if len(arr) > 0 {
		return arr[0]
	}
	return "error"
}
