package huifu

import (
	"context"
	"errors"
	"net"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/go-pay/gopay"
)

// QuickpayOrder 为原快捷短信申请对应的商户、金额和绑卡记录。
// OrderType 分别为支付 P 和充值 R。用户号与绑卡号不能出现在通用 JSON 输出中。
type QuickpayOrder struct {
	HuifuID     string
	ReqDate     string
	ReqSeqID    string
	Amount      string
	OrderType   string
	UserHuifuID string `json:"-"`
	CardBindID  string `json:"-"`
}

var errQuickpayInput = errors.New("汇付快捷支付参数无效")
var smsCode = regexp.MustCompile(`^[0-9]{6}$`)

func (r QuickpayOrder) Validate() error {
	if !tradeID(r.HuifuID, 32) || !validDate(r.ReqDate) || !tradeID(r.ReqSeqID, 128) ||
		!tradeAmount(r.Amount) || r.OrderType != "P" && r.OrderType != "R" ||
		!tradeID(r.UserHuifuID, 32) || !tradeID(r.CardBindID, 32) {
		return errQuickpayInput
	}
	return nil
}

func notifyURL(raw string, limit int) bool {
	u, err := url.Parse(raw)
	return err == nil && len(raw) <= limit && u.Hostname() != "" && u.Scheme == "https" && u.User == nil && !strings.ContainsAny(raw, "#\\ ") && !strings.ContainsFunc(raw, unicode.IsControl)
}

func quickpayString(data map[string]any, name string) string {
	text, _ := data[name].(string)
	return text
}

// ValidateQuickpaySmsSend 校验 V3 快捷交易申请并返回应保留的订单信息，不联网。
func ValidateQuickpaySmsSend(bm gopay.BodyMap) (QuickpayOrder, error) {
	_, order, err := quickpayRequest(bm)
	return order, err
}

func quickpayRequest(bm gopay.BodyMap) (map[string]any, QuickpayOrder, error) {
	var empty QuickpayOrder
	const allowed = " req_date req_seq_id huifu_id user_huifu_id card_bind_id trans_amt order_type remark time_expire delay_acct_flag acct_id fee_flag notify_url nucc_data terminal_device_data risk_check_data acct_split_bunch combinedpay_data "
	for k, v := range bm {
		if !validField(k) || !strings.Contains(allowed, " "+k+" ") || v == nil {
			return nil, empty, errQuickpayInput
		}
	}
	data, err := requestMap(bm)
	if err != nil {
		return nil, empty, err
	}
	for k, v := range data {
		switch k {
		case "nucc_data", "terminal_device_data", "risk_check_data", "acct_split_bunch", "combinedpay_data":
			raw, obj, err := tradeJSON(k, v)
			if err != nil || !quickpayExtension(k, obj) {
				return nil, empty, errQuickpayInput
			}
			data[k] = raw
		default:
			s, ok := v.(string)
			if !ok || s == "" || strings.TrimSpace(s) != s || strings.ContainsFunc(s, unicode.IsControl) {
				return nil, empty, errQuickpayInput
			}
		}
	}
	get := func(name string) string { return quickpayString(data, name) }
	if data["order_type"] == nil {
		data["order_type"] = "P"
	}
	order := QuickpayOrder{HuifuID: get("huifu_id"), UserHuifuID: get("user_huifu_id"), CardBindID: get("card_bind_id"), ReqDate: get("req_date"), ReqSeqID: get("req_seq_id"), OrderType: get("order_type"), Amount: get("trans_amt")}
	if order.Validate() != nil || !notifyURL(get("notify_url"), 512) || data["nucc_data"] == nil || data["terminal_device_data"] == nil || data["risk_check_data"] == nil ||
		data["acct_id"] != nil && !tradeID(data["acct_id"], 32) || utf8.RuneCountInString(get("remark")) > 1024 ||
		data["delay_acct_flag"] != nil && get("delay_acct_flag") != "Y" && get("delay_acct_flag") != "N" ||
		data["fee_flag"] != nil && get("fee_flag") != "1" && get("fee_flag") != "2" {
		return nil, empty, errQuickpayInput
	}
	if v := get("time_expire"); v != "" {
		if ts, e := time.Parse("20060102150405", v); e != nil || ts.Year() == 0 || v[:8] < order.ReqDate {
			return nil, empty, errQuickpayInput
		}
	}
	return data, order, nil
}

