package huiju

import "fmt"

const maxGatewayBody = 1 << 20

// GatewayHTTPError reports transport status without exposing the response body.
type GatewayHTTPError struct {
	StatusCode int
}

func (e *GatewayHTTPError) Error() string {
	return fmt.Sprintf("汇聚网关HTTP错误: status=%d", e.StatusCode)
}
