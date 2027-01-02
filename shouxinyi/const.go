package shouxinyi

const (
	// 基础URL
	BaseUrl = "https://apis.5upay.com"

	// API端点
	Pay         = "/onlinePay/order"       // 统一收单接口
	Refund      = "/onlinePay/refund"      // 退款
	Query       = "/onlinePay/query"       // 查询订单
	RefundQuery = "/onlinePay/refundQuery" // 退款查询
	CancelOrder = "/onlinePay/cancelOrder" // 取消订单

	// HTTP头部
	ContentType = "application/vnd.5upay-v3.0+json"

	// 其他常量
	AesKeyLength = 16 // AES密钥长度
)
