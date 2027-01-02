package huifu

import (
	"encoding/json"
	"errors"

	"github.com/go-pay/gopay/internal/paywire"
)

// AsyncNotify 保留汇付 notify_url 通知的网关字段和已验签的业务数据。
// 外层 RespCode 与 RespDesc 未被业务签名覆盖。
type AsyncNotify struct {
	RespCode string
	RespDesc string
	Sign     string
	DataRaw  json.RawMessage
	Data     map[string]any
}

// VerifyCallback 校验 JSON 通知。resp_data 可以是原始对象或其中承载的 JSON 字符串。
// 受理多个商户的系统应为各商户配置独立的 Config.HuifuID。
func (c *Client) VerifyCallback(raw []byte) (*AsyncNotify, error) {
	return c.verifyCallback(raw, false)
}

func (c *Client) verifyCallback(raw []byte, form bool) (*AsyncNotify, error) {
	n, err := c.signedCallback(raw, form)
	if err != nil {
		return nil, err
	}
	if n.Data["huifu_id"] != c.callbackMerchant() {
		return nil, &SignatureError{Message: "回调商户不匹配"}
	}
	return n, nil
}

func (c *Client) callbackMerchant() string {
	if c.huifuID != "" {
		return c.huifuID
	}
	return c.SysID
}

// signedCallback 只验证信封及原文签名。产品入口必须另行核对商户与原始交易。
func (c *Client) signedCallback(raw []byte, form bool) (*AsyncNotify, error) {
	if form {
		m, err := callbackForm(raw)
		if err != nil {
			return nil, err
		}
		return c.signedNotification(m)
	}
	var m map[string]json.RawMessage
	if err := paywire.DecodeObject(raw, MaxResponseBody, &m); err != nil {
		return nil, err
	}
	return c.signedNotification(m)
}

// VerifyFormCallback 只解析一份 application/x-www-form-urlencoded 正文。
// 不合并 URL 参数，不对 resp_data 进行二次 URL 解码。
func (c *Client) VerifyFormCallback(raw []byte) (*AsyncNotify, error) {
	return c.verifyCallback(raw, true)
}

func callbackForm(raw []byte) (map[string]json.RawMessage, error) {
	fields, err := paywire.Form(raw)
	if err != nil {
		return nil, err
	}
	m := make(map[string]json.RawMessage, len(fields))
	for k, values := range fields {
		// 表单中的控制字符转成 JSON 后会膨胀，编码后仍须遵守报文上限。
		b, err := encodeJSON(values[0])
		if err != nil {
			return nil, paywire.ErrMessage
		}
		m[k] = b
	}
	return m, nil
}

func (c *Client) signedNotification(m map[string]json.RawMessage) (*AsyncNotify, error) {
	if c == nil || c.keys == nil {
		return nil, errors.New("汇付客户端未初始化")
	}
	if _, _, err := c.checkEnvelope(m); err != nil {
		return nil, err
	}
	code, err := envelopeString(m, "resp_code")
	if err != nil {
		return nil, err
	}
	var desc string
	if raw, ok := m["resp_desc"]; ok && json.Unmarshal(raw, &desc) != nil {
		return nil, paywire.ErrMessage
	}
	sign, err := envelopeString(m, "sign")
	if err != nil || sign == "" {
		return nil, &SignatureError{Message: "回调签名无效"}
	}
	raw := m["resp_data"]
	if len(raw) > 0 && raw[0] == '"' {
		var v string
		if json.Unmarshal(raw, &v) != nil {
			return nil, paywire.ErrMessage
		}
		raw = json.RawMessage(v)
	}
	data, err := c.signedData(raw, sign, ResponseSignRaw)
	if err != nil {
		return nil, err
	}
	return &AsyncNotify{RespCode: code, RespDesc: desc, Sign: sign, DataRaw: raw, Data: data}, nil
}

// 退款、充值和短信结果也可能具有成功状态，不能通过收单入口确认付款。
func (n *AsyncNotify) nonPayment() bool {
	return n.Data["trans_type"] == "TRANS_REFUND" || n.Data["trans_type"] == "QUICK_RECHARGE" ||
		n.Data["trans_type"] == "QUICK_PAY_APPLY" || n.Data["sms_send_stat"] != nil ||
		n.Data["org_ord_amt"] != nil || n.Data["actual_ref_amt"] != nil
}

// IsPaySuccess 仅判断已验签业务数据中的响应码和交易状态。
// 使用前仍需确认通知产品，核对本地请求日期、请求流水号、金额与交易流水。
func (n *AsyncNotify) IsPaySuccess() bool {
	return n != nil && successCode(n.Data["resp_code"]) && n.Data["trans_stat"] == "S" &&
		!n.nonPayment() &&
		n.Data["order_type"] != "R" && n.Data["cash_amt"] == nil && n.Data["re_exchange"] != "Y"
}

// DataString 获取通知中的字符串或未损失精度的 JSON 数字。
func (n *AsyncNotify) DataString(key string) string {
	if n == nil {
		return ""
	}
	return fieldText(n.Data[key])
}