func quickpayExtension(key string, x map[string]any) bool {
	switch key {
	case "nucc_data":
		goods := quickpayString(x, "goods_short_name")
		return goods != "" && strings.TrimSpace(goods) == goods && !strings.ContainsFunc(goods, unicode.IsControl) && utf8.RuneCountInString(goods) <= 40
	case "terminal_device_data":
		switch x["device_type"] {
		case "1", "2", "3", "4":
			return net.ParseIP(quickpayString(x, "device_ip")) != nil
		}
		return false
	case "risk_check_data":
		return validQuickpayRisk(x)
	}
	return true
}

// V3QuickpaySmsSend 发起快捷支付或充值短信申请。同步受理不是持卡人授权和支付成功的证明。
func (c *Client) V3QuickpaySmsSend(ctx context.Context, bm gopay.BodyMap) (*Response, error) {
	data, order, err := quickpayRequest(bm)
	if err != nil {
		return nil, err
	}
	r, err := c.Execute(ctx, QuickpaySmsSendPath, data)
	if err != nil {
		return nil, err
	}
	if err := order.checkSMS(r.Data, false); err != nil {
		return nil, err
	}
	return r, nil
}

// VerifyQuickpaySMS 对保存的短信申请同步回执重新验签。只接收能核对请求、卡号标识、金额与用户的原始回执。
func (c *Client) VerifyQuickpaySMS(raw []byte, order QuickpayOrder) (*Response, error) {
	if err := order.Validate(); err != nil {
		return nil, err
	}
	r, err := c.VerifyResponse(raw)
	if err != nil {
		return nil, err
	}
	if err := order.checkSMS(r.Data, true); err != nil {
		return nil, err
	}
	return r, nil
}

// VerifyQuickpaySMS 只使用平台公钥验证历史短信申请回执。
func (v *Verifier) VerifyQuickpaySMS(raw []byte, order QuickpayOrder) (*Response, error) {
	if v == nil {
		return nil, ErrIdentity
	}
	return v.client.VerifyQuickpaySMS(raw, order)
}

// ValidateQuickpayConfirm 校验用户提交的六位短信码和支付结果通知地址。
func ValidateQuickpayConfirm(original QuickpayOrder, code, notify string) error {
	if original.Validate() != nil || !smsCode.MatchString(code) || notify != "" && !notifyURL(notify, 512) {
		return errQuickpayInput
	}
	return nil
}

// V3QuickpayPay 按商户保存的原指令复验短信回执，复用原日期和原流水。
// code 必须由持卡人提供，不会自动收取或重试。notify 为可选支付结果通知地址。
func (c *Client) V3QuickpayPay(ctx context.Context, original QuickpayOrder, raw []byte, code, notify string) (*Response, error) {
	if err := ValidateQuickpayConfirm(original, code, notify); err != nil {
		return nil, err
	}
	if ctx == nil {
		return nil, errQuickpayInput
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if _, err := c.VerifyQuickpaySMS(raw, original); err != nil {
		return nil, err
	}
	fields := gopay.BodyMap{"huifu_id": original.HuifuID, "req_date": original.ReqDate, "req_seq_id": original.ReqSeqID, "sms_code": code}
	if notify != "" {
		fields["notify_url"] = notify
	}
	r, err := c.Execute(ctx, QuickpayPayPath, fields)
	if err != nil {
		return nil, err
	}
	if err := original.checkConfirmation(r.Data); err != nil {
		return nil, err
	}
	return r, nil
}
