package huifu

import (
	"errors"
	"net"
	"net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/go-pay/gopay"
	"github.com/go-pay/gopay/internal/paywire"
)

const tradeIDs = "huifu_id req_date req_seq_id "
const originalIDs = "org_req_date org_req_seq_id org_hf_seq_id "

func tradeFields(path string) string {
	switch path {
	case V4TradePaymentCreatePath:
		return tradeIDs + "trade_type trans_amt goods_desc remark acct_id time_expire delay_acct_flag fee_flag acct_split_bunch terminal_device_data limit_pay_type channel_no pay_scene term_div_coupon_type fq_mer_discount_flag notify_url method_expand combinedpay_data combinedpay_data_fee_info trans_fee_allowance_info"
	case V4ScanpayQueryPath:
		return tradeIDs + "out_ord_id hf_seq_id"
	case V4ScanpayRefundPath:
		return tradeIDs + originalIDs + "org_party_order_id ord_amt remark notify_url acct_split_bunch combinedpay_data terminal_device_data"
	case V4ScanpayRefundQueryPath:
		return "huifu_id " + originalIDs + "mer_ord_id"
	case ScanpayClosePath, V2ScanpayCloseQueryPath:
		return tradeIDs + originalIDs
	}
	return ""
}

func tradeRequest(path string, bm gopay.BodyMap) (map[string]any, error) {
	allowed := " " + tradeFields(path) + " "
	if allowed == "  " {
		return nil, errors.New("汇付交易接口版本无效")
	}
	for k, v := range bm {
		if !validField(k) || !strings.Contains(allowed, " "+k+" ") || v == nil {
			return nil, errors.New("汇付交易字段无效")
		}
	}
	fields, err := requestMap(bm)
	if err != nil {
		return nil, err
	}
	var method map[string]any
	for k, v := range fields {
		switch k {
		case "method_expand", "terminal_device_data", "acct_split_bunch", "combinedpay_data_fee_info", "trans_fee_allowance_info", "combinedpay_data":
			s, obj, err := tradeJSON(k, v)
			if err != nil {
				return nil, err
			}
			if k == "method_expand" {
				method = obj
			}
			fields[k] = s
		default:
			s, ok := v.(string)
			if !ok || strings.TrimSpace(s) == "" || strings.ContainsFunc(s, unicode.IsControl) {
				return nil, errors.New("汇付交易字段必须为非空字符串")
			}
		}
	}
	if !tradeID(fields["huifu_id"], 32) {
		return nil, errors.New("汇付商户号无效")
	}
	for _, k := range []string{"req_date", "org_req_date"} {
		if v, ok := fields[k]; ok && !validDate(v) {
			return nil, errors.New("汇付交易日期无效")
		}
	}
	for _, k := range []string{"req_seq_id", "org_req_seq_id", "hf_seq_id", "org_hf_seq_id", "org_party_order_id"} {
		if v, ok := fields[k]; ok && !tradeID(v, 128) {
			return nil, errors.New("汇付交易流水号无效")
		}
	}
	if value, ok := fields["notify_url"].(string); ok {
		u, err := url.Parse(value)
		if err != nil || len(value) > 504 || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.Scheme != "https" && u.Scheme != "http" {
			return nil, errors.New("汇付回调地址无效")
		}
	}
	switch path {
	case V4TradePaymentCreatePath:
		if err := validateCreate(fields, method); err != nil {
			return nil, err
		}
	case V4ScanpayQueryPath:
		if !oneOf(fields, "req_seq_id", "hf_seq_id", "out_ord_id") || fields["out_ord_id"] != nil && !tradeID(fields["out_ord_id"], 32) || fields["req_seq_id"] != nil && fields["req_date"] == nil {
			return nil, errors.New("汇付支付查询需要一个定位键，按请求流水查询时需提供日期")
		}
	case V4ScanpayRefundQueryPath:
		if !oneOf(fields, "org_req_seq_id", "org_hf_seq_id", "mer_ord_id") || fields["mer_ord_id"] != nil && !tradeID(fields["mer_ord_id"], 50) || fields["org_hf_seq_id"] == nil && fields["org_req_date"] == nil {
			return nil, errors.New("汇付退款查询需要一个退款定位键和对应日期")
		}
	case V4ScanpayRefundPath, ScanpayClosePath, V2ScanpayCloseQueryPath:
		if fields["req_seq_id"] == nil || fields["req_date"] == nil || fields["org_req_date"] == nil || !oneOf(fields, "org_hf_seq_id", "org_req_seq_id", "org_party_order_id") {
			return nil, errors.New("汇付退款或关单的请求号、日期或原单定位键无效")
		}
		if path == V4ScanpayRefundPath && !tradeAmount(fields["ord_amt"]) {
			return nil, errors.New("汇付退款金额无效")
		}
	}
	return fields, nil
}

