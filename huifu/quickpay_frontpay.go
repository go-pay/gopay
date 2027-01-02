package huifu

import (
	"net/netip"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

var sharedAddressSpace = netip.MustParsePrefix("100.64.0.0/10")

// 斗拱《业务种类字典》快捷支付表。网银、代扣各有独立的取值范围。
func quickpayBusiness(code string) bool {
	switch code {
	case "100001", "100002", "100003", "100004", "100005", "100006", "100007", "100099",
		"110001", "110002", "110003", "110004", "110005", "110006", "110007", "110008",
		"110009", "110010", "110011", "110012", "110013", "110014", "110015", "110016",
		"110017", "110018", "110019", "110020", "110021", "110022", "110099", "120001",
		"120002", "120003", "120004", "120005", "120006", "120014", "120015", "120016",
		"120017", "120019", "120020", "120099", "130003", "130007", "150001", "150002",
		"150099":
		return true
	}
	return false
}

// ValidateQuickpayFrontpay 校验页面快捷支付，支持 PC 和 H5。三个扩展字段均为 JSON 字符串。
// 只校验原始参数，不代填设备、商户业务分类或支付时限。
func ValidateQuickpayFrontpay(req QuickpayFrontpayRequest) error {
	if !tradeID(req.HuifuId, 32) || !tradeID(req.ReqSeqId, 64) || !validDate(req.ReqDate) ||
		!tradeAmount(req.TransAmt) || !notifyURL(req.NotifyUrl, 512) {
		return errQuickpayInput
	}
	_, bank, err := tradeJSON("extend_pay_data", req.ExtendPayData)
	if err != nil || !quickpayExtension("nucc_data", bank) || strings.ContainsAny(quickpayString(bank, "goods_short_name"), "<>&'\"") ||
		!quickpayBusiness(quickpayString(bank, "biz_tp")) {
		return errQuickpayInput
	}
	switch bank["gw_chnnl_tp"] {
	case "01", "02", "03", "99":
	default:
		return errQuickpayInput
	}
	if !onlineDevice(req.TerminalDeviceData, req.RiskCheckData) {
		return errQuickpayInput
	}
	for key, value := range req.ExtendInfos {
		if key == "acct_split_bunch" {
			if _, _, err := tradeJSON(key, quickpayString(req.ExtendInfos, key)); err != nil {
				return errQuickpayInput
			}
			continue
		}
		s, ok := value.(string)
		if !ok || s == "" || !utf8.ValidString(s) || strings.TrimSpace(s) != s || strings.ContainsFunc(s, unicode.IsControl) {
			return errQuickpayInput
		}
		var valid bool
		switch key {
		case "user_huifu_id":
			valid = tradeID(s, 32)
		case "order_type":
			valid = s == "P" || s == "R"
		case "request_type":
			valid = s == "P" || s == "M"
		case "time_expire":
			expire, err := time.Parse("20060102150405", s)
			valid = len(s) == 14 && err == nil && expire.Year() > 0 && s[:8] >= req.ReqDate
		case "goods_desc":
			valid = utf8.RuneCountInString(s) <= 64
		case "delay_acct_flag":
			valid = s == "Y" || s == "N"
		case "fee_flag":
			valid = s == "1" || s == "2"
		case "remark":
			valid = utf8.RuneCountInString(s) <= 1024
		case "front_url":
			valid = notifyURL(s, 120)
		}
		if !valid {
			return errQuickpayInput
		}
	}
	return nil
}

func onlineDevice(terminal, risk string) bool {
	_, device, err := tradeJSON("terminal_device_data", terminal)
	if err != nil || !quickpayExtension("terminal_device_data", device) || !onlineAddress(quickpayString(device, "device_ip")) {
		return false
	}
	_, info, err := tradeJSON("risk_check_data", risk)
	return err == nil && validQuickpayRisk(info) && (info["ip_addr"] == nil || onlineAddress(quickpayString(info, "ip_addr")))
}

func onlineAddress(value string) bool {
	ip, err := netip.ParseAddr(value)
	ip = ip.Unmap()
	return err == nil && ip.Zone() == "" && ip.IsGlobalUnicast() && !ip.IsPrivate() && !sharedAddressSpace.Contains(ip)
}

// QuickpayFormURL 从 QuickpayFrontpay 已验签的同步应答提取待支付页面。
// 只匹配本次请求。跳转地址不证明交易到账，后续仍须验签通知或查询原单。
func (r *Response) QuickpayFormURL(req QuickpayFrontpayRequest) (string, error) {
	if ValidateQuickpayFrontpay(req) != nil || r == nil || len(r.DataRaw) == 0 || r.Sign == "" ||
		r.Data["huifu_id"] != req.HuifuId || r.Data["req_seq_id"] != req.ReqSeqId || r.Data["req_date"] != req.ReqDate ||
		!tradeID(r.Data["hf_seq_id"], 128) || r.Data["resp_code"] != "00000000" && r.Data["resp_code"] != "00000100" {
		return "", ErrIdentity
	}
	if v, ok := r.Data["trans_stat"]; ok && v != "P" {
		return "", ErrIdentity
	}
	if v, ok := r.Data["trans_amt"]; ok && v != req.TransAmt {
		return "", ErrIdentity
	}
	mode := req.ExtendInfos["request_type"]
	if mode == nil {
		mode = "P"
	}
	if v, ok := r.Data["request_type"]; ok && v != mode {
		return "", ErrIdentity
	}
	link := quickpayString(r.Data, "form_url")
	if !notifyURL(link, 256) {
		return "", ErrIdentity
	}
	return link, nil
}
