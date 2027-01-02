package shouxinyi

import (
	"encoding/json"
	"testing"
)

// 编译期核对查单与退款请求的公开接口。
var (
	_ Request = (*QueryOrder)(nil)
	_ Request = (*RefundOrder)(nil)
)

func TestQueryOrder_SatisfiesRequest(t *testing.T) {
	q := &QueryOrder{MerchantId: "M1", RequestId: "REQ123", PartnerId: "P1"}

	if got := q.ReqID(); got != "REQ123" {
		t.Fatalf("ReqID()=%q, want REQ123", got)
	}

	q.SetHmac("SIGN_RESULT")
	if q.Hmac != "SIGN_RESULT" {
		t.Fatalf("SetHmac 未生效, Hmac=%q", q.Hmac)
	}

	// 查询报文字段须与首信易文档一致(merchantId/requestId/partnerId/hmac)
	b, err := json.Marshal(q)
	if err != nil {
		t.Fatalf("marshal err: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("unmarshal err: %v", err)
	}
	for _, k := range []string{"merchantId", "requestId", "partnerId", "hmac"} {
		if _, ok := m[k]; !ok {
			t.Fatalf("查询报文缺字段 %q: %s", k, string(b))
		}
	}
}
