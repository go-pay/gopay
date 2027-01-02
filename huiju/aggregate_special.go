package huiju

import (
	"net"
	"regexp"
	"strings"

	"github.com/go-pay/gopay/internal/paywire"
)

var bankCode = regexp.MustCompile(`^[A-Za-z0-9_]+$`)

// 特殊参数按产品限制。只检查解析视图，不能重排参与签名的原始 JSON。
func validSpecialInfo(raw, product, amount string) bool {
	var data map[string]any
	if paywire.DecodeObject([]byte(raw), paywire.Limit, &data) != nil || len(data) == 0 {
		return false
	}
	invoice := false
	for key, v := range data {
		if v == nil {
			return false
		}
		s, _ := v.(string)
		switch key {
		case "trade_component_order_id":
			if product != TradeType_Ali_Fwc || !validFastpayText(s, 0, true) {
				return false
			}
		case "front_url", "supp_bank_name", "limit_num":
			if product != TradeType_Unionpay_JfqCom && product != TradeType_Unionpay_JfqMch {
				return false
			}
			if key == "front_url" {
				if !aggregateURL(s) {
					return false
				}
			} else if !validSpecialList(key, s) {
				return false
			}
		case "user_ip":
			if net.ParseIP(s) == nil {
				return false
			}
		case "logo_url":
			if product != TradeType_Wx_AppMax && product != TradeType_Wx_H5Max || !aggregateURL(s) {
				return false
			}
		case "order_push_identity":
			if !strings.HasPrefix(product, "ALIPAY_") && !strings.HasPrefix(product, "WEIXIN_") {
				return false
			}
			id, ok := v.(map[string]any)
			if !ok || len(id) != 3 || id["cert_type"] != "IDCARD" || !faceIDNumber.MatchString(specialText(id, "cert_no")) || !validFastpayText(specialText(id, "name"), 50, true) {
				return false
			}
		case "unionpay_Ebankcode":
			if !IsUnionAppProduct(product) || !bankCode.MatchString(s) {
				return false
			}
		case "scene_info", "discount_code":
			if product != TradeType_Unionpay_Wxmp || !validFastpayText(s, 0, true) || key == "scene_info" && s != "03" && s != "04" {
				return false
			}
		case "is_invoice", "invoice_notify_url", "auto_change_invoice", "invoice_apply_id", "buyer_information", "invoice_information", "invoice_items":
			invoice = true
		default:
			return false
		}
	}
	return !invoice || validInvoice(data, amount)
}

func validSpecialList(key, s string) bool {
	seen := make(map[string]bool)
	for _, x := range strings.Split(s, ",") {
		if seen[x] || key == "limit_num" && !installment.MatchString(x) || key == "supp_bank_name" && !bankCode.MatchString(x) {
			return false
		}
		seen[x] = true
	}
	return true
}
