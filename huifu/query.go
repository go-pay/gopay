package huifu

import (
	"context"
	"errors"

	"github.com/go-pay/gopay"
)

// ErrIdentity 表示已验签数据不足以证明指定交易的结果。
var ErrIdentity = errors.New("汇付原交易凭据不匹配或不完整")

// ScanpayOrder 是接入方保存的支付或退款记录。金额单位元，退款记录使用退款日期和退款流水号。
type ScanpayOrder struct {
	HuifuID  string
	ReqDate  string
	ReqSeqID string
	HFSeqID  string
	Amount   string
}

func (r ScanpayOrder) Validate() error {
	if !tradeID(r.HuifuID, 32) || !validDate(r.ReqDate) || !tradeID(r.ReqSeqID, 128) ||
		r.HFSeqID != "" && !tradeID(r.HFSeqID, 128) || !tradeAmount(r.Amount) {
		return errors.New("汇付原交易参数无效")
	}
	return nil
}

// V4ScanpayQueryDetail 按本地原支付记录查证，预期金额与平台流水只在本地核对。
func (c *Client) V4ScanpayQueryDetail(ctx context.Context, original ScanpayOrder) (*Response, error) {
	return c.queryDetail(ctx, original, false)
}

// V4ScanpayRefundQueryDetail 只使用本次退款记录。核对 ord_amt，保留 actual_ref_amt。
func (c *Client) V4ScanpayRefundQueryDetail(ctx context.Context, original ScanpayOrder) (*Response, error) {
	return c.queryDetail(ctx, original, true)
}

func (c *Client) queryDetail(ctx context.Context, original ScanpayOrder, refund bool) (*Response, error) {
	if err := original.Validate(); err != nil {
		return nil, err
	}
	var r *Response
	var err error
	if refund {
		r, err = c.V4ScanpayRefundQuery(ctx, gopay.BodyMap{"huifu_id": original.HuifuID, "org_req_date": original.ReqDate, "org_req_seq_id": original.ReqSeqID})
	} else {
		r, err = c.V4ScanpayQuery(ctx, gopay.BodyMap{"huifu_id": original.HuifuID, "req_date": original.ReqDate, "req_seq_id": original.ReqSeqID})
	}
	if err != nil {
		return nil, err
	}
	if r.Data["resp_code"] != "00000000" || !original.matches(r.Data, refund) {
		return nil, ErrIdentity
	}
	return r, nil
}

// CheckPayment 在 VerifyCallback 或 VerifyFormCallback 成功后按原订单核对支付通知。
func (n *AsyncNotify) CheckPayment(original ScanpayOrder) error {
	if err := original.Validate(); err != nil {
		return err
	}
	if n == nil || !successCode(n.Data["resp_code"]) || !original.matches(n.Data, false) ||
		n.Data["trans_type"] == "QUICK_PAY" || n.Data["trans_type"] == "QUICK_PAY_APPLY" || n.Data["sms_send_stat"] != nil ||
		n.Data["trans_stat"] != "S" && n.Data["trans_stat"] != "F" {
		return ErrIdentity
	}
	return nil
}

func (r ScanpayOrder) matches(data map[string]any, refund bool) bool {
	prefix, amount := "", "trans_amt"
	if refund {
		prefix, amount = "org_", "ord_amt"
	}
	if data["huifu_id"] != r.HuifuID || data[prefix+"req_seq_id"] != r.ReqSeqID || amountText(data[amount]) != r.Amount {
		return false
	}
	raw, present := data[prefix+"hf_seq_id"]
	transaction, ok := raw.(string)
	if present && (!ok || !tradeID(transaction, 128)) || r.HFSeqID != "" && transaction != r.HFSeqID {
		return false
	}
	// 退款表允许省略订单日期。此时要求已保存的全局退款流水相符，以免跨日同号。
	if date, ok := data[prefix+"req_date"]; ok {
		if date != r.ReqDate {
			return false
		}
	} else if !refund || r.HFSeqID == "" {
		return false
	}
	switch data["trans_stat"] {
	case "S":
		return transaction != ""
	case "I", "P", "F":
		return true
	}
	return false
}
