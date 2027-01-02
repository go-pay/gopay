package yeepay

import (
	"encoding/json"
	"net"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/go-pay/gopay/internal/paywire"
)

var aggregateOption = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,31}$`)

func validOption(s string, limit int) bool {
	return s != "" && utf8.ValidString(s) && utf8.RuneCountInString(s) <= limit && strings.TrimSpace(s) == s && !strings.ContainsFunc(s, unicode.IsControl)
}

func oneOf(value, options string) bool { return slices.Contains(strings.Fields(options), value) }

func validScene(channel, scene string, barcode bool) bool {
	switch channel {
	case "WECHAT":
		return oneOf(scene, "ONLINE OFFLINE BAOXIAN GONGYI DC_SEPARATION DIGITAL REGISTRATION PRIVATE_EDUCATION DIRECT GONGJIAO") || !barcode && scene == "STORE_ASST"
	case "ALIPAY":
		return oneOf(scene, "OFFLINE LARGE REGISTRATION")
	case "UNIONPAY", "JD_BT":
		return scene == "" || aggregateOption.MatchString(scene)
	case "TIKTOK":
		return scene == "OFFLINE"
	case "TIKTOK_DIRECT":
		return scene == "ENTITY" || scene == "VIRTUAL"
	case "HUAWEI":
		return scene == "DIRECT"
	case "DCEP":
		return aggregateOption.MatchString(scene)
	}
	return false
}

// 2026-11-13 聚合支付统一下单。付款码支付使用单独的 MERCHANT_SCAN 接口。
func validateAggregateOrder(r Order) error {
	p := r.Extra
	channel, way, scene := p["channel"], p["payWay"], p["scene"]
	if net.ParseIP(p["userIp"]) == nil || len(r.NotifyURL) > 200 {
		return ErrInput
	}
	if p["authCode"] != "" || p["token"] != "" || p["uniqueOrderNo"] != "" {
		return ErrInput
	}
	user := p["userId"]
	if _, open := p["openId"]; open {
		if _, both := p["userId"]; both {
			return ErrInput
		}
	}
	if open := p["openId"]; open != "" {
		if channel != "WECHAT" && channel != "TIKTOK" {
			return ErrInput
		}
		user = open
	}
	for key, limit := range map[string]int{"appId": 64, "userId": 128, "openId": 128, "userAuthCode": 64, "terminalId": 32, "appUpIdentifier": 300, "bankCode": 32, "agreementId": 64} {
		if v := p[key]; v != "" && !validOption(v, limit) {
			return ErrInput
		}
	}
	for name, limit := range map[string]int{"channelSpecifiedInfo": 1024, "signInfo": 2048, "channelActivityInfo": 512, "terminalSceneInfo": 512, "accountLinkInfo": 512, "ypPromotionInfo": 1024} {
		if v := p[name]; v != "" {
			var fields map[string]json.RawMessage
			if utf8.RuneCountInString(v) > limit || paywire.DecodeObject([]byte(v), 8<<10, &fields) != nil || len(fields) == 0 {
				return ErrInput
			}
		}
	}
	if p["promotionType"] != "" && (channel != "WECHAT" || scene != "REGISTRATION" || p["promotionType"] != "WECHAT_B2B" || p["channelSpecifiedInfo"] == "") {
		return ErrInput
	}
	switch channel {
	case "WECHAT":
		if !oneOf(way, "USER_SCAN WECHAT_OFFIACCOUNT MINI_PROGRAM SDK_PAY") {
			return ErrInput
		}
		if (way == "MINI_PROGRAM" || way == "WECHAT_OFFIACCOUNT") && user == "" ||
			(way == "MINI_PROGRAM" || way == "SDK_PAY") && p["appId"] == "" {
			return ErrInput
		}
	case "ALIPAY":
		if !oneOf(way, "USER_SCAN MINI_PROGRAM ALIPAY_LIFE H5_PAY") || (way == "MINI_PROGRAM" || way == "ALIPAY_LIFE") && user == "" {
			return ErrInput
		}
	case "UNIONPAY":
		if !oneOf(way, "USER_SCAN JS_PAY SDK_PAY H5_PAY UNCONSCIOUS_PAY DIRECT_PAY") {
			return ErrInput
		}
		if way == "JS_PAY" {
			if p["appUpIdentifier"] == "MicroMessenger" {
				if user != "" && p["userAuthCode"] != "" {
					return ErrInput
				}
			} else if (user == "") == (p["userAuthCode"] == "") {
				return ErrInput
			}
		}
		if way == "UNCONSCIOUS_PAY" && p["agreementId"] == "" {
			return ErrInput
		}
	case "DCEP":
		if way != "USER_SCAN" || p["bankCode"] == "" {
			return ErrInput
		}
	case "JD_BT":
		// 文档仅给出最低金额。payWay 按商户开通配置传入，不推断未列出的枚举。
		if yuanCents(r.Amount) < 1000 || !aggregateOption.MatchString(way) {
			return ErrInput
		}
	case "HUAWEI":
		if way != "SDK_PAY" || p["appId"] == "" {
			return ErrInput
		}
	case "TIKTOK_DIRECT":
		if way != "SDK_PAY" && way != "H5_PAY" {
			return ErrInput
		}
	case "TIKTOK":
		if !oneOf(way, "MINI_PROGRAM JSAPI H5_PAY") || p["channelSpecifiedInfo"] == "" ||
			way != "H5_PAY" && (user == "" || p["appId"] == "") {
			return ErrInput
		}
	default:
		return ErrInput
	}
	if !validScene(channel, scene, false) {
		return ErrInput
	}
	return nil
}

// 实时分账的实收手续费由支付机构确定。离线只能核验各行格式及合计不超过订单金额。
func validateOrderFunds(order Order) error {
	p := order.Extra
	switch p["fundProcessType"] {
	case "", "REAL_TIME", "DELAY_SETTLE":
		if p["divideDetail"] != "" {
			return ErrInput
		}
	case "REAL_TIME_DIVIDE":
		var items []map[string]any
		raw := p["divideDetail"]
		if utf8.RuneCountInString(raw) > 1000 || paywire.DecodeArray([]byte(raw), 4000, &items) != nil || len(items) == 0 {
			return ErrInput
		}
		remaining := yuanCents(order.Amount)
		for _, item := range items {
			ledger, _ := item["ledgerNo"].(string)
			amount, _ := item["amount"].(string)
			if !validOption(ledger, 32) || !validAmount(amount) || yuanCents(amount) > remaining {
				return ErrInput
			}
			remaining -= yuanCents(amount)
		}
	default:
		return ErrInput
	}
	if limit := p["limitCredit"]; limit != "" && limit != "Y" && limit != "N" {
		return ErrInput
	}
	if notify := p["divideNotifyUrl"]; notify != "" && !callbackURL(notify) {
		return ErrInput
	}
	for _, key := range []string{"returnUrl", "redirectUrl", "csUrl"} {
		if v := p[key]; v != "" && (!callbackURL(v) || len(v) > 200) {
			return ErrInput
		}
	}
	return nil
}
