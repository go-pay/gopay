package huifu

import (
	"context"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

var errOnlineRefund = errors.New("汇付线上退款参数无效")

// OnlineOrder 保存一笔线上支付或退款的原始凭据。金额单位元，保留两位小数。
// 支付凭据与退款凭据分别保存，查询退款时使用退款申请的日期、请求号和金额。
type OnlineOrder struct {
	HuifuID  string
	ReqDate  string
	ReqSeqID string
	HFSeqID  string
	Amount   string
}

func (o OnlineOrder) Validate() error {
	if !tradeID(o.HuifuID, 32) || !validDate(o.ReqDate) || !tradeID(o.ReqSeqID, 128) ||
		o.HFSeqID != "" && !tradeID(o.HFSeqID, 128) || !tradeAmount(o.Amount) {
		return errOnlineRefund
	}
	return nil
}

// ValidateOnlinePaymentRefund 校验普通线上交易退款指令。
// 原支付定位键放在 ExtendInfos，至少传一个。银行大额转账另有账户信息要求。
func ValidateOnlinePaymentRefund(req OnlinePaymentRefundRequest) error {
	if !tradeID(req.HuifuId, 32) || !validDate(req.ReqDate) || !tradeID(req.ReqSeqId, 128) || !tradeAmount(req.OrdAmt) {
		return errOnlineRefund
	}
	fields, err := requestMap(req)
	if err != nil || fields["org_req_seq_id"] == nil && fields["org_hf_seq_id"] == nil || fields["org_req_seq_id"] == req.ReqSeqId {
		return errOnlineRefund
	}
	if date := quickpayString(fields, "org_req_date"); date > req.ReqDate || date == "" && fields["org_hf_seq_id"] == nil {
		return errOnlineRefund
	}
	if !onlineDevice(req.TerminalDeviceData, req.RiskCheckData) {
		return errOnlineRefund
	}
	for key, v := range req.ExtendInfos {
		value, ok := v.(string)
		if !ok || value == "" || !utf8.ValidString(value) || strings.TrimSpace(value) != value || strings.ContainsFunc(value, unicode.IsControl) {
			return errOnlineRefund
		}
		switch key {
		case "org_req_seq_id", "org_hf_seq_id", "org_req_date":
		case "notify_url":
			if !notifyURL(value, 512) {
				return errOnlineRefund
			}
		case "remark":
			if utf8.RuneCountInString(value) > 84 {
				return errOnlineRefund
			}
		case "acct_split_bunch", "combinedpay_data":
			if _, _, err := tradeJSON(key, value); err != nil {
				return errOnlineRefund
			}
		case "loan_flag":
			if value != "Y" && value != "N" {
				return errOnlineRefund
			}
		case "loan_undertaker":
			if !tradeID(value, 32) {
				return errOnlineRefund
			}
		case "loan_acct_type":
			if value != "01" && value != "05" {
				return errOnlineRefund
			}
		default:
			return errOnlineRefund
		}
	}
	return nil
}

// OnlinePaymentRefund 只提交一次普通线上交易退款，不使用扫码接口，不自动重发。
// 返回的同步回执不能单独证明最终到账。
func (c *Client) OnlinePaymentRefund(ctx context.Context, req OnlinePaymentRefundRequest) (*Response, error) {
	if err := ValidateOnlinePaymentRefund(req); err != nil {
		return nil, err
	}
	r, err := c.Execute(ctx, OnlinePaymentRefundPath, req)
	if err != nil {
		return nil, err
	}
	if r.Data["huifu_id"] != req.HuifuId || r.Data["req_date"] != req.ReqDate || r.Data["req_seq_id"] != req.ReqSeqId {
		return nil, ErrIdentity
	}
	return r, nil
}

// OnlinePaymentRefundQuery 使用退款日期与一项退款定位键。按原支付号查询请使用 OnlinePaymentQuery。
func (c *Client) OnlinePaymentRefundQuery(ctx context.Context, req OnlinePaymentRefundQueryRequest) (*Response, error) {
	if !tradeID(req.HuifuId, 32) || !validDate(req.OrgReqDate) || len(req.ExtendInfos) != 1 ||
		!tradeID(req.ExtendInfos["org_req_seq_id"], 128) && !tradeID(req.ExtendInfos["org_hf_seq_id"], 128) {
		return nil, errOnlineRefund
	}
	return c.Execute(ctx, OnlinePaymentRefundQueryPath, req)
}

// V2OnlinePaymentRefundQueryDetail 只向网关发送商户、原退款日期和退款请求号。
// 必须与本地原退款金额、已知全局流水一致。交易状态 S 成功，P 处理中，F 失败。
func (c *Client) V2OnlinePaymentRefundQueryDetail(ctx context.Context, refund OnlineOrder) (*Response, error) {
	if err := refund.Validate(); err != nil {
		return nil, err
	}
	r, err := c.OnlinePaymentRefundQuery(ctx, OnlinePaymentRefundQueryRequest{HuifuId: refund.HuifuID, OrgReqDate: refund.ReqDate,
		ExtendInfos: map[string]any{"org_req_seq_id": refund.ReqSeqID}})
	if err != nil {
		return nil, err
	}
	if r.Data["resp_code"] != "00000000" || !refund.matchesRefund(r.Data, "org_") {
		return nil, ErrIdentity
	}
	return r, nil
}

func (o OnlineOrder) matchesRefund(data map[string]any, prefix string) bool {
	if data["huifu_id"] != o.HuifuID || data[prefix+"req_seq_id"] != o.ReqSeqID || data[prefix+"req_date"] != o.ReqDate ||
		data["ord_amt"] != o.Amount || data["sms_send_stat"] != nil || data["trans_amt"] != nil ||
		data["trans_type"] != nil && data["trans_type"] != "TRANS_REFUND" ||
		data["currency"] != nil && data["currency"] != "CNY" || data["actual_ref_amt"] != nil && data["actual_ref_amt"] != o.Amount {
		return false
	}
	tx, exists := data[prefix+"hf_seq_id"]
	if exists && !tradeID(tx, 128) || o.HFSeqID != "" && tx != o.HFSeqID {
		return false
	}
	switch data["trans_stat"] {
	case "S":
		return exists
	case "P", "F":
		return true
	}
	return false
}

// ValidateRefund 核对本次退款与原支付的商户、日期及金额上限。已退和在途金额仍须由接入方核对。
func (payment OnlineOrder) ValidateRefund(refund OnlineOrder) error {
	// Validate 限定正整数部分无前导零且小数恰好两位，先比长度再比字典序，不经过浮点数。
	if payment.Validate() != nil || refund.Validate() != nil || payment.HuifuID != refund.HuifuID || payment.ReqDate > refund.ReqDate ||
		payment.ReqSeqID == refund.ReqSeqID || len(refund.Amount) > len(payment.Amount) || len(refund.Amount) == len(payment.Amount) && refund.Amount > payment.Amount {
		return errOnlineRefund
	}
	return nil
}

// CheckOnlineRefund 在 VerifyCallback 或 VerifyFormCallback 成功后分别核对原支付与退款通知。
// 总退款金额 total_ref_amt 可能包含其他退款，不能替代本笔 ord_amt。
func (n *AsyncNotify) CheckOnlineRefund(payment, refund OnlineOrder) error {
	if err := payment.ValidateRefund(refund); err != nil {
		return err
	}
	if n == nil || n.Data["trans_type"] != "TRANS_REFUND" || n.Data["resp_code"] != "00000000" ||
		!refund.matchesRefund(n.Data, "") || n.Data["trans_stat"] == "P" || !tradeID(n.Data["hf_seq_id"], 128) ||
		n.Data["org_req_seq_id"] != payment.ReqSeqID || n.Data["org_req_date"] != payment.ReqDate || n.Data["org_ord_amt"] != payment.Amount {
		return ErrIdentity
	}
	if tx, ok := n.Data["org_hf_seq_id"]; ok && (!tradeID(tx, 128) || payment.HFSeqID != "" && tx != payment.HFSeqID) {
		return ErrIdentity
	}
	return nil
}
