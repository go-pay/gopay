package huiju

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

var (
	aggregateOrder = regexp.MustCompile(`^[0-9A-Za-z_]{1,50}$`)
	requestAmount  = regexp.MustCompile(`^[0-9]{1,14}\.[0-9]{2}$`)
	ErrInput       = errors.New("joinpay: invalid product parameters")
	ErrIdentity    = errors.New("joinpay: original identity mismatch")
)

var prepayRequestFields = []string{
	"p0_Version", "p1_MerchantNo", "p2_OrderNo", "p3_Amount", "p4_Cur", "p5_ProductName", "p6_ProductDesc", "p7_Mp", "p8_ReturnUrl", "p9_NotifyUrl",
	"q1_FrpCode", "q2_MerchantBankCode", "q4_IsShowPic", "q5_OpenId", "q6_AuthCode", "q7_AppId", "q8_TerminalNo", "q9_TransactionModel", "qa_TradeMerchantNo",
	"qb_buyerId", "qh_HbFqNum", "qi_FqSellerPercen", "qj_DJPlan", "qk_DisablePayModel", "ql_TerminalIp", "qm_ContractId", "qn_SpecialInfo",
}

func validOrderURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.Fragment == "" && len(s) <= 300
}

func (c *JoinClient) prepayForm(body BodyMap) (url.Values, error) {
	if c == nil || c.MerchantNo == "" || len(body) == 0 {
		return nil, ErrInput
	}
	form := url.Values{}
	for key, raw := range body {
		if !slices.Contains(prepayRequestFields, key) {
			return nil, ErrInput
		}
		var v string
		switch n := raw.(type) {
		case string:
			v = n
		case json.Number:
			v = n.String()
		default:
			return nil, ErrInput
		}
		if key == "p0_Version" && v != "2.6" || key == "p1_MerchantNo" && v != c.MerchantNo {
			return nil, ErrIdentity
		}
		if v != "" {
			form.Set(key, v)
		}
	}
	form.Set("p0_Version", "2.6")
	form.Set("p1_MerchantNo", c.MerchantNo)
	order, product, amount := form.Get("p2_OrderNo"), form.Get("q1_FrpCode"), form.Get("p3_Amount")
	if !aggregateOrder.MatchString(order) || !aggregateOrder.MatchString(product) || !requestAmount.MatchString(amount) || aggregateCents(amount) == "" || form.Get("p4_Cur") != "1" {
		return nil, ErrInput
	}
	for key, limit := range map[string]int{"p5_ProductName": 60, "qa_TradeMerchantNo": 50, "p6_ProductDesc": 300, "p7_Mp": 100} {
		if utf8.RuneCountInString(form.Get(key)) > limit {
			return nil, ErrInput
		}
	}
	if strings.TrimSpace(form.Get("p5_ProductName")) == "" || strings.TrimSpace(form.Get("qa_TradeMerchantNo")) == "" {
		return nil, ErrInput
	}
	if v := form.Get("p9_NotifyUrl"); v != "" && !validOrderURL(v) {
		return nil, ErrInput
	}
	switch product {
	case TradeType_Wx_Gzh, TradeType_Wx_Xcx:
		if form.Get("q5_OpenId") == "" || form.Get("q7_AppId") == "" {
			return nil, ErrInput
		}
	case TradeType_Wx_AppV26, TradeType_Wx_AppMax, TradeType_Wx_H5Max, TradeType_Unionpay_Wxmp:
		if form.Get("q7_AppId") == "" {
			return nil, ErrInput
		}
	case TradeType_Ali_Card, TradeType_Wx_Card:
		if form.Get("q8_TerminalNo") == "" || net.ParseIP(form.Get("ql_TerminalIp")) == nil {
			return nil, ErrInput
		}
		fallthrough
	case TradeType_Jd_Card, TradeType_Qq_Card, TradeType_Unionpay_Card:
		if form.Get("q6_AuthCode") == "" {
			return nil, ErrInput
		}
	case TradeType_Ali_Fwc:
		if form.Get("qb_buyerId") == "" {
			return nil, ErrInput
		}
	}
	return form, nil
}

