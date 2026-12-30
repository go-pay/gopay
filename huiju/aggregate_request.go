package huiju

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/go-pay/gopay/internal/paywire"
)

func validH5Launch(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.User == nil && u.Hostname() != "" && !strings.ContainsAny(raw, "\\ \r\n\t")
}

// BuildAggregatePrepayRequest 生成 tradeRt 的已签名 POST，供独立网络服务使用。
// 不发送请求，不修改调用方 BodyMap。需要直接跳转的支付宝 H5 使用 AlipayH5Form。
func (c *JoinClient) BuildAggregatePrepayRequest(ctx context.Context, bm BodyMap) (*http.Request, error) {
	form, err := c.aggregatePrepayForm(bm)
	if err != nil {
		return nil, err
	}
	if form.Get("q9_TransactionModel") == "MODEL2" {
		return nil, ErrInput
	}
	return c.tradeRequest(ctx, "uniPay", form)
}

// VerifyAggregatePrepayResponse 仅用于独立发送后的 HTTP 200 原始响应。
// 对照原始下单参数核对商户、订单、币种、金额和产品，返回的调起信息不代表已付款。
func (c *JoinClient) VerifyAggregatePrepayResponse(ctx context.Context, raw []byte, original BodyMap) (OrderQueryEvidence, error) {
	form, err := c.aggregatePrepayForm(original)
	if err != nil {
		return nil, err
	}
	if form.Get("q9_TransactionModel") == "MODEL2" {
		return nil, ErrInput
	}
	v, err := c.verifyAggregate(ctx, "uniPay", raw, unionPrepayFields)
	if err != nil {
		return nil, err
	}
	return prepayResult(form, v)
}

// AggregateForm 是支付网关接收的 POST 表单。内容含商户签名，仅交给授权的发起页面。
type AggregateForm struct {
	GatewayURL string            `json:"gatewayUrl"`
	Params     map[string]string `json:"params"`
}

// ValidateAlipayH5Form 校验直接跳转所需的 ALIPAY_H5 和 MODEL2，不读取密钥或联网。
func ValidateAlipayH5Form(merchant string, bm BodyMap) error {
	_, err := (&JoinClient{MerchantNo: merchant}).alipayH5Form(bm)
	return err
}

func (c *JoinClient) alipayH5Form(bm BodyMap) (url.Values, error) {
	form, err := c.aggregatePrepayForm(bm)
	if err != nil {
		return nil, err
	}
	if form.Get("q1_FrpCode") != TradeType_Ali_H5 || form.Get("q9_TransactionModel") != "MODEL2" {
		return nil, ErrInput
	}
	return form, nil
}

// AlipayH5Form 签发直接跳转模式的表单。SDK 不提交表单，不打开浏览器，不解析跳转为支付成功。
func (c *JoinClient) AlipayH5Form(ctx context.Context, bm BodyMap) (*AggregateForm, error) {
	form, err := c.alipayH5Form(bm)
	if err != nil {
		return nil, err
	}
	req, err := c.tradeRequest(ctx, "uniPay", form)
	if err != nil {
		return nil, err
	}
	defer req.Body.Close()
	params := make(map[string]string, len(form))
	for k, v := range form {
		if len(v) != 1 {
			return nil, paywire.ErrMessage
		}
		params[k] = v[0]
	}
	return &AggregateForm{GatewayURL: req.URL.String(), Params: params}, nil
}
