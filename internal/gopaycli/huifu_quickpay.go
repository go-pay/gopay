package gopaycli

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"net/http"

	"github.com/go-pay/gopay"
	"github.com/go-pay/gopay/huifu"
	"github.com/go-pay/gopay/internal/paywire"
)

func prepareHuifuQuickpay(c *call) error {
	if err := c.huifuIdentity(); err != nil {
		return err
	}
	a := c.args
	q, err := c.quickpayQuery(a["request-date"], a["request-no"], a["transaction"])
	if err != nil {
		return err
	}
	switch c.name {
	case "huifu quickpay-sms":
		return c.quickpaySMS(q)
	case "huifu quickpay-query":
		return c.quickpayLookup(q)
	case "huifu quickpay-confirm":
		fields, err := c.textFields("sms_code")
		if err != nil {
			return err
		}
		return c.quickpayConfirm(q, fields["sms_code"])
	case "huifu quickpay-notify", "huifu quickpay-sms-notify":
		return c.quickpayNotify(q)
	}
	return invalid("unsupported quickpay operation")
}

// 通用入口先按实际路径确定动作，再复用专用操作的金额、回执、提交登记和状态核对。
func (c *call) prepareRoutedQuickpay(path string, fields map[string]string) error {
	if fields["huifu_id"] != c.merchant {
		return invalid("quickpay merchant mismatch")
	}
	if path == huifu.QuickpayPayPath {
		q, err := c.quickpayQuery(fields["req_date"], fields["req_seq_id"], "")
		if err != nil {
			return err
		}
		return c.quickpayConfirm(q, fields["sms_code"])
	}
	q, err := c.quickpayQuery(fields["org_req_date"], fields["org_req_seq_id"], fields["org_hf_seq_id"])
	if err != nil {
		return err
	}
	return c.quickpayLookup(q)
}

func (c *call) quickpayQuery(date, seq, tx string) (huifu.QuickpayQuery, error) {
	c.Amount, c.Unit, c.Reference, c.OrderType = c.args["amount"], "yuan", seq, c.args["order-type"]
	if c.OrderType == "" {
		c.OrderType = "P"
	}
	q := huifu.QuickpayQuery{HuifuID: c.merchant, ReqDate: date, ReqSeqID: seq, HFSeqID: tx, Amount: c.Amount, OrderType: c.OrderType}
	if !validID(seq, 128) || tx != "" && !validID(tx, 128) || q.Validate() != nil {
		return q, invalid("invalid quickpay original date, reference, amount or type")
	}
	return q, nil
}

func (c *call) huifuClient(h *http.Client) (*huifu.Client, error) {
	cfg, err := c.huifuConfig(h)
	if err != nil {
		return nil, err
	}
	return huifu.NewClient(cfg)
}

func (c *call) quickpaySMS(q huifu.QuickpayQuery) error {
	if c.args["receipt-file"] == "" || !httpsURL(c.args["notify-url"]) {
		return invalid("SMS receipt destination and notification URL required")
	}
	var fields gopay.BodyMap
	if paywire.DecodeObject(c.body, requestLimit, &fields) != nil {
		return invalid("invalid quickpay request file")
	}
	for k, v := range map[string]string{
		"req_date": q.ReqDate, "req_seq_id": q.ReqSeqID, "huifu_id": q.HuifuID, "order_type": q.OrderType,
		"trans_amt": q.Amount, "notify_url": c.args["notify-url"],
	} {
		if _, used := fields[k]; used {
			return invalid("quickpay request file includes a reserved field")
		}
		fields[k] = v
	}
	original, err := huifu.ValidateQuickpaySmsSend(fields)
	if err != nil {
		return err
	}
	c.scope, c.recordReceipt = "quickpay-sms", true
	c.execute = func(ctx context.Context, h *http.Client) (evidence, error) {
		client, err := c.huifuClient(h)
		if err != nil {
			return evidence{}, err
		}
		r, err := client.V3QuickpaySmsSend(ctx, fields)
		if err != nil {
			return evidence{}, err
		}
		ev := evidence{Status: r.DataString("sms_send_stat"), ReturnCode: r.DataString("resp_code"), Transaction: r.DataString("hf_seq_id")}
		if ev.Status == "F" {
			ev.Outcome = "failed"
			return ev, nil
		}
		if _, err := client.VerifyQuickpaySMS(r.Raw, original); err != nil {
			return evidence{}, err
		}
		ev.Outcome = "accepted"
		ev.receipt = map[string]string{"path": huifu.QuickpaySmsSendPath, "environment": c.Environment, "sys_id": c.args["sys-id"], "product_id": c.Product,
			"huifu_id": original.HuifuID, "req_date": original.ReqDate, "req_seq_id": original.ReqSeqID, "trans_amt": original.Amount, "order_type": original.OrderType,
			"user_huifu_id": original.UserHuifuID, "card_bind_id": original.CardBindID, "response_base64": base64.StdEncoding.EncodeToString(r.Raw)}
		return ev, nil
	}
	return nil
}