func tradeJSON(key string, v any) (string, map[string]any, error) {
	raw, ok := v.(string)
	if !ok {
		b, err := encodeJSON(v)
		if err != nil {
			return "", nil, err
		}
		raw = string(b)
	}
	var obj map[string]any
	if key == "combinedpay_data" {
		var rows []map[string]any
		if err := paywire.DecodeArray([]byte(raw), MaxRequestBody, &rows); err != nil || len(rows) == 0 {
			return "", nil, paywire.ErrMessage
		}
		for _, row := range rows {
			if len(row) == 0 {
				return "", nil, paywire.ErrMessage
			}
		}
	} else if err := paywire.DecodeObject([]byte(raw), MaxRequestBody, &obj); err != nil || len(obj) == 0 {
		return "", nil, paywire.ErrMessage
	}
	return raw, obj, nil
}

func validateCreate(fields, method map[string]any) error {
	goods, _ := fields["goods_desc"].(string)
	if fields["req_seq_id"] == nil || !tradeAmount(fields["trans_amt"]) || goods == "" || utf8.RuneCountInString(goods) > 128 {
		return errors.New("汇付下单请求号、商品描述或金额无效")
	}
	if v, ok := fields["time_expire"].(string); ok {
		if _, err := time.Parse("20060102150405", v); err != nil {
			return errors.New("汇付过期时间无效")
		}
	}
	for k := range method {
		if strings.HasPrefix(k, "T_") || strings.HasPrefix(k, "A_") || strings.HasPrefix(k, "U_") {
			return errors.New("汇付渠道参数不应再嵌套支付类型")
		}
	}
	has := func(k string) bool { v, ok := method[k].(string); return ok && strings.TrimSpace(v) != "" }
	invalid := errors.New("汇付支付方式或渠道参数无效")
	switch fields["trade_type"] {
	case "T_JSAPI", "T_MINIAPP":
		if !has("sub_openid") {
			return invalid
		}
	case "A_JSAPI":
		if !oneOf(method, "buyer_id", "buyer_logon_id") || !has("buyer_id") && !has("buyer_logon_id") {
			return invalid
		}
	case "U_JSAPI":
		ip, _ := method["customer_ip"].(string)
		if !has("qr_code") || !has("user_id") || net.ParseIP(ip) == nil {
			return invalid
		}
	case "T_MICROPAY", "A_MICROPAY", "U_MICROPAY":
		if !has("auth_code") {
			return invalid
		}
		code := method["auth_code"].(string)
		if fields["trade_type"] == "T_MICROPAY" && (len(code) != 18 || strings.Trim(code, "0123456789") != "") {
			return invalid
		}
	case "T_APP", "A_NATIVE", "U_NATIVE":
	default:
		return invalid
	}
	return nil
}

func oneOf(m map[string]any, keys ...string) bool {
	n := 0
	for _, k := range keys {
		if m[k] != nil {
			n++
		}
	}
	return n == 1
}

func tradeID(value any, limit int) bool {
	s, ok := value.(string)
	return ok && s != "" && len(s) <= limit && !strings.ContainsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) })
}

func validDate(value any) bool {
	s, ok := value.(string)
	if !ok || len(s) != 8 {
		return false
	}
	d, err := time.Parse("20060102", s)
	return err == nil && d.Year() > 0
}

func tradeAmount(value any) bool {
	s, ok := value.(string)
	return ok && s != "" && len(s) <= 14 && s != "0.00" && amountText(s) == s
}
