package huifu

import (
	"context"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/go-pay/gopay/internal/paywire"
)

var errWithholdPayRequest = errors.New("汇付代扣支付请求无效")

// ValidateWithholdPayRequest validates a V2 withholding payment request.
// It keeps the payment product separate from card-binding and quickpay flows.
func ValidateWithholdPayRequest(req WithholdPayRequest) error {
	if err := quickbuckleIdentity(req.HuifuId, req.ReqDate, req.ReqSeqId); err != nil ||
		!quickbuckleRequired(req.UserHuifuId, req.CardBindId, req.WithholdType, req.NotifyUrl) ||
		req.ExtendPayData == "" || req.RiskCheckData == "" || req.TerminalDeviceData == "" ||
		!tradeAmount(req.TransAmt) || !notifyURL(req.NotifyUrl, 512) || utf8.RuneCountInString(req.GoodsDesc) > 128 {
		return errWithholdPayRequest
	}
	for _, value := range []string{req.ExtendPayData, req.RiskCheckData, req.TerminalDeviceData} {
		if paywire.Object([]byte(value), MaxRequestBody) != nil {
			return errWithholdPayRequest
		}
	}
	if req.GoodsDesc == "" || !utf8.ValidString(req.GoodsDesc) || strings.TrimSpace(req.GoodsDesc) != req.GoodsDesc || strings.ContainsFunc(req.GoodsDesc, unicode.IsControl) {
		return errWithholdPayRequest
	}
	return nil
}

// WithholdPay submits one V2 withholding payment request.
// A successful synchronous response is an acceptance or a provider result.
// It is not a substitute for the signed notification or original-order query.
func (c *Client) WithholdPay(ctx context.Context, req WithholdPayRequest) (*Response, error) {
	if err := ValidateWithholdPayRequest(req); err != nil {
		return nil, err
	}
	return c.Execute(ctx, WithholdPayPath, req)
}
