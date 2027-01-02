package huiju

import "context"

type FastpayPayment struct {
	ProductType   string     `json:"product_type"`
	OrgReqTime    string     `json:"org_mch_req_time"`
	OrderDesc     string     `json:"order_desc"`
	BankCode      string     `json:"bank_code"`
	CallbackParam string     `json:"callback_param"`
	OrderNo       string     `json:"mch_order_no"`
	PlatformNo    string     `json:"jp_order_no"`
	BankNo        string     `json:"bank_trx_no"`
	TradeMerchant string     `json:"mch_no_trade"`
	Status        string     `json:"order_status"`
	Amount        FlexString `json:"order_amount"`
	PaidAt        string     `json:"pay_success_time"`
	ErrorCode     string     `json:"err_code"`
}

type FastpayRefund struct {
	RefundWay    string     `json:"refund_way"`
	ErrorCode    string     `json:"err_code"`
	RefundNo     string     `json:"refund_order_no"`
	Serial       string     `json:"refund_trx_no"`
	Amount       FlexString `json:"refund_amount"`
	Status       FlexString `json:"refund_status"`
	CompleteTime string     `json:"refund_complete_time"`
	FundsAccount string     `json:"funds_account"`
}

type FastpayAgreement struct {
	CreatedAt    string `json:"create_time"`
	FinishedAt   string `json:"finish_time"`
	BankCardType string `json:"bank_card_type"`
	BankCode     string `json:"bank_code"`
	OrderNo      string `json:"mch_order_no"`
	PlatformNo   string `json:"jp_order_no"`
	Operation    string `json:"op_type"`
	Status       string `json:"status"`
	SignNo       string `json:"sign_no,omitempty"`
}

func (c *FastpayClient) verifiedNotice(ctx context.Context, raw []byte, field string, dst any) error {
	r, err := c.verified(ctx, raw)
	if err != nil {
		return err
	}
	if r.RespCode != "" || r.Method != "" || r.BizCode != "JS000000" || r.Data[field] == nil {
		return ErrIdentity
	}
	return decodeFastpayData(r, field, dst)
}

// VerifyPaymentNotify authenticates a direct or agreement payment notification.
// The reporting merchant must match the original instruction, including blank.
func (c *FastpayClient) VerifyPaymentNotify(ctx context.Context, raw []byte, tradeMerchant string) (*FastpayPayment, error) {
	var p FastpayPayment
	if err := c.verifiedNotice(ctx, raw, "order_status", &p); err != nil {
		return nil, err
	}
	if p.ProductType != "" || p.TradeMerchant != tradeMerchant || !p.valid(false) {
		return nil, ErrIdentity
	}
	return &p, nil
}

func (c *FastpayClient) VerifyRefundNotify(ctx context.Context, raw []byte) (*FastpayRefund, error) {
	var r FastpayRefund
	if err := c.verifiedNotice(ctx, raw, "refund_status", &r); err != nil {
		return nil, err
	}
	if !r.valid(false) || len(r.RefundNo) > 30 || r.CompleteTime == "" || !validFastpayText(r.RefundWay, 0, true) {
		return nil, ErrIdentity
	}
	return &r, nil
}

func (c *FastpayClient) VerifyAgreementNotify(ctx context.Context, raw []byte) (*FastpayAgreement, error) {
	var r FastpayAgreement
	if err := c.verifiedNotice(ctx, raw, "status", &r); err != nil {
		return nil, err
	}
	if !r.valid(false) {
		return nil, ErrIdentity
	}
	return &r, nil
}
