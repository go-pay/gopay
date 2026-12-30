package huifu

import (
	"context"
	"strings"

	"github.com/go-pay/gopay"
)

// SettlementAck 保留同步回执。TransStat 是受理接口的 trans_stat，不能作为到账证明。
type SettlementAck struct {
	RespCode  string
	HuifuID   string
	AcctID    string
	ReqDate   string
	ReqSeqID  string
	HFSeqID   string
	TransStat string
}

func (r SettlementOrder) submitFields(arrival, notify string) gopay.BodyMap {
	bm := gopay.BodyMap{"huifu_id": r.HuifuID, "req_date": r.ReqDate, "req_seq_id": r.ReqSeqID, "cash_amt": r.CashAmount, "into_acct_date_type": arrival}
	if notify != "" {
		bm.Set("notify_url", notify)
	}
	return bm
}

func (c *Client) submitSettlement(ctx context.Context, path string, fields gopay.BodyMap, original SettlementOrder) (*SettlementAck, error) {
	if c == nil || original.HuifuID != c.callbackMerchant() {
		return nil, ErrIdentity
	}
	response, err := c.Execute(ctx, path, fields)
	if err != nil {
		return nil, err
	}
	return original.acknowledgement(response.Data)
}

// VerifySettlementAcknowledgement 对独立发送后所得的 HTTP 200 原始应答验签并核对原申请信息。
func (c *Client) VerifySettlementAcknowledgement(raw []byte, original SettlementOrder) (*SettlementAck, error) {
	if err := original.Validate(); err != nil {
		return nil, err
	}
	if c == nil || c.callbackMerchant() != original.HuifuID {
		return nil, ErrIdentity
	}
	response, err := c.VerifyResponse(raw)
	if err != nil {
		return nil, err
	}
	return original.acknowledgement(response.Data)
}

func (v *Verifier) VerifySettlementAcknowledgement(raw []byte, original SettlementOrder) (*SettlementAck, error) {
	if v == nil {
		return nil, ErrIdentity
	}
	return v.client.VerifySettlementAcknowledgement(raw, original)
}

func (r SettlementOrder) acknowledgement(d map[string]any) (*SettlementAck, error) {
	for k := range d {
		if k != strings.ToLower(k) {
			return nil, ErrIdentity
		}
		switch k {
		case "trans_status", "sub_resp_code", "channel_status", "acct_status", "org_req_seq_id", "org_hf_seq_id", "re_exchange", "sms_send_stat", "ord_amt", "trans_amt":
			return nil, ErrIdentity
		}
	}
	status, _ := d["trans_stat"].(string)
	if d["resp_code"] != "00000000" || d["req_date"] != r.ReqDate || d["req_seq_id"] != r.ReqSeqID || !settlementStatus(status) {
		return nil, ErrIdentity
	}
	if id, present := d["huifu_id"]; present && id != r.HuifuID {
		return nil, ErrIdentity
	}
	if acct, present := d["acct_id"]; present && (!tradeID(acct, 32) || r.AcctID != "" && r.AcctID != acct) {
		return nil, ErrIdentity
	}
	if amount, present := d["cash_amt"]; present && amount != r.CashAmount {
		return nil, ErrIdentity
	}
	if name, present := d["trans_type"]; present && (r.Kind != SettlementEncashment || name != "ENCHASHMENT") {
		return nil, ErrIdentity
	}
	tx, _ := d["hf_seq_id"].(string)
	if _, present := d["hf_seq_id"]; present && !tradeID(tx, 128) {
		return nil, ErrIdentity
	}
	if r.HFSeqID != "" && r.HFSeqID != tx || tx == "" && (r.Kind == SettlementSurrogate || d["huifu_id"] != r.HuifuID) {
		return nil, ErrIdentity
	}
	ack := &SettlementAck{RespCode: "00000000", ReqDate: r.ReqDate, ReqSeqID: r.ReqSeqID, HFSeqID: tx, TransStat: status}
	ack.HuifuID, _ = d["huifu_id"].(string)
	ack.AcctID, _ = d["acct_id"].(string)
	return ack, nil
}
