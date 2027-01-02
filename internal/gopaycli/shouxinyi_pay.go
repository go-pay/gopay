package gopaycli

import (
	"encoding/json"
	"strconv"

	"github.com/go-pay/gopay/internal/paywire"
	"github.com/go-pay/gopay/shouxinyi"
)

func (c *call) shouxinyiPayment(order *shouxinyi.PayOrder) error {
	fields, err := shouxinyiInput(c.body, "orderAmount", "orderCurrency")
	if err != nil {
		return err
	}
	// 字段表是 long，官方示例把 quantity 写成十进制字符串。两种形式都不经过浮点转换。
	if items, ok := fields["productDetails"].([]any); ok {
		for _, row := range items {
			item, _ := row.(map[string]any)
			if s, ok := item["quantity"].(string); ok {
				n, err := strconv.ParseUint(s, 10, 63)
				if err != nil || n == 0 || strconv.FormatUint(n, 10) != s {
					return invalid("invalid product quantity")
				}
				item["quantity"] = json.Number(s)
			}
		}
	}
	if err := decodeOrderInput(fields, order); err != nil {
		return err
	}
	order.RequestId, order.OrderAmount, order.OrderCurrency = c.Reference, c.Amount, "CNY"
	if err := shouxinyi.ValidatePay(*order); err != nil {
		return err
	}
	// 默认按订单金额核对商品明细。优惠等场景可以声明独立的商品合计，
	// 仅用于复算和展示，不改变上送的 orderAmount。
	c.ProductTotalFen = c.args["product-total-fen"]
	priced := *order
	if c.ProductTotalFen != "" {
		priced.OrderAmount = c.ProductTotalFen
	}
	if err := priced.CheckProductAmount(); err != nil {
		return invalid("item total differs from expected product amount in fen")
	}
	return nil
}

func (c *call) shouxinyiRefund(order *shouxinyi.RefundOrder) error {
	if len(c.body) > 0 {
		fields, err := shouxinyiInput(c.body, "orderId", "amount", "notifyUrl")
		if err != nil {
			return err
		}
		if err := decodeOrderInput(fields, order); err != nil {
			return err
		}
	}
	order.RequestId, order.Amount, order.OrderId, order.NotifyUrl = c.Reference, c.Amount, c.args["order-id"], c.args["notify-url"]
	return shouxinyi.ValidateRefund(*order)
}

// 商户身份、金额和请求号只从命令或已解析的配置中取得，签名由 SDK 生成。
func shouxinyiInput(raw []byte, reserved ...string) (map[string]any, error) {
	var fields map[string]any
	if paywire.DecodeObject(raw, paywire.Limit, &fields) != nil || len(fields) == 0 {
		return nil, invalid("expected an order object")
	}
	for _, key := range append(reserved, "merchantId", "partnerId", "requestId", "hmac") {
		if _, ok := fields[key]; ok {
			return nil, invalid("order file contains a reserved field")
		}
	}
	return fields, nil
}

// 标准库结构体解码接受大小写别名且会丢弃未知字段。比较输入与协议模型的
// JSON 视图，拒绝拼写错误、别名、null 和嵌套结构内被静默丢弃的指令。
func decodeOrderInput(fields map[string]any, out any) error {
	raw, err := json.Marshal(fields)
	if err != nil || json.Unmarshal(raw, out) != nil {
		return invalid("invalid order field type")
	}
	raw, err = json.Marshal(out)
	var typed map[string]any
	if err != nil || paywire.DecodeObject(raw, paywire.Limit, &typed) != nil || !sameInput(fields, typed) {
		return invalid("unexpected or ambiguous order field")
	}
	return nil
}

func sameInput(input, typed any) bool {
	switch value := input.(type) {
	case map[string]any:
		other, ok := typed.(map[string]any)
		if !ok {
			return false
		}
		for k, v := range value {
			if !sameInput(v, other[k]) {
				return false
			}
		}
		return true
	case []any:
		other, ok := typed.([]any)
		if !ok || len(other) != len(value) {
			return false
		}
		for i, v := range value {
			if !sameInput(v, other[i]) {
				return false
			}
		}
		return true
	case string, json.Number, bool:
		return value == typed
	}
	return false
}

func paymentLaunch(v *shouxinyi.PayOrderResponse) map[string]string {
	launch := map[string]string{}
	for key, value := range map[string]string{
		"redirectUrl": v.RedirectUrl, "scanCode": v.ScanCode, "scanCodeUrl": v.ScanCodeURL,
		"appParams": v.AppParams, "jsString": v.JsString, "wechatId": v.WechatId, "tradeNo": v.TradeNo,
		"token": v.Token, "openLink": v.OpenLink, "paymentOrderId": v.PaymentOrderId, "walletId": v.WalletId,
	} {
		if value != "" {
			launch[key] = value
		}
	}
	return launch
}
