package huifu

import (
	"context"
	"errors"
	"strings"

	"github.com/go-pay/gopay"
	"github.com/huifurepo/bspay-go-sdk/BsPaySdk"
)

const (
	V2SettlementQueryPath = BsPaySdk.V2_TRADE_SETTLEMENT_QUERY
	SettlementEncashment  = "encashment"
	SettlementSurrogate   = "surrogate"
)

var errSettlement = errors.New("汇付出金参数无效")

// SettlementOrder 是原取现或代发记录。Kind 只用于本地产品路由，不会随查单发送。
// CashAmount 为原申请金额（元），HFSeqID 为已经核实的汇付全局流水。
type SettlementOrder struct {
	Kind       string
	HuifuID    string
	AcctID     string
	ReqDate    string
	ReqSeqID   string
	HFSeqID    string
	CashAmount string
}

func (r SettlementOrder) Validate() error {
	if r.Kind != SettlementEncashment && r.Kind != SettlementSurrogate || !tradeID(r.HuifuID, 32) ||
		!validDate(r.ReqDate) || !tradeID(r.ReqSeqID, 128) || !tradeAmount(r.CashAmount) ||
		r.HFSeqID != "" && !tradeID(r.HFSeqID, 128) || r.AcctID != "" && !tradeID(r.AcctID, 32) || r.Kind == SettlementSurrogate && r.AcctID != "" {
		return errSettlement
	}
	return nil
}

// SettlementResult 保留查询或通知中的实际字段。HuifuID 缺失时不补造，须有已核对的原平台流水。
// 查询和通知中的 trans_status 与下单时的 trans_stat 分开处理。
type SettlementResult struct {
	HuifuID       string
	ReqDate       string
	ReqSeqID      string
	HFSeqID       string
	CashAmount    string
	FeeAmount     string
	TransStatus   string
	AcctStatus    string
	ChannelStatus string
	MsgType       string
	ReExchange    string
	RespCode      string
}

// IsReversed 标识退汇。退汇时原出金交易仍可能显示成功。
func (r *SettlementResult) IsReversed() bool { return r != nil && r.ReExchange == "Y" }

// IsSuccess 只表示已核实出金成功，不将待处理、回账或退汇算作成功。
func (r *SettlementResult) IsSuccess() bool {
	return r != nil && r.RespCode == "00000000" && r.TransStatus == "S" && r.ReExchange == "" && r.HFSeqID != "" &&
		(r.AcctStatus == "" || r.AcctStatus == "S") && (r.ChannelStatus == "" || r.ChannelStatus == "S")
}

// V2SettlementQuery 按原请求日期和原商户请求流水查询出金。
// 原平台流水只在本地比较，避免违反两个查询定位键二选一的约束。
func (c *Client) V2SettlementQuery(ctx context.Context, original SettlementOrder) (*SettlementResult, error) {
	if err := original.Validate(); err != nil {
		return nil, err
	}
	if c == nil || c.callbackMerchant() != original.HuifuID {
		return nil, ErrIdentity
	}
	b := gopay.BodyMap{"huifu_id": original.HuifuID, "org_req_date": original.ReqDate, "org_req_seq_id": original.ReqSeqID}
	resp, err := c.Execute(ctx, V2SettlementQueryPath, b)
	if err != nil {
		return nil, err
	}
	return original.result(resp.Data, false)
}

// VerifySettlementNotify 校验独立出金接收地址的 JSON 正文。
func (c *Client) VerifySettlementNotify(raw []byte, original SettlementOrder) (*SettlementResult, error) {
	return c.settlementNotify(raw, original, false)
}

// VerifySettlementFormNotify 校验独立出金接收地址的原始表单正文。
func (c *Client) VerifySettlementFormNotify(raw []byte, original SettlementOrder) (*SettlementResult, error) {
	return c.settlementNotify(raw, original, true)
}

func (c *Client) settlementNotify(raw []byte, original SettlementOrder, form bool) (*SettlementResult, error) {
	if err := original.Validate(); err != nil {
		return nil, err
	}
	if c == nil || c.callbackMerchant() != original.HuifuID {
		return nil, ErrIdentity
	}
	n, err := c.signedCallback(raw, form)
	if err != nil {
		return nil, err
	}
	return original.result(n.Data, true)
}

