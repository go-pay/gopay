package huifu

import (
	"context"
	"errors"

	"github.com/go-pay/gopay"
)

const (
	V4TradePaymentCreatePath = "/v4/trade/payment/create"
	V4ScanpayQueryPath       = "/v4/trade/payment/scanpay/query"
	V4ScanpayRefundPath      = "/v4/trade/payment/scanpay/refund"
	V4ScanpayRefundQueryPath = "/v4/trade/payment/scanpay/refundquery"
	V2ScanpayCloseQueryPath  = "/v2/trade/payment/scanpay/closequery"
)

// V4TradePaymentCreate 聚合支付下单。method_expand 可传当前渠道的 BodyMap 或 JSON 字符串。
func (c *Client) V4TradePaymentCreate(ctx context.Context, bm gopay.BodyMap) (*Response, error) {
	return c.trade(ctx, V4TradePaymentCreatePath, bm)
}

// V4ScanpayQuery 按支付请求号、汇付全局流水或服务订单号查询支付结果。
func (c *Client) V4ScanpayQuery(ctx context.Context, bm gopay.BodyMap) (*Response, error) {
	return c.trade(ctx, V4ScanpayQueryPath, bm)
}

// V4ScanpayRefund 申请原路退款。ord_amt 为本次退款金额，单位元。
func (c *Client) V4ScanpayRefund(ctx context.Context, bm gopay.BodyMap) (*Response, error) {
	return c.trade(ctx, V4ScanpayRefundPath, bm)
}

// V4ScanpayRefundQuery 按退款请求号、退款全局流水或终端订单号查询退款。
func (c *Client) V4ScanpayRefundQuery(ctx context.Context, bm gopay.BodyMap) (*Response, error) {
	return c.trade(ctx, V4ScanpayRefundQueryPath, bm)
}

// V2ScanpayClose 申请关闭尚未终结的扫码交易。
func (c *Client) V2ScanpayClose(ctx context.Context, bm gopay.BodyMap) (*Response, error) {
	return c.trade(ctx, ScanpayClosePath, bm)
}

// V2ScanpayCloseQuery 查询关单状态，org_trans_stat 表示原交易状态。
func (c *Client) V2ScanpayCloseQuery(ctx context.Context, bm gopay.BodyMap) (*Response, error) {
	return c.trade(ctx, V2ScanpayCloseQueryPath, bm)
}

// ValidateTradeRequest 对上述六个版本化接口执行与提交相同的参数校验，不签名、不联网。
func ValidateTradeRequest(path string, bm gopay.BodyMap) error {
	_, err := tradeRequest(path, bm)
	return err
}

func (c *Client) trade(ctx context.Context, path string, bm gopay.BodyMap) (*Response, error) {
	data, err := tradeRequest(path, bm)
	if err != nil {
		return nil, err
	}
	r, err := c.Execute(ctx, path, data)
	if err != nil {
		return nil, err
	}
	if err := checkTradeResponse(path, data, r); err != nil {
		return nil, err
	}
	return r, nil
}

// 受理码不证明到账。仅对已受理、已完成的请求核验各版本要求的回显，保留已验签的业务错误。
func checkTradeResponse(path string, request map[string]any, r *Response) error {
	code, _ := r.Data["resp_code"].(string)
	if code == "" {
		return errors.New("汇付交易响应缺少业务码")
	}
	if !successCode(code) && code != "00000100" {
		return nil
	}
	if r.Data["huifu_id"] != request["huifu_id"] {
		return &SignatureError{Message: "响应缺少交易商户"}
	}
	var need []string
	switch path {
	case V4TradePaymentCreatePath:
		need = []string{"req_seq_id", "req_date"}
	case V4ScanpayQueryPath:
		need = []string{"req_date", "trans_amt"}
		if request["req_seq_id"] != nil {
			need = append(need, "req_seq_id")
		}
		if request["hf_seq_id"] != nil {
			need = append(need, "hf_seq_id")
		}
	case V4ScanpayRefundQueryPath:
		need = []string{"ord_amt"}
		if request["org_req_seq_id"] != nil {
			need = append(need, "org_req_seq_id")
		}
		if request["org_hf_seq_id"] != nil {
			need = append(need, "org_hf_seq_id")
		}
	case ScanpayClosePath, V2ScanpayCloseQueryPath:
		need = []string{"req_date", "req_seq_id", "org_req_date", "trans_stat"}
	}
	for _, field := range []string{"trade_type", "out_ord_id", "mer_ord_id"} {
		if value, ok := r.Data[field]; ok && request[field] != nil {
			if text, ok := value.(string); !ok || text != request[field] {
				return &SignatureError{Message: "交易类型或定位键不匹配"}
			}
		}
	}
	for _, field := range need {
		v, ok := r.Data[field].(string)
		if !ok || v == "" {
			return &SignatureError{Message: "缺少交易响应字段 " + field}
		}
	}
	for _, field := range []string{"req_date", "org_req_date"} {
		if value, ok := r.Data[field]; ok && !validDate(value) {
			return &SignatureError{Message: "交易响应日期无效"}
		}
	}
	for _, field := range []string{"trans_amt", "ord_amt"} {
		if value, ok := r.Data[field]; ok && !tradeAmount(value) {
			return &SignatureError{Message: "交易响应金额无效"}
		}
	}
	for _, field := range []string{"trans_stat", "org_trans_stat"} {
		if state, ok := r.Data[field]; ok {
			switch state {
			case "P", "S", "F":
			case "I":
				if path != V4ScanpayQueryPath && path != V4ScanpayRefundQueryPath {
					return &SignatureError{Message: "未知交易状态"}
				}
			default:
				return &SignatureError{Message: "未知交易状态"}
			}
		}
	}
	return nil
}
