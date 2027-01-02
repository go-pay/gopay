package huifu

import (
	"context"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/go-pay/gopay"
	"github.com/huifurepo/bspay-go-sdk/BsPaySdk"
)

const V2SettlementEncashmentPath = BsPaySdk.V2_TRADE_SETTLEMENT_ENCASHMENT

// EncashmentRequest 是商户向已绑定的取现卡发起的提现。TokenNo 只在报文构造时读取。
type EncashmentRequest struct {
	HuifuID            string
	ReqDate            string
	ReqSeqID           string
	CashAmount         string
	IntoAcctDateType   string
	TokenNo            string `json:"-"`
	AcctID             string
	EnchashmentChannel string
	FeeType            string
	NotifyURL          string
	Remark             string
}

func (r EncashmentRequest) Original() SettlementOrder {
	return SettlementOrder{Kind: SettlementEncashment, HuifuID: r.HuifuID, ReqDate: r.ReqDate, ReqSeqID: r.ReqSeqID, CashAmount: r.CashAmount, AcctID: r.AcctID}
}

func settlementText(s string, limit int) bool {
	return s != "" && utf8.ValidString(s) && utf8.RuneCountInString(s) <= limit && strings.TrimSpace(s) == s && !strings.ContainsFunc(s, unicode.IsControl)
}

func (r EncashmentRequest) Validate() error {
	if r.Original().Validate() != nil || !tradeID(r.TokenNo, 20) || r.NotifyURL != "" && !notifyURL(r.NotifyURL, 128) ||
		r.Remark != "" && !settlementText(r.Remark, 100) {
		return errSettlement
	}
	switch r.IntoAcctDateType {
	case "D0", "D1", "T1", "DM":
	default:
		return errSettlement
	}
	switch r.EnchashmentChannel {
	case "", "00":
		if r.FeeType != "" {
			return errSettlement
		}
	case "10":
		if r.FeeType != "" && r.FeeType != "1" && r.FeeType != "2" {
			return errSettlement
		}
	default:
		return errSettlement
	}
	return nil
}

func (r EncashmentRequest) fields() gopay.BodyMap {
	fields := r.Original().submitFields(r.IntoAcctDateType, r.NotifyURL)
	fields.Set("token_no", r.TokenNo)
	for k, v := range map[string]string{"acct_id": r.AcctID, "enchashment_channel": r.EnchashmentChannel, "fee_type": r.FeeType, "remark": r.Remark} {
		if v != "" {
			fields.Set(k, v)
		}
	}
	return fields
}

// BuildEncashmentRequest 构造取现签名请求，不发送。
func (c *Client) BuildEncashmentRequest(ctx context.Context, req EncashmentRequest) (*http.Request, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}
	if c == nil || c.callbackMerchant() != req.HuifuID {
		return nil, ErrIdentity
	}
	return c.BuildRequest(ctx, V2SettlementEncashmentPath, req.fields())
}

// V2SettlementEncashment 发起一笔取现。同步应答只确认受理，请按原指令查询交易结果。
func (c *Client) V2SettlementEncashment(ctx context.Context, req EncashmentRequest) (*SettlementAck, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}
	return c.submitSettlement(ctx, V2SettlementEncashmentPath, req.fields(), req.Original())
}
