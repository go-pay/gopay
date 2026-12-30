package huiju

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

func validFastpayText(text string, limit int, required bool) bool {
	return (!required || text != "") && utf8.ValidString(text) && strings.TrimSpace(text) == text &&
		strings.IndexFunc(text, unicode.IsControl) < 0 && (limit == 0 || utf8.RuneCountInString(text) <= limit)
}

func validFastpayAmount(amount string) bool {
	return len(amount) <= 13 && requestAmount.MatchString(amount) && aggregateCents(amount) != "" &&
		(amount[0] != '0' || amount[1] == '.')
}

func validFastpayValue(value FlexString) bool {
	whole, _, _ := strings.Cut(value.String(), ".")
	return len(whole) <= 10 && !(len(whole) > 1 && whole[0] == '0') && aggregateCents(value.String()) != ""
}

// ValidateAgreementSignSms 校验协议签约短信。签约金额可空，不用于实际扣款。
func ValidateAgreementSignSms(r AgreementSignSmsReq) error {
	if !validFastpayOrder(r.OrderNo, 32) || !fastpayTime(r.ReqTime) || !validFastpayText(r.MchNoTrade, 15, false) ||
		r.Amount != "" && !validFastpayAmount(r.Amount) || r.SignWay != "" && r.SignWay != "3" ||
		!validFastpayText(r.FaceTrxNo, 50, false) || !validCardFields(r.PayerName, r.IDType, r.IDNo, r.BankCardNo, r.MobileNo, r.ExpireDate, r.CVV) {
		return ErrInput
	}
	return nil
}

// ValidateAgreementGwSign 校验网关签约。V1.6 §4.3 只列四个可用银行码。
func ValidateAgreementGwSign(r AgreementGwSignReq) error {
	if !validFastpayOrder(r.OrderNo, 32) || !validFastpayText(r.PayerName, 20, true) || !validFastpayText(r.IDNo, 50, true) || !validIDType(r.IDType) ||
		r.BankCardType != "1" && r.BankCardType != "2" || r.Model != "" && r.Model != "REDIRECT" && r.Model != "POST" ||
		!validOrderURL(r.ReturnURL) || len(r.ReturnURL) > 255 || r.CallbackURL != "" && (!validOrderURL(r.CallbackURL) || len(r.CallbackURL) > 255) {
		return ErrInput
	}
	switch r.BankCode {
	case "GRCB", "CMBC", "PINGANBANK", "CGB":
		return nil
	}
	return ErrInput
}

func validIDType(s string) bool {
	switch s {
	case "1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12":
		return true
	}
	return false
}

func validCardFields(name, idType, idNo, card, mobile, expiry, securityCode string) bool {
	if !validFastpayText(name, 0, true) || !validIDType(idType) || !validFastpayText(idNo, 0, true) || !validFastpayText(card, 0, true) || !validFastpayText(mobile, 0, true) {
		return false
	}
	if expiry == "" || securityCode == "" {
		return expiry == "" && securityCode == ""
	}
	e, err := time.Parse("06/01", expiry)
	return err == nil && e.Format("06/01") == expiry && len(securityCode) >= 3 && len(securityCode) <= 4 && strings.Trim(securityCode, "0123456789") == ""
}

func validInstallment(num, mode string) bool {
	switch num {
	case "":
		return mode == ""
	case "3", "6", "9", "12", "18", "24", "36":
		return mode == "0" || mode == "1" || mode == "2"
	}
	return false
}

func validPayment(r AgreementPayReq) bool {
	return validFastpayOrder(r.OrderNo, 32) && validFastpayText(r.MchNoTrade, 15, false) && validFastpayAmount(r.Amount) && fastpayTime(r.ReqTime) &&
		validFastpayText(r.OrderDesc, 60, true) && validOrderURL(r.CallbackURL) && len(r.CallbackURL) <= 256 && validFastpayText(r.CallbackParam, 50, false) &&
		validFastpayText(r.FaceTrxNo, 50, false) && validInstallment(r.IPNum, r.IPMode)
}

func onePaymentID(sign, card string) bool {
	return (sign == "") != (card == "") && validFastpayText(sign, 0, false) && validFastpayText(card, 0, false)
}

// ValidateAgreementPay 校验协议有短支付短信或无短支付指令。
func ValidateAgreementPay(r AgreementPayReq) error {
	if !validPayment(r) ||
		!onePaymentID(r.SignNo, r.BankCardNo) {
		return ErrInput
	}
	return nil
}

// ValidateDirectPaySms 校验快捷直接支付短信申请。调用方需传入最终使用的通知地址。
func ValidateDirectPaySms(r DirectPaySmsReq) error {
	payment := AgreementPayReq{OrderNo: r.OrderNo, MchNoTrade: r.MchNoTrade, Amount: r.Amount, ReqTime: r.ReqTime,
		OrderDesc: r.OrderDesc, CallbackURL: r.CallbackURL, CallbackParam: r.CallbackParam, FaceTrxNo: r.FaceTrxNo, IPNum: r.IPNum, IPMode: r.IPMode}
	if !validPayment(payment) ||
		!validCardFields(r.PayerName, r.IDType, r.IDNo, r.BankCardNo, r.MobileNo, r.ExpireDate, r.CVV) {
		return ErrInput
	}
	return nil
}

// ValidateSmsPay 校验协议或直接支付的短信确认参数。
func ValidateSmsPay(r DirectSmsPayReq) error {
	if !validFastpayOrder(r.OrderNo, 32) || !fastpayTime(r.ReqTime) || !validFastpayText(r.MchNoTrade, 15, false) || !validFastpayText(r.SmsCode, 0, true) {
		return ErrInput
	}
	return nil
}

// ValidateAgreementUnSign 校验解约请求，签约号和卡号只上送一个。
func ValidateAgreementUnSign(r AgreementUnSignReq) error {
	if !validFastpayOrder(r.OrderNo, 32) || !fastpayTime(r.ReqTime) || !onePaymentID(r.SignNo, r.BankCardNo) {
		return ErrInput
	}
	return nil
}