func (r SettlementOrder) result(data map[string]any, notify bool) (*SettlementResult, error) {
	prefix, code := "org_", "resp_code"
	if notify {
		prefix, code = "", "sub_resp_code"
	}
	for key, v := range data {
		if strings.ToLower(key) != key {
			return nil, ErrIdentity
		}
		switch key {
		case "resp_code", "sub_resp_code", "req_date", "req_seq_id", "hf_seq_id", "org_req_date", "org_req_seq_id", "org_hf_seq_id",
			"trans_status", "acct_status", "channel_status", "re_exchange", "cash_amt", "fee_amt", "acct_id", "msg_type", "trans_type":
			if _, ok := v.(string); !ok {
				return nil, ErrIdentity
			}
		case "trans_stat", "ord_amt", "trans_amt", "sms_send_stat":
			return nil, ErrIdentity
		}
	}
	if data[code] != "00000000" || data[prefix+"req_date"] != r.ReqDate || data[prefix+"req_seq_id"] != r.ReqSeqID || data["cash_amt"] != r.CashAmount {
		return nil, ErrIdentity
	}
	if notify {
		if data["resp_code"] != nil || data["org_req_date"] != nil || data["org_req_seq_id"] != nil || data["org_hf_seq_id"] != nil || data["fee_amt"] == nil {
			return nil, ErrIdentity
		}
	} else if data["sub_resp_code"] != nil || data["req_date"] != nil || data["req_seq_id"] != nil || data["hf_seq_id"] != nil {
		return nil, ErrIdentity
	}
	if k, ok := data["trans_type"]; ok && (r.Kind != SettlementEncashment || k != "ENCHASHMENT") {
		return nil, ErrIdentity
	}
	if id, ok := data["acct_id"]; ok && (!tradeID(id, 32) || r.AcctID != "" && r.AcctID != id) {
		return nil, ErrIdentity
	}
	if id, ok := data["huifu_id"]; ok && id != r.HuifuID {
		return nil, ErrIdentity
	}
	tx := data[prefix+"hf_seq_id"]
	if r.HFSeqID != "" && tx != r.HFSeqID || tx != nil && !tradeID(tx, 128) {
		return nil, ErrIdentity
	}
	// 出金查询和代发通知均可能没有签名内商户号。此时不能仅凭自编的请求号跨商户绑定。
	if data["huifu_id"] != r.HuifuID && (r.HFSeqID == "" || tx != r.HFSeqID) {
		return nil, ErrIdentity
	}
	if fee, present := data["fee_amt"]; present {
		cents, ok := balanceCents(fee)
		if !ok || cents < 0 || len(fee.(string)) > 14 {
			return nil, ErrIdentity
		}
	}
	value := func(k string) string { s, _ := data[k].(string); return s }
	out := &SettlementResult{HuifuID: value("huifu_id"), ReqDate: value(prefix + "req_date"), ReqSeqID: value(prefix + "req_seq_id"), HFSeqID: value(prefix + "hf_seq_id"),
		CashAmount: value("cash_amt"), FeeAmount: value("fee_amt"), TransStatus: value("trans_status"), AcctStatus: value("acct_status"),
		ChannelStatus: value("channel_status"), MsgType: value("msg_type"), ReExchange: value("re_exchange"), RespCode: value(code)}
	if !settlementStatus(out.TransStatus) || out.MsgType != "" && out.MsgType != "01" && out.MsgType != "02" ||
		out.ChannelStatus != "" && !settlementStatus(out.ChannelStatus) || out.AcctStatus != "" && out.AcctStatus != "B" && !settlementStatus(out.AcctStatus) ||
		out.ReExchange != "" && out.ReExchange != "Y" || out.TransStatus == "S" && out.HFSeqID == "" {
		return nil, ErrIdentity
	}
	return out, nil
}

func settlementStatus(s string) bool { return s == "S" || s == "F" || s == "P" }
