package huiju

import (
	"bytes"
	"net/http"

	"github.com/go-pay/gopay/internal/paywire"
)

func (c *JoinClient) send(reqURL, contentType string, body []byte) ([]byte, error) {
	if c == nil {
		return nil, ErrInput
	}
	ctx := c.context()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, reqURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", contentType)
	if c == nil || c.apiKey == "" || c.MerchantNo == "" || !c.isProd && c.BaseURL == "" {
		return nil, ErrInput
	}
	if c.BaseURL != "" && !paywire.BaseURL(c.BaseURL) {
		return nil, paywire.ErrEndpoint
	}
	status, _, raw, err := paywire.Do(c.httpClient, request, maxGatewayBody)
	if err != nil {
		return nil, err
	}
	if status != 200 {
		return nil, &GatewayHTTPError{StatusCode: status}
	}
	return raw, nil
}
