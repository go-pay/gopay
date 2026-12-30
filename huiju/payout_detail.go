package huiju

import (
	"context"
	"crypto/hmac"
	"encoding/json"
	"slices"
	"strings"

	"github.com/go-pay/gopay/internal/paywire"
)

// LegacyPayoutNotifySuccess 仅用于 104 号旧代付通知，验签并可靠接收后返回这份 JSON。
const LegacyPayoutNotifySuccess = `{"statusCode":"2001","message":"成功"}`

// LegacyPayoutOrder 用于查证 104/105 旧代付订单。收款资料保留原协议中的值，不能与 /remit 混用。
type LegacyPayoutOrder struct {
	MerchantOrderNo      string
	TradeMerchantNo      string
	PlatformSerialNo     string
	ReceiverAccountNoEnc string `json:"-"`
	ReceiverNameEnc      string `json:"-"`
	PaidAmount           string
}

func (r LegacyPayoutOrder) Validate() error {
	if !legacyNumber.MatchString(r.MerchantOrderNo) || !validFastpayText(r.TradeMerchantNo, 15, false) ||
		!validFastpayText(r.PlatformSerialNo, 64, false) || !validFastpayText(r.ReceiverAccountNoEnc, 0, true) ||
		!validFastpayText(r.ReceiverNameEnc, 0, true) || !requestAmount.MatchString(r.PaidAmount) || aggregateCents(r.PaidAmount) == "" {
		return ErrInput
	}
	return nil
}

// LegacyPayoutResult 不包含收款人或账户。214 仅表示平台未查到该笔订单。
type LegacyPayoutResult struct {
	MerchantOrderNo  string
	TradeMerchantNo  string
	PlatformSerialNo string
	Status           string
	ErrorCode        string
	PaidAmount       string
	Fee              string
}

// QueryLegacyPayoutDetail 向 105 号接口只提交商户号、原订单号和请求签名，收款信息在本地核对。
func (c *JoinClient) QueryLegacyPayoutDetail(ctx context.Context, original LegacyPayoutOrder) (*LegacyPayoutResult, error) {
	if c == nil || ctx == nil || original.Validate() != nil {
		return nil, ErrInput
	}
	client := c.WithContext(ctx)
	b, err := client.preparePayout(BodyMap{"merchantOrderNo": original.MerchantOrderNo}, "userNo merchantOrderNo")
	if err != nil {
		return nil, err
	}
	_, resp, err := client.legacyPayment("single_query", joinURL_SinglePayQuery, b, c.MerchantNo+original.MerchantOrderNo)
	if err != nil {
		return nil, err
	}
	if resp.status != "2001" {
		return nil, ErrIdentity
	}
	return original.check(resp.data, false)
}

// VerifyLegacyPayoutNotifyDetail 验签 104 号接口的原始 JSON 通知，并检查原指令和终态。
// 通知签名使用 errorCodeDesc，查单签名使用 errorDesc。
func (c *JoinClient) VerifyLegacyPayoutNotifyDetail(raw []byte, original LegacyPayoutOrder) (*LegacyPayoutResult, error) {
	if err := original.Validate(); err != nil {
		return nil, err
	}
	if _, err := c.VerifyLegacyPayoutNotify(raw); err != nil {
		return nil, err
	}
	var fields map[string]any
	if err := paywire.DecodeObject(raw, maxGatewayBody, &fields); err != nil {
		return nil, err
	}
	return original.check(fields, true)
}

func (r LegacyPayoutOrder) check(data map[string]any, notify bool) (*LegacyPayoutResult, error) {
	fields := paymentFields["single_query"]
	if notify {
		fields = strings.Replace(fields, "errorDesc", "errorCodeDesc", 1)
	}
	allowed := strings.Fields(fields)
	for k, v := range data {
		if k != "hmac" && !slices.Contains(allowed, k) {
			return nil, ErrIdentity
		}
		switch k {
		case "status", "paidAmount", "fee":
			switch v.(type) {
			case string, json.Number:
			default:
				return nil, ErrIdentity
			}
		default:
			if v != nil {
				if _, ok := v.(string); !ok {
					return nil, ErrIdentity
				}
			}
		}
	}
	text := func(name string) string {
		switch v := data[name].(type) {
		case string:
			return v
		case json.Number:
			return v.String()
		}
		return ""
	}
	out := &LegacyPayoutResult{MerchantOrderNo: text("merchantOrderNo"), TradeMerchantNo: text("tradeMerchantNo"),
		PlatformSerialNo: text("platformSerialNo"), Status: text("status"), ErrorCode: text("errorCode"),
		PaidAmount: text("paidAmount"), Fee: text("fee")}
	if out.MerchantOrderNo != r.MerchantOrderNo || !validFastpayText(out.ErrorCode, 32, false) {
		return nil, ErrIdentity
	}
	switch out.Status {
	case "214":
		if notify || r.PlatformSerialNo != "" || out.TradeMerchantNo != "" && out.TradeMerchantNo != r.TradeMerchantNo ||
			out.PlatformSerialNo != "" || out.PaidAmount != "" || out.Fee != "" || text("receiverAccountNoEnc") != "" || text("receiverNameEnc") != "" {
			return nil, ErrIdentity
		}
		return out, nil
	case "205":
		if out.ErrorCode != "" {
			return nil, ErrIdentity
		}
	case "204", "208":
		if unresolvedRemit(out.ErrorCode) || out.ErrorCode == "300002014" || out.ErrorCode == "300003020" {
			return nil, ErrIdentity
		}
	case "201", "202", "203", "210", "211", "212", "213":
		if notify {
			return nil, ErrIdentity
		}
	default:
		return nil, ErrIdentity
	}
	if !validFastpayText(out.PlatformSerialNo, 64, true) || r.PlatformSerialNo != "" && r.PlatformSerialNo != out.PlatformSerialNo ||
		out.TradeMerchantNo != r.TradeMerchantNo || !aggregateYuan.MatchString(out.Fee) ||
		aggregateCents(out.PaidAmount) != aggregateCents(r.PaidAmount) ||
		!hmac.Equal([]byte(text("receiverAccountNoEnc")), []byte(r.ReceiverAccountNoEnc)) ||
		!hmac.Equal([]byte(text("receiverNameEnc")), []byte(r.ReceiverNameEnc)) {
		return nil, ErrIdentity
	}
	return out, nil
}
