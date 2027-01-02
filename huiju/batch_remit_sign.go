package huiju

import (
	"context"
	"net/http"
	"reflect"
	"slices"
	"strings"

	"github.com/go-pay/gopay"
	"github.com/go-pay/gopay/internal/paywire"
)

// BatchRemitSigner 是 FastpaySecurity 的可选扩展。实现方在同一可信边界内
// 校验并加密每条收款资料，签署整个批次，返回的 sec_key 必须为密文。
type BatchRemitSigner interface {
	SealBatchRemit(ctx context.Context, req BatchRemitRequest) (map[string]string, error)
}

// BuildBatchRemitRequest 签署批量委托付款指令，不执行网络请求。
func (c *FastpayClient) BuildBatchRemitRequest(ctx context.Context, req BatchRemitRequest) (*http.Request, error) {
	if err := c.ready(ctx, remitPath); err != nil {
		return nil, err
	}
	if err := req.validate(); err != nil {
		return nil, err
	}
	signer, ok := c.keyService().(BatchRemitSigner)
	if !ok {
		return nil, ErrInput
	}
	input := req
	input.Details = slices.Clone(req.Details)
	params, err := signer.SealBatchRemit(ctx, input)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, gopay.SignatureErr
	}
	if !c.validBatchParameters(params, req) {
		return nil, ErrIdentity
	}
	body, err := marshalNoEscape(params)
	if err != nil || len(body) > maxGatewayBody {
		return nil, ErrInput
	}
	return c.signedRequest(ctx, remitPath, []byte(body))
}

func (s localSecurity) SealBatchRemit(ctx context.Context, req BatchRemitRequest) (map[string]string, error) {
	if ctx == nil || s.client == nil || s.client.priv == nil || s.client.platformPub == nil {
		return nil, ErrInput
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := req.validate(); err != nil {
		return nil, err
	}
	key, err := s.client.randAlnum(16)
	if err != nil {
		return nil, gopay.SignatureErr
	}
	data, err := s.client.batchRemitData(req, key)
	if err != nil {
		return nil, gopay.SignatureErr
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return s.client.buildSignedParams(MethodBatchRemit, "2.0", data, key)
}

// 网络层核对签名服务返回的外层路由及所有非敏感指令，不接收额外字段或空密文。
func (c *FastpayClient) validBatchParameters(p map[string]string, req BatchRemitRequest) bool {
	if len(p) != 8 || p["mch_no"] != c.MchNo || p["sign_type"] != c.signatureType() || p["method"] != MethodBatchRemit ||
		p["version"] != "2.0" || len(p["rand_str"]) != 32 || strings.Trim(p["rand_str"], fastpayAlnum) != "" ||
		!sealedValue(p["sign"]) || !sealedValue(p["sec_key"]) {
		return false
	}
	var data map[string]any
	if paywire.DecodeObject([]byte(p["data"]), maxGatewayBody, &data) != nil {
		return false
	}
	rows, ok := data["details"].([]any)
	if !ok || len(rows) != len(req.Details) {
		return false
	}
	delete(data, "details")
	if !reflect.DeepEqual(data, req.header()) {
		return false
	}
	for i, raw := range rows {
		row, ok := raw.(map[string]any)
		if !ok {
			return false
		}
		account, _ := row["receiver_account_no"].(string)
		name, _ := row["receiver_name"].(string)
		d := req.Details[i]
		if !sealedValue(account) || !sealedValue(name) || account == d.ReceiverAccountNo || name == d.ReceiverName ||
			!reflect.DeepEqual(row, d.fields(account, name)) {
			return false
		}
	}
	return true
}

func (req BatchRemitRequest) header() map[string]any {
	data := map[string]any{"product_code": remitProduct(req.ProductCode), "merchant_batch_no": req.MerchantBatchNo}
	putIf(data, "callback_url", req.CallbackURL)
	putIf(data, "first_product_code", req.FirstProductCode)
	return data
}

func (d BatchRemitDetail) fields(account, name string) map[string]any {
	item := map[string]any{
		"merchant_order_no": d.MerchantOrderNo, "receiver_account_no": account, "receiver_name": name,
		"receiver_account_type": d.ReceiverAccountType, "paid_amount": d.PaidAmount,
		"is_checked": d.IsChecked, "paid_desc": d.PaidDesc, "paid_use": d.PaidUse,
	}
	putIf(item, "trade_merchant_no", d.TradeMerchantNo)
	putIf(item, "receiver_bank_channel_no", d.ReceiverBankChannelNo)
	return item
}
