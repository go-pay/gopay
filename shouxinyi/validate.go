package shouxinyi

import (
	"math"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

var fen = regexp.MustCompile(`^[1-9][0-9]{0,17}$`)

func validFen(s string) bool { return fen.MatchString(s) }

func validText(s string, limit int, required bool) bool {
	return (!required || s != "") && strings.TrimSpace(s) == s && utf8.ValidString(s) && utf8.RuneCountInString(s) <= limit && strings.IndexFunc(s, unicode.IsControl) < 0
}

func validURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && validText(raw, 200, true) && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && !strings.ContainsAny(raw, "#\\")
}

func validRequestID(id string) bool { return validHeaderIdentity(id, true) && len(id) <= 50 }

func paymentStatus(status string, query bool) bool {
	switch status {
	case "SUCCESS", "FAILED", "CANCEL":
		return true
	case "INIT":
		return query
	}
	return false
}

// ValidatePay 按统一收单字段表预检。金额、商品单价均为整数分。
func ValidatePay(req PayOrder) error {
	if !validRequestID(req.RequestId) || !validFen(req.OrderAmount) || req.OrderCurrency != "CNY" ||
		!validURL(req.NotifyUrl) || !validURL(req.CallbackUrl) || !validText(req.Remark, 300, false) || len(req.ProductDetails) == 0 {
		return ErrInput
	}
	ip := net.ParseIP(req.ClientIp)
	if ip == nil || !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return ErrInput
	}
	if req.Timeout != "" {
		n, err := strconv.Atoi(req.Timeout)
		if err != nil || n < 1 || n > 1440 || strconv.Itoa(n) != req.Timeout {
			return ErrInput
		}
	}
	if !validHeaderIdentity(req.PaymentModeCode, false) || len(req.PaymentModeCode) > 50 ||
		!validText(req.AppId, 100, false) || !validText(req.OpenId, 100, false) || !validText(req.AuthCode, 50, false) ||
		!validText(req.ReportTerminalNo, 8, req.AuthCode != "") || !validText(req.ReportSerialNo, 50, false) ||
		!validText(req.BindCardId, 50, false) || !validText(req.MerchantUserId, 30, false) || !validText(req.PayMerchantId, 9, false) ||
		!validText(req.ProjectId, 50, false) || !validText(req.SerialNumber, 50, req.PaymentModeCode == "OFFLINE-EXCLUSIVE_PRO") {
		return ErrInput
	}
	if !option(req.SplitMark, "DO_SPLIT", "NOT_DO_SPLIT") || !option(req.SubsidyMark, "DO_SUBSIDY", "NOT_DO_SUBSIDY") ||
		!option(req.NeedOpenLink, "0", "1") || !option(req.IsBackUsersSign, "0", "1") || !option(req.LanguageType, "ZH", "EN") ||
		!validAccountLimit(req.LimitAccType) {
		return ErrInput
	}
	for _, item := range req.ProductDetails {
		if !validText(item.Name, 500, true) || item.Quantity == 0 || uint64(item.Quantity) > math.MaxInt64 ||
			item.Amount != "0" && !validFen(item.Amount) || !validText(item.Receiver, 200, false) || !validText(item.Description, 500, false) {
			return ErrInput
		}
	}
	p := req.Payer
	if !validText(p.Name, 100, false) || !validText(p.PhoneNum, 50, false) || !option(p.IdType, "IDCARD") ||
		p.IdNum != "" && (!validText(p.IdNum, 18, true) || len(p.IdNum) != 18 || p.IdType != "IDCARD") ||
		!validText(p.BankCardNum, 100, false) || !validText(p.Email, 50, false) {
		return ErrInput
	}
	if w := req.WeboxParams; w != nil && w.PayAuthType != "FORCE_FACE_SCAN" {
		return ErrInput
	}
	if i := req.InstalmentParams; i != nil {
		if !option(i.InterestType, "USER_INTEREST", "MERCHANT_INTEREST") || !validText(i.SuppBankCodes, 1024, false) ||
			!validText(i.LimitNum, 50, false) || !validText(i.StoreNo, 100, false) || !validText(i.StoreName, 15, false) ||
			(i.StoreNo == "") != (i.StoreName == "") {
			return ErrInput
		}
	}
	if req.SubsidyAmount != "" && !validFen(req.SubsidyAmount) || len(req.SubsidyDetail) > 5 {
		return ErrInput
	}
	if req.SubsidyMark == "NOT_DO_SUBSIDY" && (req.SubsidyAmount != "" || len(req.SubsidyDetail) != 0) {
		return ErrInput
	}
	for _, row := range req.SubsidyDetail {
		if !validText(row.SubsidyMerchantId, 30, true) || !validFen(row.SubsidyDetailAmount) {
			return ErrInput
		}
	}
	return nil
}

func option(v string, allowed ...string) bool { return v == "" || slices.Contains(allowed, v) }

func validAccountLimit(value string) bool {
	if value == "" {
		return true
	}
	if !validText(value, 200, true) {
		return false
	}
	var installment, account bool
	for _, code := range strings.Split(value, ",") {
		switch code {
		case "ALIPAY_HB_FQ_NUM_3", "ALIPAY_HB_FQ_NUM_6", "ALIPAY_HB_FQ_NUM_12":
			if installment {
				return false
			}
			installment = true
		case "DISABLE_CREDIT_CARD", "WEBOX_BALANCE_PAY", "ONLY_BANKCARD_PAY", "ONLY_DEBIT_CARD":
			if account {
				return false
			}
			account = true
		default:
			return false
		}
	}
	return true
}

// CheckProductAmount 在要求订单金额等于商品单价乘数量之和时单独调用。
// 按剩余金额做除法比较，避免乘法和累计溢出。
func (p PayOrder) CheckProductAmount() error {
	if !validFen(p.OrderAmount) || len(p.ProductDetails) == 0 {
		return ErrInput
	}
	remain, _ := strconv.ParseUint(p.OrderAmount, 10, 64)
	for _, item := range p.ProductDetails {
		if item.Quantity == 0 || uint64(item.Quantity) > math.MaxInt64 || item.Amount != "0" && !validFen(item.Amount) {
			return ErrInput
		}
		price, _ := strconv.ParseUint(item.Amount, 10, 64)
		if price > remain/uint64(item.Quantity) {
			return ErrIdentity
		}
		remain -= price * uint64(item.Quantity)
	}
	if remain != 0 {
		return ErrIdentity
	}
	return nil
}

func validOrderResult(status, amount, currency, serial, refunded, count string, query bool) bool {
	if !paymentStatus(status, query) || !validFen(amount) || currency != "CNY" || !validText(serial, 128, status == "SUCCESS") {
		return false
	}
	if count != "" && count != "0" && !validFen(count) {
		return false
	}
	if refunded != "" && refunded != "0" && (!validFen(refunded) || len(refunded) > len(amount) || len(refunded) == len(amount) && refunded > amount) {
		return false
	}
	return true
}
