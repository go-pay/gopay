package huiju

import (
	"net"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/go-pay/gopay/internal/paywire"
)

var (
	alipayBuyer     = regexp.MustCompile(`^2088[0-9]{12}$`)
	aggregateCode   = regexp.MustCompile(`^[0-9]{1,80}$`)
	installment     = regexp.MustCompile(`^[1-9][0-9]{0,4}$`)
	miniProgramPage = regexp.MustCompile(`^/?[A-Za-z0-9_-]+(/[A-Za-z0-9_.-]+)+$`)
)

func aggregateProduct(product string) bool {
	switch product {
	case TradeType_ALi_Native, TradeType_Ali_Card, TradeType_ALi_App, TradeType_Ali_H5, TradeType_Ali_Fwc, TradeType_Ali_Syt,
		TradeType_Wx_Native, TradeType_Wx_Card, TradeType_Wx_App, TradeType_Wx_H5, TradeType_Wx_Gzh, TradeType_Wx_Xcx,
		TradeType_Wx_AppV26, TradeType_Wx_AppMax, TradeType_Wx_H5Max,
		TradeType_Jd_Native, TradeType_Jd_Card, TradeType_Jd_App, TradeType_Jd_H5,
		TradeType_Qq_Native, TradeType_Qq_Card, TradeType_Qq_App, TradeType_Qq_H5, TradeType_Qq_Gzh,
		TradeType_Unionpay_Native, TradeType_Unionpay_Card, TradeType_Unionpay_App, TradeType_Unionpay_H5,
		TradeType_Unionpay_Cashier, TradeType_Unionpay_Wxmp, TradeType_Unionpay_JfqCom, TradeType_Unionpay_JfqMch,
		TradeType_Baidu_Native, TradeType_Suning_Native:
		return true
	}
	return false
}

// V2.6.12 的产品条件只用于 tradeRt。旧 .action 产品保留各自接口边界。
func (c *JoinClient) aggregatePrepayForm(body BodyMap) (url.Values, error) {
	form, err := c.prepayForm(body)
	if err != nil {
		return nil, err
	}
	product := form.Get("q1_FrpCode")
	if !aggregateProduct(product) || !validFastpayText(c.MerchantNo, 15, true) {
		return nil, ErrInput
	}
	for key, v := range form {
		if !utf8.ValidString(v[0]) || strings.IndexFunc(v[0], unicode.IsControl) >= 0 && key != "qj_DJPlan" && key != "qn_SpecialInfo" {
			return nil, ErrInput
		}
	}
	for key, limit := range map[string]int{
		"q2_MerchantBankCode": 20, "q5_OpenId": 100, "q6_AuthCode": 80, "q7_AppId": 50, "q8_TerminalNo": 50,
		"qa_TradeMerchantNo": 50, "qk_DisablePayModel": 100, "ql_TerminalIp": 64, "qm_ContractId": 50,
	} {
		if !validFastpayText(form.Get(key), limit, false) {
			return nil, ErrInput
		}
	}
	if v := form.Get("p9_NotifyUrl"); v != "" && !aggregateURL(v) {
		return nil, ErrInput
	}
	if v := form.Get("p8_ReturnUrl"); v != "" && !aggregateReturnURL(product, v) {
		return nil, ErrInput
	}
	if v := form.Get("q4_IsShowPic"); v != "" && (v != "1" || !strings.HasSuffix(product, "_NATIVE")) {
		return nil, ErrInput
	}
	if v := form.Get("q6_AuthCode"); v != "" && (!strings.HasSuffix(product, "_CARD") || !aggregateCode.MatchString(v)) {
		return nil, ErrInput
	}
	if ip := form.Get("ql_TerminalIp"); ip != "" && net.ParseIP(ip) == nil {
		return nil, ErrInput
	}
	if v := form.Get("q9_TransactionModel"); v != "" && (product != TradeType_Ali_H5 || v != "MODEL1" && v != "MODEL2" && v != "MODEL3") {
		return nil, ErrInput
	}
	if v := form.Get("qb_buyerId"); v != "" && (product != TradeType_Ali_Fwc || !alipayBuyer.MatchString(v)) {
		return nil, ErrInput
	}
	if form.Get("qm_ContractId") != "" && product != TradeType_Unionpay_Wxmp {
		return nil, ErrInput
	}
	periods, fee := form.Get("qh_HbFqNum"), form.Get("qi_FqSellerPercen")
	if periods != "" || fee != "" {
		if !strings.HasPrefix(product, "ALIPAY_") || !installment.MatchString(periods) || fee != "" && fee != "0" {
			return nil, ErrInput
		}
	}
	if v := form.Get("qk_DisablePayModel"); v != "" && !disabledPayment(product, v) {
		return nil, ErrInput
	}
	if v := form.Get("qj_DJPlan"); v != "" && !validDJPlan(v) {
		return nil, ErrInput
	}
	if v := form.Get("qn_SpecialInfo"); v != "" && !validSpecialInfo(v, product, form.Get("p3_Amount")) {
		return nil, ErrInput
	}
	return form, nil
}

func aggregateURL(raw string) bool {
	return validOrderURL(raw) && !strings.ContainsAny(raw, "#\\ ") && !strings.ContainsFunc(raw, unicode.IsControl)
}

func aggregateReturnURL(product, raw string) bool {
	if product != TradeType_Unionpay_H5 && product != TradeType_Unionpay_Wxmp {
		return false
	}
	if aggregateURL(raw) {
		return true
	}
	if product != TradeType_Unionpay_Wxmp || len(raw) > 300 || strings.ContainsAny(raw, "#\\ ") {
		return false
	}
	path, _, _ := strings.Cut(raw, "?")
	return miniProgramPage.MatchString(path) && !strings.Contains(path, "/..") && !strings.Contains(path, "/.")
}

func disabledPayment(product, code string) bool {
	switch {
	case strings.HasPrefix(product, "WEIXIN_"):
		return code == "no_credit"
	case strings.HasPrefix(product, "UNIONPAY_"):
		return product != TradeType_Unionpay_JfqCom && product != TradeType_Unionpay_JfqMch && code == "no_credit"
	case strings.HasPrefix(product, "ALIPAY_"):
		switch code {
		case "balance", "moneyFund", "debitCardExpress", "creditCard", "pcredit", "pcreditpayInstallment", "credit_group":
			return true
		}
	}
	return false
}

func validDJPlan(raw string) bool {
	var plan map[string]string
	if utf8.RuneCountInString(raw) > 500 || paywire.DecodeObject([]byte(raw), paywire.Limit, &plan) != nil || len(plan) == 0 {
		return false
	}
	limits := map[string]int{"headline": 10, "subheading_1": 19, "subheading_2": 19, "remark": 22, "hyperlink": 255, "hyperlink_location": 16}
	for k, v := range plan {
		if limits[k] == 0 || !validFastpayText(v, limits[k], true) {
			return false
		}
	}
	if link := plan["hyperlink"]; link != "" && !aggregateURL(link) {
		return false
	}
	switch pos := plan["hyperlink_location"]; pos {
	case "":
		return true
	case "headline", "subheading_1", "subheading_2", "remark":
		return plan[pos] != "" && plan["hyperlink"] != ""
	}
	return false
}
