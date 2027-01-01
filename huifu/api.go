package huifu

import "context"

func (c *Client) JSPay(ctx context.Context, req JSPayRequest) (*Response, error) {
	return c.Execute(ctx, JSPayPath, req)
}

func (c *Client) ScanpayQuery(ctx context.Context, req ScanpayQueryRequest) (*Response, error) {
	return c.Execute(ctx, ScanpayQueryPath, req)
}

func (c *Client) ScanpayRefund(ctx context.Context, req ScanpayRefundRequest) (*Response, error) {
	return c.Execute(ctx, ScanpayRefundPath, req)
}

func (c *Client) ScanpayRefundQuery(ctx context.Context, req ScanpayRefundQueryRequest) (*Response, error) {
	return c.Execute(ctx, ScanpayRefundQueryPath, req)
}

func (c *Client) ScanpayClose(ctx context.Context, req ScanpayCloseRequest) (*Response, error) {
	return c.Execute(ctx, ScanpayClosePath, req)
}

func (c *Client) OnlinePaymentQuery(ctx context.Context, req OnlinePaymentQueryRequest) (*Response, error) {
	return c.Execute(ctx, OnlinePaymentQueryPath, req)
}

func (c *Client) QuickpayFrontpay(ctx context.Context, req QuickpayFrontpayRequest) (*Response, error) {
	if err := ValidateQuickpayFrontpay(req); err != nil {
		return nil, err
	}
	return c.Execute(ctx, QuickpayFrontpayPath, req)
}

func (c *Client) QuickpaySmsSend(ctx context.Context, req QuickpaySmsSendRequest) (*Response, error) {
	return c.Execute(ctx, QuickpaySmsSendPath, req)
}

func (c *Client) QuickpayPay(ctx context.Context, req QuickpayPayRequest) (*Response, error) {
	return c.Execute(ctx, QuickpayPayPath, req)
}

func (c *Client) IndividualBasicData(ctx context.Context, req IndividualBasicDataRequest) (*Response, error) {
	return c.Execute(ctx, IndividualBasicDataPath, req)
}

// BusiOpen 调用汇付用户业务开通接口。huifu_id 为用户号，upper_huifu_id 为上级商户号。
func (c *Client) BusiOpen(ctx context.Context, req BusiOpenRequest) (*Response, error) {
	return c.Execute(ctx, BusiOpenPath, req)
}
