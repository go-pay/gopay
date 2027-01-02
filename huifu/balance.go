package huifu

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/go-pay/gopay"
	"github.com/go-pay/gopay/internal/paywire"
	"github.com/huifurepo/bspay-go-sdk/BsPaySdk"
)

const (
	V2AccountBalanceQueryPath = BsPaySdk.V2_TRADE_ACCTPAYMENT_BALANCE_QUERY
	V2DMAmountQueryPath       = BsPaySdk.V2_TRADE_SETTLEMENT_ENCHASHMENT_DMAMT_QUERY
)

var errBalance = errors.New("汇付余额查询参数无效")

type BalanceRequest struct {
	HuifuID  string
	ReqDate  string
	ReqSeqID string
	AcctDate string
}

// Validate 只校验商户、请求日期、可选的查询流水和账务日期，日期格式为 yyyyMMdd。
func (r BalanceRequest) Validate() error {
	if !tradeID(r.HuifuID, 32) || !validDate(r.ReqDate) ||
		r.ReqSeqID != "" && !tradeID(r.ReqSeqID, 128) || r.AcctDate != "" && (!validDate(r.AcctDate) || r.AcctDate > r.ReqDate) {
		return errBalance
	}
	return nil
}

// BalanceAmounts 为一组同一时点的账户、可用和冻结金额，单位元。
type BalanceAmounts struct {
	Balance   string
	Available string
	Frozen    string
}

// AccountBalance 按平台原顺序返回一个汇付子账户。ControlBalance 已包含在冻结金额中。
type AccountBalance struct {
	HuifuID        string
	AcctID         string
	AcctType       string
	AcctStat       string
	Current        *BalanceAmounts
	Last           *BalanceAmounts
	ControlBalance string
}

type BalanceResponse struct {
	ReqDate  string
	ReqSeqID string
	AcctDate string
	Accounts []AccountBalance
}

type DMAmount struct {
	HuifuID string
	AcctID  string
	Amount  string
}

// V2AccountBalanceQuery 查询子账户余额。签名中的 acctInfo_list 是 JSON 字符串，逐行核对商户号。
func (c *Client) V2AccountBalanceQuery(ctx context.Context, r BalanceRequest) (*BalanceResponse, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	bm := gopay.BodyMap{"huifu_id": r.HuifuID, "req_date": r.ReqDate}
	if r.ReqSeqID != "" {
		bm.Set("req_seq_id", r.ReqSeqID)
	}
	if r.AcctDate != "" {
		bm.Set("acct_date", r.AcctDate)
	}
	resp, err := c.Execute(ctx, V2AccountBalanceQueryPath, bm)
	if err != nil {
		return nil, err
	}
	d := resp.Data
	if d["resp_code"] != "00000000" || d["req_date"] != r.ReqDate || r.ReqSeqID != "" && d["req_seq_id"] != r.ReqSeqID ||
		d["huifu_id"] != nil && d["huifu_id"] != r.HuifuID {
		return nil, ErrIdentity
	}
	out := &BalanceResponse{ReqDate: r.ReqDate}
	if id, ok := d["req_seq_id"]; ok {
		if !tradeID(id, 128) {
			return nil, ErrIdentity
		}
		out.ReqSeqID = id.(string)
	}
	if date, ok := d["acct_date"]; ok {
		want := r.AcctDate
		if want == "" {
			want = r.ReqDate
		}
		if date != want {
			return nil, ErrIdentity
		}
		out.AcctDate = want
	}
	raw, ok := d["acctInfo_list"].(string)
	if !ok {
		return nil, ErrIdentity
	}
	rows, err := balanceRows(raw, r.HuifuID)
	if err != nil {
		return nil, err
	}
	out.Accounts = rows
	return out, nil
}

