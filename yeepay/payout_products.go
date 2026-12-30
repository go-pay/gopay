package yeepay

import (
	"context"
	"encoding/json"
	"errors"
)

// AccountPreparation calls a fixed prerequisite API for the configured merchant.
func (c *Client) AccountPreparation(operation string, params map[string]string) (json.RawMessage, error) {
	return c.AccountPreparationContext(context.Background(), operation, params)
}

func (c *Client) AccountPreparationContext(ctx context.Context, operation string, params map[string]string) (json.RawMessage, error) {
	if c == nil {
		return nil, errors.New("易宝客户端未初始化")
	}
	body := make(map[string]string, len(params)+1)
	for key, value := range params {
		body[key] = value
	}
	path, method := "", "POST"
	switch operation {
	case "accountBalance":
		path, method = accountBalancePath, "GET"
		body = map[string]string{"merchantNo": c.MerchantNo}
	case "accountBook":
		if !tokenID.MatchString(params["ypAccountBookNo"]) || len(params["ypAccountBookNo"]) > 32 {
			return nil, ErrInput
		}
		path, method = accountBookQueryPath, "GET"
		body = map[string]string{"merchantNo": c.MerchantNo, "parentMerchantNo": c.ParentMerchantNo, "ypAccountBookNo": params["ypAccountBookNo"]}
	case "allBalances":
		path, method = allBalancesPath, "GET"
		body = map[string]string{"merchantNo": c.MerchantNo}
	case "individualApply":
		path = "/rest/v1.0/account/individual/apply"
		body["merchantNo"] = c.MerchantNo
	case "individualProgress":
		if !tokenID.MatchString(params["requestNo"]) {
			return nil, ErrInput
		}
		path = "/rest/v1.0/account/individual/query-progress"
		body = map[string]string{"requestNo": params["requestNo"]}
	case "individualList":
		path = "/rest/v1.0/account/individual/query"
		body = map[string]string{"merchantNo": c.MerchantNo}
	case "dfdfBalance":
		return c.PostFormContext(ctx, "/rest/v1.0/balance/query_customer_amount", nil)
	default:
		return nil, errors.New("不支持的易宝前置操作")
	}
	if method == "GET" {
		return c.GetQueryContext(ctx, path, body)
	}
	return c.PostFormContext(ctx, path, body)
}

// CreateIndividualPayout pays a previously approved supplier/individual ID.
func (c *Client) CreateIndividualPayout(params map[string]string) (json.RawMessage, error) {
	return c.CreateIndividualPayoutContext(context.Background(), params)
}

func (c *Client) CreateIndividualPayoutContext(ctx context.Context, params map[string]string) (json.RawMessage, error) {
	if c == nil {
		return nil, errors.New("易宝客户端未初始化")
	}
	body := make(map[string]string, len(params)+2)
	for key, value := range params {
		body[key] = value
	}
	if !tokenID.MatchString(body["requestNo"]) || len(body["requestNo"]) > 32 || !validAmount(body["orderAmount"]) || body["supplierId"] == "" || body["receiverAccountNo"] == "" || body["merchantNo"] != "" || body["parentMerchantNo"] != "" {
		return nil, ErrInput
	}
	body["merchantNo"], body["parentMerchantNo"] = c.MerchantNo, c.ParentMerchantNo
	if body["parentMerchantNo"] == "" {
		body["parentMerchantNo"] = c.MerchantNo
	}
	data, err := c.PostFormContext(ctx, "/rest/v1.0/account/supplier/pay/order", body)
	return parsePayoutResponse(data, err)
}

// CreateDFDFPayout sends one explicitly selected WTJS/RJT order without retry.
func (c *Client) CreateDFDFPayout(params map[string]string) (json.RawMessage, error) {
	return c.CreateDFDFPayoutContext(context.Background(), params)
}

func (c *Client) CreateDFDFPayoutContext(ctx context.Context, params map[string]string) (json.RawMessage, error) {
	if !tokenID.MatchString(params["batchNo"]) || !tokenID.MatchString(params["orderId"]) || !validAmount(params["amount"]) || params["product"] == "" || params["accountNumber"] == "" || params["accountName"] == "" {
		return nil, ErrInput
	}
	return c.PostFormContext(ctx, "/rest/v1.0/balance/transfer_send", params)
}

// QueryDFDFPayout queries only the original batch, order and product.
func (c *Client) QueryDFDFPayout(batchNo, orderID, product string) (json.RawMessage, error) {
	return c.QueryDFDFPayoutContext(context.Background(), batchNo, orderID, product)
}

func (c *Client) QueryDFDFPayoutContext(ctx context.Context, batchNo, orderID, product string) (json.RawMessage, error) {
	if !tokenID.MatchString(batchNo) || !tokenID.MatchString(orderID) || product == "" {
		return nil, ErrInput
	}
	return c.PostFormContext(ctx, "/rest/v1.0/balance/transfer_query", map[string]string{
		"batchNo": batchNo, "orderId": orderID, "product": product, "pageNo": "1", "pageSize": "100",
	})
}
