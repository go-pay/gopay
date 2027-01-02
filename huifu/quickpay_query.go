package huifu

import (
	"context"

	"github.com/go-pay/gopay"
)

// CheckQuickpaySMS 仅核对已验签的短信异步通知，不判断交易扣款状态。
func (n *AsyncNotify) CheckQuickpaySMS(original QuickpayOrder) error {
	if original.Validate() != nil {
		return errQuickpayInput
	}
	if n == nil || !original.matches(n.Data) || n.Data["resp_code"] != "00000000" || n.Data["trans_type"] != "QUICK_PAY_APPLY" || !tradeID(n.Data["product_id"], 32) ||
		n.Data["huifu_id"] != original.HuifuID || n.Data["req_date"] != original.ReqDate || n.Data["req_seq_id"] != original.ReqSeqID ||
		n.Data["trans_amt"] != original.Amount || n.Data["trans_stat"] != nil || n.Data["sms_send_stat"] != "S" && n.Data["sms_send_stat"] != "F" {
		return ErrIdentity
	}
	return nil
}

// CheckQuickpay 核对已验签的快捷支付通知，排除短信通知、其他产品和不一致的账务状态。
// transaction 是已知的支付流水，与短信申请流水分开保存。
func (n *AsyncNotify) CheckQuickpay(original QuickpayOrder, transaction string) error {
	if original.Validate() != nil || transaction != "" && !tradeID(transaction, 128) {
		return errQuickpayInput
	}
	if n == nil || !original.matches(n.Data) || n.Data["resp_code"] != "00000000" || n.Data["trans_type"] != "QUICK_PAY" ||
		n.Data["huifu_id"] != original.HuifuID || n.Data["req_date"] != original.ReqDate || n.Data["req_seq_id"] != original.ReqSeqID ||
		n.Data["trans_amt"] != original.Amount || n.Data["order_type"] != original.OrderType || n.Data["sms_send_stat"] != nil ||
		n.Data["trans_stat"] != "S" && n.Data["trans_stat"] != "F" || transaction != "" && n.Data["hf_seq_id"] != transaction ||
		n.Data["trans_stat"] == "S" && (!tradeID(n.Data["hf_seq_id"], 128) || n.Data["acct_stat"] != nil && n.Data["acct_stat"] != "S") {
		return ErrIdentity
	}
	if v, ok := n.Data["notify_type"]; ok && v != "1" && v != "2" {
		return ErrIdentity
	}
	return nil
}

// QuickpayQuery 保存查单所需的原凭据，不需要加载卡号标识、验证码或用户号。
type QuickpayQuery struct {
	HuifuID   string
	ReqDate   string
	ReqSeqID  string
	HFSeqID   string
	Amount    string
	OrderType string
}

func (q QuickpayQuery) Validate() error {
	if !tradeID(q.HuifuID, 32) || !validDate(q.ReqDate) || !tradeID(q.ReqSeqID, 128) ||
		q.HFSeqID != "" && !tradeID(q.HFSeqID, 128) || !tradeAmount(q.Amount) ||
		q.OrderType != "P" && q.OrderType != "R" {
		return errQuickpayInput
	}
	return nil
}

// V2QuickpayQueryDetail 在本地核对支付或充值的金额和流水。
// 支付为 P，充值为 R。两个产品查询时都固定传 QUICK_PAY，返回时检查各自实际类型。
func (c *Client) V2QuickpayQueryDetail(ctx context.Context, order QuickpayQuery) (*Response, error) {
	if order.Validate() != nil {
		return nil, errQuickpayInput
	}
	data := gopay.BodyMap{"huifu_id": order.HuifuID, "org_req_date": order.ReqDate, "org_req_seq_id": order.ReqSeqID, "pay_type": "QUICK_PAY"}
	resp, err := c.Execute(ctx, OnlinePaymentQueryPath, data)
	if err != nil {
		return nil, err
	}
	expected := "QUICK_PAY"
	if order.OrderType == "R" {
		expected = "QUICK_RECHARGE"
	}
	d := resp.Data
	if d["resp_code"] != "00000000" || d["huifu_id"] != order.HuifuID || d["org_req_seq_id"] != order.ReqSeqID || d["org_req_date"] != order.ReqDate ||
		d["trans_amt"] != order.Amount || d["pay_type"] != expected || order.HFSeqID != "" && d["org_hf_seq_id"] != order.HFSeqID ||
		d["sms_send_stat"] != nil || d["ord_amt"] != nil {
		return nil, ErrIdentity
	}
	if id, ok := d["org_hf_seq_id"]; ok && !tradeID(id, 128) {
		return nil, ErrIdentity
	}
	switch d["trans_stat"] {
	case "P", "F":
	case "S":
		if !tradeID(d["org_hf_seq_id"], 128) {
			return nil, ErrIdentity
		}
	default:
		return nil, ErrIdentity
	}
	return resp, nil
}
