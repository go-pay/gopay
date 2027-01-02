package huifu

import "strings"

// 同步应答和通知可能缺少可选字段。若有回显则必须与原记录严格一致。
func (r QuickpayOrder) matches(data map[string]any) bool {
	for _, key := range []string{"req_date", "req_seq_id", "huifu_id", "user_huifu_id", "card_bind_id", "trans_amt", "trans_type", "order_type", "hf_seq_id", "trans_stat", "sms_send_stat", "notify_type", "acct_stat", "resp_code"} {
		if v, ok := data[key]; ok {
			s, valid := v.(string)
			if !valid || s == "" || strings.TrimSpace(s) != s {
				return false
			}
		}
	}
	for name, want := range map[string]string{
		"req_date": r.ReqDate, "req_seq_id": r.ReqSeqID, "huifu_id": r.HuifuID, "user_huifu_id": r.UserHuifuID,
		"card_bind_id": r.CardBindID, "trans_amt": r.Amount, "order_type": r.OrderType,
	} {
		if got, ok := data[name]; ok && got != want {
			return false
		}
	}
	if tx, ok := data["hf_seq_id"]; ok && !tradeID(tx, 128) {
		return false
	}
	return data["org_req_seq_id"] == nil && data["ord_amt"] == nil && data["cash_amt"] == nil && data["trans_status"] == nil
}

func (r QuickpayOrder) checkSMS(data map[string]any, forPayment bool) error {
	if !r.matches(data) || data["huifu_id"] != r.HuifuID || data["req_seq_id"] != r.ReqSeqID || data["req_date"] != r.ReqDate ||
		data["card_bind_id"] != r.CardBindID || data["trans_stat"] != nil || data["trans_type"] != nil && data["trans_type"] != "QUICK_PAY_APPLY" {
		return ErrIdentity
	}
	if data["resp_code"] != "00000000" && data["resp_code"] != "00000100" {
		return ErrIdentity
	}
	if data["sms_send_stat"] != "P" && data["sms_send_stat"] != "F" {
		return ErrIdentity
	}
	if forPayment && (data["sms_send_stat"] != "P" || data["trans_amt"] != r.Amount || data["user_huifu_id"] != r.UserHuifuID || data["trans_type"] != "QUICK_PAY_APPLY") {
		return ErrIdentity
	}
	return nil
}

func (r QuickpayOrder) checkConfirmation(data map[string]any) error {
	if !r.matches(data) || data["req_seq_id"] != r.ReqSeqID || data["req_date"] != r.ReqDate || data["trans_amt"] != r.Amount ||
		data["trans_type"] != "QUICK_PAY" || data["sms_send_stat"] != nil || data["resp_code"] != "00000100" && data["resp_code"] != "00000000" ||
		data["trans_stat"] != "P" && data["trans_stat"] != "F" {
		return ErrIdentity
	}
	// 官方确认示例未列 huifu_id，但提供 user_huifu_id。缺少商户回显时必须核对已保存的用户号。
	if data["huifu_id"] == nil && data["user_huifu_id"] != r.UserHuifuID {
		return ErrIdentity
	}
	return nil
}
