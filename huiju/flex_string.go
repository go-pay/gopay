package huiju

import (
	"encoding/json"
	"errors"
	"strings"
)

// FlexString 汇聚响应字段的类型漂移兜底:同一字段汇聚有时返 JSON 数字、有时返字符串——
// 105 号接口:paidAmount/fee 为数字字面量(590.00/1.00),status 为字符串("205");
// 而官方文档成功示例 status 又是数字(203)、订单不存在示例 status 是字符串("214")。
// 一律按【原始字面量】收成 string(数字保留 590.00 的尾零,与响应验签的拼串口径一致),
// 定义成裸 string/int 都会在另一形态上 unmarshal 炸(json: cannot unmarshal number into ... type string)。
type FlexString string

// UnmarshalJSON 字符串原样取值;数字取原始字面量;null 取空串。
func (f *FlexString) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "null" {
		*f = ""
		return nil
	}
	if len(s) >= 2 && s[0] == '"' {
		var v string
		if err := json.Unmarshal(b, &v); err != nil {
			return err
		}
		*f = FlexString(v)
		return nil
	}
	if !json.Valid(b) || len(s) == 0 || s[0] != '-' && (s[0] < '0' || s[0] > '9') {
		return errors.New("invalid scalar")
	}
	*f = FlexString(s)
	return nil
}

// String 便于调用方直接当 string 用。
func (f FlexString) String() string { return string(f) }