// AggregatePrepay sends a 2.6 aggregate order. A successful prepayment
// authorizes launching the selected product, never crediting an account.
func (c *JoinClient) AggregatePrepay(ctx context.Context, body BodyMap) (OrderQueryEvidence, error) {
	if ctx == nil {
		return nil, ErrInput
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	form, err := c.aggregatePrepayForm(body)
	if err != nil {
		return nil, err
	}
	if form.Get("q9_TransactionModel") == "MODEL2" {
		return nil, ErrInput
	}
	r, err := c.verifiedTradeRt(ctx, "uniPay", form, unionPrepayFields)
	if err != nil {
		return nil, err
	}
	return prepayResult(form, r)
}

func prepayResult(form url.Values, r OrderQueryEvidence) (OrderQueryEvidence, error) {
	if memo := form.Get("p7_Mp"); memo != "" && r["r5_Mp"] != memo {
		return nil, ErrIdentity
	}
	if product := form.Get("q1_FrpCode"); IsUnionAppProduct(product) {
		return unionPrepayResult(r, product, form.Get("p2_OrderNo"), form.Get("p3_Amount"))
	}
	if r["r0_Version"] != "2.6" || r["r2_OrderNo"] != form.Get("p2_OrderNo") || r["r4_Cur"] != "1" || r["r6_FrpCode"] != form.Get("q1_FrpCode") || aggregateCents(r["r3_Amount"]) != aggregateCents(form.Get("p3_Amount")) {
		return nil, ErrIdentity
	}
	if r["ra_Code"] != "100" {
		return nil, &AggregateError{Code: r["ra_Code"]}
	}
	if !validFastpayText(r["r7_TrxNo"], 30, true) {
		return nil, ErrIdentity
	}
	if r["r6_FrpCode"] == TradeType_Ali_H5 && (r["rc_Result"] == "" || form.Get("q9_TransactionModel") == "MODEL3" && !validH5Launch(r["rc_Result"])) {
		return nil, ErrIdentity
	}
	return r, nil
}

// ValidateAggregatePrepay validates an aggregate prepayment without signing or
// sending a request. It is intended for offline tools and CI checks.
func ValidateAggregatePrepay(merchant string, body BodyMap) error {
	if strings.TrimSpace(merchant) != merchant || merchant == "" {
		return ErrInput
	}
	c := &JoinClient{MerchantNo: merchant}
	form, err := c.aggregatePrepayForm(body)
	if err == nil && form.Get("q9_TransactionModel") == "MODEL2" {
		return ErrInput
	}
	return err
}

type AggregateError struct{ Code string }

func (e *AggregateError) Error() string { return "joinpay: aggregate prepayment not confirmed" }

// AggregateQuery returns only authenticated data. Query responses do not
// carry currency. Never manufacture that field from local configuration.
func (c *JoinClient) AggregateQuery(ctx context.Context, order string) (OrderQueryEvidence, error) {
	if c == nil || !aggregateOrder.MatchString(order) {
		return nil, ErrInput
	}
	form := url.Values{"p0_Version": {"2.6"}, "p1_MerchantNo": {c.MerchantNo}, "p2_OrderNo": {order}}
	r, err := c.verifiedTradeRt(ctx, "queryOrder", form, orderQuerySignFields)
	if err != nil {
		return nil, err
	}
	if r["r0_Version"] != "2.6" || r["r2_OrderNo"] != order || r["rb_Code"] == "" {
		return nil, ErrIdentity
	}
	if r["rb_Code"] == "100" && (r["ra_Status"] == "" || aggregateCents(r["r3_Amount"]) == "" || r["ra_Status"] == "100" && r["r5_TrxNo"] == "") {
		return nil, ErrIdentity
	}
	return r, nil
}
