package huiju

import (
	"context"
	"crypto/hmac"
	"encoding/json"
	"slices"
	"strconv"
)

// BatchRemitVerifier 是 FastpaySecurity 的可选扩展。实现方必须在可信边界内重新验签，
// 解开 sec_key 后按商户订单号逐笔核对收款账户和姓名，不向网络层返回明文。
type BatchRemitVerifier interface {
	VerifyBatchRemitRecipients(ctx context.Context, raw []byte, expected BatchRemitRequest) error
}

// QueryBatchRemitDetail 根据已保存的批量指令核对明细。网络请求只传商户批次号。
func (c *FastpayClient) QueryBatchRemitDetail(ctx context.Context, expected BatchRemitRequest) (*BatchRemitResult, error) {
	return c.checkBatchRemit(ctx, nil, expected, false)
}

// VerifyBatchRemitNotifyDetail 只接收异步通知，按提交时保存的指令核对每笔已受理明细。
func (c *FastpayClient) VerifyBatchRemitNotifyDetail(ctx context.Context, raw []byte, expected BatchRemitRequest) (*BatchRemitResult, error) {
	return c.checkBatchRemit(ctx, raw, expected, true)
}

func (c *FastpayClient) checkBatchRemit(ctx context.Context, raw []byte, expected BatchRemitRequest, notify bool) (*BatchRemitResult, error) {
	if c == nil || ctx == nil {
		return nil, ErrInput
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := expected.validate(); err != nil {
		return nil, err
	}
	verifier, ok := c.keyService().(BatchRemitVerifier)
	if !ok {
		return nil, ErrInput
	}
	expected.Details = slices.Clone(expected.Details)
	var r *FastpayResp
	var err error
	method := ""
	if notify {
		r, err = c.verified(ctx, raw)
	} else {
		method = MethodBatchRemitQuery
		r, err = c.batchQuery(ctx, expected.MerchantBatchNo)
	}
	if err != nil {
		return nil, err
	}
	result, err := parseBatchRemitResult(r, expected.MerchantBatchNo, method)
	if err != nil {
		return nil, err
	}
	if result.Status == "204" {
		return result, nil
	}
	if _, err := originalBatchDetails(expected, result); err != nil {
		return nil, err
	}
	if err := verifier.VerifyBatchRemitRecipients(ctx, []byte(r.Raw), expected); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, ErrIdentity
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func originalBatchDetails(req BatchRemitRequest, result *BatchRemitResult) (map[string]BatchRemitDetail, error) {
	if result == nil || result.MerchantBatchNo != req.MerchantBatchNo || result.RequestCount.String() != strconv.Itoa(len(req.Details)) {
		return nil, ErrIdentity
	}
	total, err := batchRemitRequestAmount(req)
	actual, parseErr := batchAmount(result.RequestAmount, 10)
	if err != nil || parseErr != nil || total != actual {
		return nil, ErrIdentity
	}
	byOrder := make(map[string]BatchRemitDetail, len(req.Details))
	for _, d := range req.Details {
		byOrder[d.MerchantOrderNo] = d
	}
	// 汇聚返回顺序可以与提交顺序不同。部分受理时只核对实际返回的已受理子集。
	for _, row := range result.Details {
		d, ok := byOrder[row.MerchantOrderNo]
		if !ok || row.TradeMerchantNo != d.TradeMerchantNo || aggregateCents(row.PaidAmount.String()) != aggregateCents(d.PaidAmount) {
			return nil, ErrIdentity
		}
	}
	return byOrder, nil
}

func (s localSecurity) VerifyBatchRemitRecipients(ctx context.Context, raw []byte, expected BatchRemitRequest) error {
	if err := expected.validate(); err != nil {
		return err
	}
	response, err := s.client.verified(ctx, raw)
	if err != nil {
		return err
	}
	var wire struct {
		Key string `json:"sec_key"`
	}
	if json.Unmarshal(raw, &wire) != nil || wire.Key == "" {
		return ErrIdentity
	}
	method := MethodBatchRemitQuery
	if response.RespCode == "" {
		method = ""
	}
	result, err := parseBatchRemitResult(response, expected.MerchantBatchNo, method)
	if err != nil || result.Status == "204" {
		return ErrIdentity
	}
	orders, err := originalBatchDetails(expected, result)
	if err != nil {
		return err
	}
	key, err := RsaDecryptPKCS1(wire.Key, s.client.priv)
	if err != nil || len(key) != 16 {
		return ErrIdentity
	}
	return verifyBatchRecipients(ctx, result.Details, orders, key)
}

func verifyBatchRecipients(ctx context.Context, rows []BatchRemitDetailResult, orders map[string]BatchRemitDetail, key string) error {
	for _, row := range rows {
		if err := ctx.Err(); err != nil {
			return err
		}
		d := orders[row.MerchantOrderNo]
		account, e1 := AesECBDecrypt(row.ReceiverAccountNo, key)
		name, e2 := AesECBDecrypt(row.ReceiverName, key)
		if e1 != nil || e2 != nil || !hmac.Equal([]byte(account), []byte(d.ReceiverAccountNo)) || !hmac.Equal([]byte(name), []byte(d.ReceiverName)) {
			return ErrIdentity
		}
	}
	return nil
}
