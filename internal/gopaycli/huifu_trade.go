package gopaycli

import (
	"context"
	"net/http"

	"github.com/go-pay/gopay"
	"github.com/go-pay/gopay/huifu"
	"github.com/go-pay/gopay/internal/paywire"
)

type huifuTrade func(*huifu.Client, context.Context, gopay.BodyMap) (*huifu.Response, error)

// 版本与方法固定对应，不将外部路径透传给 Execute。
func prepareHuifuTrade(c *call) error {
	if err := c.huifuIdentity(); err != nil {
		return err
	}
	var path string
	var execute huifuTrade
	switch c.name {
	case "huifu v4-create":
		path, execute, c.scope = huifu.V4TradePaymentCreatePath, (*huifu.Client).V4TradePaymentCreate, "payment"
	case "huifu v4-query":
		path = huifu.V4ScanpayQueryPath
	case "huifu v4-refund":
		path, execute, c.scope = huifu.V4ScanpayRefundPath, (*huifu.Client).V4ScanpayRefund, "refund"
	case "huifu v4-refund-query":
		path = huifu.V4ScanpayRefundQueryPath
	case "huifu v2-close":
		path, execute, c.scope = huifu.ScanpayClosePath, (*huifu.Client).V2ScanpayClose, "close"
	case "huifu v2-close-query":
		path, execute = huifu.V2ScanpayCloseQueryPath, (*huifu.Client).V2ScanpayCloseQuery
	default:
		return invalid("unsupported Huifu trade")
	}
	a := c.args
	bm := gopay.BodyMap{}
	switch path {
	case huifu.V4ScanpayQueryPath, huifu.V4ScanpayRefundQueryPath:
		prefix := ""
		if path == huifu.V4ScanpayRefundQueryPath {
			prefix = "org_"
		}
		bm.Set("huifu_id", c.merchant).Set(prefix+"req_seq_id", a["request-no"]).Set(prefix+"req_date", a["request-date"])
		c.Reference, c.Amount = a["request-no"], a["amount"]
	default:
		if err := paywire.DecodeObject(c.body, requestLimit, &bm); err != nil {
			return invalid("expected a single Huifu trade object")
		}
		if bm["huifu_id"] != c.merchant || !date(bm.GetString("req_date")) {
			return invalid("merchant or request date mismatch")
		}
		if notify := bm.GetString("notify_url"); notify != "" && !httpsURL(notify) {
			return invalid("HTTPS notify_url required")
		}
		c.Reference = bm.GetString("req_seq_id")
		if path == huifu.V4TradePaymentCreatePath {
			c.Amount = bm.GetString("trans_amt")
		}
		if path == huifu.V4ScanpayRefundPath {
			c.Amount = bm.GetString("ord_amt")
		}
		if !matches(a["amount"], c.Amount) {
			return invalid("amount mismatch")
		}
		for _, k := range []string{"org_req_seq_id", "org_hf_seq_id", "org_party_order_id"} {
			if v := bm.GetString(k); v != "" && !validID(v, 128) {
				return invalid("invalid original transaction")
			}
		}
	}
	if !validID(c.Reference, 128) || a["transaction"] != "" && !validID(a["transaction"], 128) {
		return invalid("invalid transaction reference")
	}
	if path != huifu.ScanpayClosePath && path != huifu.V2ScanpayCloseQueryPath {
		if !validYuan(c.Amount) || len(c.Amount) > 14 {
			return invalid("payment or refund amount required in yuan")
		}
		c.Unit = "yuan"
	}
	if err := huifu.ValidateTradeRequest(path, bm); err != nil {
		return invalid("invalid Huifu trade fields, version or payment method")
	}
	c.execute = func(ctx context.Context, h *http.Client) (evidence, error) {
		cfg, err := c.huifuConfig(h)
		if err != nil {
			return evidence{}, err
		}
		client, err := huifu.NewClient(cfg)
		if err != nil {
			return evidence{}, err
		}
		var r *huifu.Response
		original := c.huifuOriginal()
		switch path {
		case huifu.V4ScanpayQueryPath:
			r, err = client.V4ScanpayQueryDetail(ctx, original)
		case huifu.V4ScanpayRefundQueryPath:
			r, err = client.V4ScanpayRefundQueryDetail(ctx, original)
		default:
			r, err = execute(client, ctx, bm)
		}
		if err != nil {
			return evidence{}, err
		}
		if path == huifu.V2ScanpayCloseQueryPath || path == huifu.ScanpayClosePath {
			// 关单查询只有在原支付定位键也相符时才可报告已关闭。
			for _, key := range []string{"org_req_seq_id", "org_hf_seq_id"} {
				if v, ok := bm[key]; ok && r.Data[key] != v {
					return evidence{}, invalid("missing original transaction")
				}
			}
		}
		return c.huifuEvidence(path, r.Data)
	}
	return nil
}