func balanceRows(raw, merchant string) ([]AccountBalance, error) {
	var list []map[string]any
	if err := paywire.DecodeArray([]byte(raw), MaxResponseBody, &list); err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, ErrIdentity
	}
	seen := make(map[string]bool, len(list))
	out := make([]AccountBalance, 0, len(list))
	for _, row := range list {
		for k := range row {
			if strings.ToLower(k) != k {
				return nil, ErrIdentity
			}
		}
		if row["huifu_id"] != merchant || !tradeID(row["acct_id"], 9) {
			return nil, ErrIdentity
		}
		id := row["acct_id"].(string)
		if seen[id] {
			return nil, ErrIdentity
		}
		seen[id] = true
		switch row["acct_type"] {
		case "01", "02", "03", "04", "05", "09":
		default:
			return nil, ErrIdentity
		}
		item := AccountBalance{HuifuID: merchant, AcctID: id, AcctType: row["acct_type"].(string)}
		if status, ok := row["acct_stat"]; ok {
			switch status {
			case "N", "C", "F", "D":
				item.AcctStat = status.(string)
			default:
				return nil, ErrIdentity
			}
		}
		var err error
		item.Current, err = balanceGroup(row, "")
		if err != nil {
			return nil, err
		}
		item.Last, err = balanceGroup(row, "last_")
		if err != nil || item.Current == nil && item.Last == nil {
			return nil, ErrIdentity
		}
		if value, ok := row["control_bal"]; ok {
			control, valid := balanceCents(value)
			if !valid || control < 0 || item.Current == nil {
				return nil, ErrIdentity
			}
			frozen, _ := balanceCents(item.Current.Frozen)
			if control > frozen {
				return nil, ErrIdentity
			}
			item.ControlBalance = value.(string)
		}
		out = append(out, item)
	}
	return out, nil
}

func balanceGroup(row map[string]any, prefix string) (*BalanceAmounts, error) {
	total, t := row[prefix+"balance_amt"]
	available, a := row[prefix+"avl_bal"]
	frozen, f := row[prefix+"frz_bal"]
	if !t && !a && !f {
		return nil, nil
	}
	amount, ok1 := balanceCents(total)
	usable, ok2 := balanceCents(available)
	held, ok3 := balanceCents(frozen)
	if !ok1 || !ok2 || !ok3 || held < 0 || amount != usable+held {
		return nil, ErrIdentity
	}
	return &BalanceAmounts{Balance: total.(string), Available: available.(string), Frozen: frozen.(string)}, nil
}

// 汇付字段为最长 16 个字符的两位小数元字符串。按整数分比较，不把金额转换为浮点数。
func balanceCents(value any) (int64, bool) {
	s, ok := value.(string)
	if !ok || len(s) < 4 || len(s) > 16 {
		return 0, false
	}
	unsigned := strings.TrimPrefix(s, "-")
	if amountText(unsigned) != unsigned || unsigned == "" {
		return 0, false
	}
	n, err := strconv.ParseInt(strings.Replace(s, ".", "", 1), 10, 64)
	return n, err == nil
}

// V2DMAmountQuery 查询基本户或现金户的 DM 取现剩余额度。acctID 为空时查默认基本户。
func (c *Client) V2DMAmountQuery(ctx context.Context, huifuID, acctID string) (*DMAmount, error) {
	if !tradeID(huifuID, 32) || acctID != "" && !tradeID(acctID, 32) {
		return nil, errBalance
	}
	bm := gopay.BodyMap{"huifu_id": huifuID}
	if acctID != "" {
		bm.Set("acct_id", acctID)
	}
	r, err := c.Execute(ctx, V2DMAmountQueryPath, bm)
	if err != nil {
		return nil, err
	}
	amount, ok := balanceCents(r.Data["dm_amt"])
	if r.Data["resp_code"] != "00000000" || r.Data["huifu_id"] != huifuID || !ok || amount < 0 ||
		acctID != "" && r.Data["acct_id"] != acctID {
		return nil, ErrIdentity
	}
	if v, present := r.Data["acct_id"]; present && !tradeID(v, 32) {
		return nil, ErrIdentity
	}
	return &DMAmount{HuifuID: huifuID, AcctID: r.DataString("acct_id"), Amount: r.DataString("dm_amt")}, nil
}
