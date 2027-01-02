package yeepay

import (
	"net/url"
	"strings"
	"testing"
)

func TestNotificationStatusByProduct(t *testing.T) {
	m, p := testKeys(t)
	c := signedYOPFixture(t, m, p, "{}")
	wire := func(data string) []byte {
		return []byte(url.Values{"customerIdentification": {"app_demo"}, "response": {notice(t, &m.PublicKey, p, data, "")}}.Encode())
	}
	const pay = `{"merchantNo":"M","parentMerchantNo":"P","orderId":"O","uniqueOrderNo":"Y","orderAmount":"1.00","payAmount":"1.01","realPayAmount":"0.99","status":"SUCCESS"}`
	const refund = `{"merchantNo":"M","parentMerchantNo":"P","orderId":"O","uniqueOrderNo":"Y","refundRequestId":"R","uniqueRefundNo":"YR","refundAmount":"0.10","status":"SUCCESS"}`
	for _, s := range []string{"SUCCESS", "FAIL", "TIME_OUT", "FAILED", "CANCEL", "CLOSE", "SUSPEND", "PROCESSING", "UNKNOWN", ""} {
		paymentOK := s == "SUCCESS" || s == "FAIL" || s == "TIME_OUT"
		refundOK := s == "SUCCESS" || s == "FAILED" || s == "CANCEL"
		got, err := c.VerifyPaymentNotify(t.Context(), wire(strings.Replace(pay, "SUCCESS", s, 1)))
		if (err == nil) != paymentOK || (got != nil) != paymentOK {
			t.Error("unexpected payment state", s)
		}
		ret, err := c.VerifyRefundNotify(t.Context(), wire(strings.Replace(refund, "SUCCESS", s, 1)))
		if (err == nil) != refundOK || (ret != nil) != refundOK {
			t.Error("unexpected refund state", s)
		}
	}
	for _, tc := range [][2]string{
		{"uniqueOrderNo", "UniqueOrderNo"}, {"orderId", "OrderId"}, {"payAmount", "PayAmount"}, {"orderAmount", "ORDERAMOUNT"},
		{"0.99", "1e1"}, {"0.99", "-1.00"}, {`"O"`, `"A B"`}, {`"Y"`, `"` + strings.Repeat("Y", 33) + `"`},
		{"{", `{"refundAmount":"0.01",`}, {"{", `{"refundRequestId":null,`},
	} {
		if r, err := c.VerifyPaymentNotify(t.Context(), wire(strings.Replace(pay, tc[0], tc[1], 1))); err == nil || r != nil {
			t.Error("accepted ambiguous payment field", tc[0])
		}
	}
	for _, tc := range [][2]string{
		{"uniqueRefundNo", "UniqueRefundNo"}, {"refundAmount", "RefundAmount"}, {`"YR"`, `"` + strings.Repeat("Z", 33) + `"`},
		{"{", `{"cashRefundFee":"-0.01",`}, {"{", `{"realRefundAmount":1e2,`}, {"{", `{"returnMerchantFee":"0.001",`},
	} {
		if r, err := c.VerifyRefundNotify(t.Context(), wire(strings.Replace(refund, tc[0], tc[1], 1))); err == nil || r != nil {
			t.Error("accepted ambiguous refund field", tc[0])
		}
	}
}
