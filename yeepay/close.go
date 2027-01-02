package yeepay

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/go-pay/gopay/internal/paywire"
)

// ValidateTradeClose 核对交易关单的两个可选定位键。任一非空值都不能超过 32 位。
func ValidateTradeClose(orderID, uniqueOrderNo string) error {
	if orderID == "" && uniqueOrderNo == "" || orderID != "" && (!orderIDPattern.MatchString(orderID) || len(orderID) > 32) ||
		uniqueOrderNo != "" && (!tokenID.MatchString(uniqueOrderNo) || len(uniqueOrderNo) > 32) {
		return ErrInput
	}
	return nil
}

// ValidateAggregateClose 聚合关单选用一个 64 位以内的请求号或易宝收款订单号。
func ValidateAggregateClose(orderID, uniqueOrderNo string) error {
	if (orderID == "") == (uniqueOrderNo == "") || orderID != "" && !orderIDPattern.MatchString(orderID) ||
		uniqueOrderNo != "" && (!tokenID.MatchString(uniqueOrderNo) || len(uniqueOrderNo) > 64) {
		return ErrInput
	}
	return nil
}

// CloseTrade 关闭未支付交易。长商户单号请改用已核对过的易宝收款订单号，不要截断。
func (c *Client) CloseTrade(ctx context.Context, orderID, uniqueOrderNo string) (json.RawMessage, error) {
	return c.closeOrder(ctx, tradeClosePath, orderID, uniqueOrderNo, false)
}

// CloseCombinedTrade 关闭合单主单，发送发起方商编，不上送 merchantNo。
func (c *Client) CloseCombinedTrade(ctx context.Context, orderID, uniqueOrderNo string) (json.RawMessage, error) {
	return c.closeOrder(ctx, tradeClosePath, orderID, uniqueOrderNo, true)
}

// CloseAggregate 用原商户收款请求号关闭聚合订单。
func (c *Client) CloseAggregate(ctx context.Context, orderID string) (json.RawMessage, error) {
	return c.closeOrder(ctx, aggregateClosePath, orderID, "", false)
}

// CloseAggregateByUniqueOrderNo 用已核对的易宝收款订单号关闭聚合订单。
func (c *Client) CloseAggregateByUniqueOrderNo(ctx context.Context, uniqueOrderNo string) (json.RawMessage, error) {
	return c.closeOrder(ctx, aggregateClosePath, "", uniqueOrderNo, false)
}

func (c *Client) closeOrder(ctx context.Context, path, orderID, uniqueOrderNo string, combined bool) (json.RawMessage, error) {
	if c == nil {
		return nil, ErrConfig
	}
	validate := ValidateTradeClose
	if path == aggregateClosePath {
		validate = ValidateAggregateClose
	}
	if err := validate(orderID, uniqueOrderNo); err != nil {
		return nil, err
	}
	if len(c.ParentMerchantNo) > 11 || !combined && len(c.MerchantNo) > 11 {
		return nil, ErrInput
	}
	params := map[string]string{"orderId": orderID, "uniqueOrderNo": uniqueOrderNo, "parentMerchantNo": c.ParentMerchantNo}
	if !combined {
		params["merchantNo"] = c.MerchantNo
	}
	return c.PostFormContext(ctx, path, params)
}

// 关单的应答表未将订单号列为必返。若回传则必须按其原类型和当前请求核对。
// 只有 code 的应答不能替代已绑定原单的订单状态查询。
func checkCloseResult(raw json.RawMessage) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return paywire.ErrMessage
	}
	for key, value := range fields {
		for _, name := range []string{"code", "merchantNo", "parentMerchantNo", "orderId", "uniqueOrderNo"} {
			if !strings.EqualFold(key, name) {
				continue
			}
			var text string
			if key != name || json.Unmarshal(value, &text) != nil || text == "" {
				return ErrIdentity
			}
			switch key {
			case "orderId":
				if !orderIDPattern.MatchString(text) {
					return ErrIdentity
				}
			case "uniqueOrderNo":
				if !tokenID.MatchString(text) || len(text) > 64 {
					return ErrIdentity
				}
			}
		}
	}
	return nil
}