func (c *call) quickpayProof(q huifu.QuickpayQuery) (huifu.QuickpayOrder, []byte, error) {
	var order huifu.QuickpayOrder
	receipt := call{body: c.attachments["sms-file"]}
	fields, err := receipt.textFields("path environment sys_id product_id huifu_id req_date req_seq_id trans_amt order_type user_huifu_id card_bind_id response_base64 plan_digest")
	digest, e := hex.DecodeString(fields["plan_digest"])
	if err != nil || e != nil || len(digest) != 32 || fields["path"] != huifu.QuickpaySmsSendPath ||
		fields["sys_id"] != c.args["sys-id"] || fields["product_id"] != c.Product || fields["environment"] != c.Environment ||
		fields["huifu_id"] != c.merchant || fields["req_date"] != q.ReqDate || fields["req_seq_id"] != q.ReqSeqID ||
		fields["trans_amt"] != q.Amount || fields["order_type"] != q.OrderType {
		return order, nil, invalid("provide the matching quickpay SMS receipt")
	}
	order = huifu.QuickpayOrder{HuifuID: q.HuifuID, ReqDate: q.ReqDate, ReqSeqID: q.ReqSeqID, Amount: q.Amount, OrderType: q.OrderType,
		UserHuifuID: fields["user_huifu_id"], CardBindID: fields["card_bind_id"]}
	wire, err := base64.StdEncoding.Strict().DecodeString(fields["response_base64"])
	if err != nil || order.Validate() != nil || paywire.Object(wire, huifu.MaxResponseBody) != nil {
		return order, nil, invalid("invalid quickpay receipt")
	}
	if c.kind == submit {
		c.requireReceipt = &receiptCheck{source: reference{"quickpay-sms", c.Reference}, plan: fields["plan_digest"], digest: hash(receipt.body)}
	}
	return order, wire, nil
}

func (c *call) quickpayConfirm(q huifu.QuickpayQuery, code string) error {
	original, raw, err := c.quickpayProof(q)
	if err != nil {
		return err
	}
	notify := c.args["notify-url"]
	if err := huifu.ValidateQuickpayConfirm(original, code, notify); err != nil {
		return err
	}
	c.scope = "quickpay-confirm"
	c.execute = func(ctx context.Context, h *http.Client) (evidence, error) {
		client, err := c.huifuClient(h)
		if err != nil {
			return evidence{}, err
		}
		v, err := client.V3QuickpayPay(ctx, original, raw, code, notify)
		if err != nil {
			return evidence{}, err
		}
		ev := evidence{Status: v.DataString("trans_stat"), ReturnCode: v.DataString("resp_code"), Transaction: v.DataString("hf_seq_id")}
		if ev.Status == "P" {
			ev.Outcome = "accepted"
		} else if ev.Status == "F" {
			ev.Outcome = "failed"
		}
		return ev, nil
	}
	return nil
}

func (c *call) quickpayLookup(q huifu.QuickpayQuery) error {
	c.execute = func(ctx context.Context, h *http.Client) (evidence, error) {
		client, err := c.huifuClient(h)
		if err != nil {
			return evidence{}, err
		}
		r, err := client.V2QuickpayQueryDetail(ctx, q)
		if err != nil {
			return evidence{}, err
		}
		return c.huifuEvidence(huifu.OnlinePaymentQueryPath, r.Data)
	}
	return nil
}

func (c *call) quickpayNotify(q huifu.QuickpayQuery) error {
	if len(c.body) == 0 || c.args["format"] != "" && c.args["format"] != "json" && c.args["format"] != "form" {
		return invalid("expected a JSON or form notification")
	}
	original, wire, err := c.quickpayProof(q)
	if err != nil {
		return err
	}
	c.execute = func(ctx context.Context, h *http.Client) (evidence, error) {
		cfg, err := c.huifuConfig(h)
		if err != nil {
			return evidence{}, err
		}
		v, err := huifu.NewVerifier(cfg)
		if err != nil {
			return evidence{}, err
		}
		proof, err := v.VerifyQuickpaySMS(wire, original)
		if err != nil {
			return evidence{}, err
		}
		verifyNotice := v.VerifyCallback
		if c.args["format"] == "form" {
			verifyNotice = v.VerifyFormCallback
		}
		n, err := verifyNotice(c.body)
		if err != nil {
			return evidence{}, err
		}
		if c.name == "huifu quickpay-sms-notify" {
			tx := n.DataString("hf_seq_id")
			if n.CheckQuickpaySMS(original) != nil || !matches(q.HFSeqID, tx) || !matches(proof.DataString("hf_seq_id"), tx) {
				return evidence{}, huifu.ErrIdentity
			}
			ev := evidence{Outcome: "observed", Status: n.DataString("sms_send_stat"), Transaction: tx, ReturnCode: n.DataString("resp_code")}
			if ev.Status == "F" {
				ev.Outcome = "failed"
			}
			return ev, nil
		}
		if err := n.CheckQuickpay(original, q.HFSeqID); err != nil {
			return evidence{}, err
		}
		return c.huifuEvidence("", n.Data)
	}
	return nil
}
