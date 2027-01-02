package huiju

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strings"
)

// 汇聚支付人脸核身接口 V1.0.2 §4.1–4.2.
const (
	MethodFaceApply    = "faceId.apply"
	MethodFaceQuery    = "faceId.query"
	MethodFaceCallback = "faceId.apply.callback"
	FaceRequiredCode   = "JS100043"
)

var faceIDNumber = regexp.MustCompile(`^[0-9]{17}[0-9Xx]$`)
var faceOrderNumber = regexp.MustCompile(`^[0-9A-Za-z_]{1,50}$`)

type FaceApplyRequest struct {
	OrderNo     string
	Name        string `json:"-"`
	IDNo        string `json:"-"`
	ReturnURL   string
	CallbackURL string
	Source      string // app, browser or xcx. Omit to use the provider's browser default.
}

// An application yields a launch URL. Its transaction number alone is insufficient for payment.
type FaceApplication struct {
	OrderNo   string `json:"mch_order_no"`
	FaceTrxNo string `json:"face_trx_no"`
	FaceURL   string `json:"face_url"`
}

type FaceResult struct {
	OrderNo     string `json:"mch_order_no"`
	FaceTrxNo   string `json:"face_trx_no"`
	Status      string `json:"status"`
	UsedStatus  string `json:"used_status"`
	UsedBizType string `json:"used_biz_type"`
	ErrCode     string `json:"err_code"`
}

// Usable reports whether a signed query or callback permits a new use of this verification.
func (r FaceResult) Usable() bool {
	return r.Status == "100" && r.UsedStatus == "0" && validFastpayText(r.FaceTrxNo, 50, true) && r.UsedBizType == "" && (r.ErrCode == "" || r.ErrCode == "0")
}

func validFaceURL(raw string, isReturn bool) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" || strings.ContainsAny(raw, "#\\ \t\r\n") {
		return false
	}
	return !isReturn || (u.RawQuery == "" && !u.ForceQuery)
}

// ValidateFaceApply 按人脸核身 V1.0.2 离线校验申请参数，不保存实名资料。
func ValidateFaceApply(req FaceApplyRequest) error {
	if !faceOrderNumber.MatchString(req.OrderNo) || !validFastpayText(req.Name, 30, true) || !faceIDNumber.MatchString(req.IDNo) {
		return errors.New("汇聚核身申请单号或实名资料不完整")
	}
	if !validFaceURL(req.ReturnURL, true) || len(req.ReturnURL) > 256 ||
		(req.CallbackURL != "" && (!validFaceURL(req.CallbackURL, false) || len(req.CallbackURL) > 256)) {
		return errors.New("汇聚核身回跳或通知地址不符合接口格式")
	}
	switch req.Source {
	case "", "app", "browser", "xcx":
	default:
		return errors.New("汇聚核身来源无效")
	}
	return nil
}

func (c *FastpayClient) FaceApply(ctx context.Context, req FaceApplyRequest) (*FaceApplication, error) {
	if err := ValidateFaceApply(req); err != nil {
		return nil, err
	}
	data := map[string]any{"mch_order_no": req.OrderNo, "return_url": req.ReturnURL}
	putIf(data, "from", req.Source)
	putIf(data, "callback_url", req.CallbackURL)
	r, err := c.protected(ctx, "/user", MethodFaceApply, "1.0", data, map[string]string{"name": req.Name, "id_no": req.IDNo})
	if err != nil {
		return nil, err
	}
	if err := faceResponseOK(r, MethodFaceApply); err != nil {
		return nil, err
	}
	var app FaceApplication
	if json.Unmarshal([]byte(r.DataRaw), &app) != nil || app.OrderNo != req.OrderNo || !validFastpayText(app.FaceTrxNo, 32, false) || !validFaceURL(app.FaceURL, false) {
		return nil, errors.New("汇聚核身申请响应与原单不符或缺少启动地址")
	}
	return &app, nil
}

func (c *FastpayClient) FaceQuery(ctx context.Context, orderNo string) (*FaceResult, error) {
	if !faceOrderNumber.MatchString(orderNo) {
		return nil, errors.New("汇聚核身查询缺少原申请单号")
	}
	r, err := c.DoRequestContext(ctx, "/user", MethodFaceQuery, "1.0", map[string]any{"mch_order_no": orderNo}, "")
	if err != nil {
		return nil, err
	}
	if err := faceResponseOK(r, MethodFaceQuery); err != nil {
		return nil, err
	}
	result, err := parseFaceResult(r, false)
	if err != nil {
		return nil, err
	}
	if result.OrderNo != orderNo {
		return nil, errors.New("汇聚核身查询响应与原单不符")
	}
	return result, nil
}

func faceResponseOK(r *FastpayResp, method string) error {
	if !r.AcceptOK() || r.BizCode != "JS000000" || (r.Method != "" && r.Method != method) {
		return errors.New("汇聚核身请求未确认")
	}
	return nil
}

// VerifyFaceCallback authenticates the platform, merchant and callback type.
// The application must associate the result with its original user and operation.
func (c *FastpayClient) VerifyFaceCallback(body []byte) (*FaceResult, error) {
	return c.verifyFaceCallback(c.context(), body)
}

func (c *FastpayClient) verifyFaceCallback(ctx context.Context, body []byte) (*FaceResult, error) {
	r, err := c.verified(ctx, body)
	if err != nil {
		return nil, err
	}
	if r.RespCode != "" || r.Method != MethodFaceCallback || r.BizCode != "JS000000" {
		return nil, errors.New("汇聚核身通知类型或业务状态不符")
	}
	return parseFaceResult(r, true)
}

// FaceQueryDetail 同时绑定原申请单号和商户已保存的核身流水。
func (c *FastpayClient) FaceQueryDetail(ctx context.Context, orderNo, faceTrxNo string) (*FaceResult, error) {
	if !validFastpayText(faceTrxNo, 50, true) {
		return nil, ErrInput
	}
	result, err := c.FaceQuery(ctx, orderNo)
	if err != nil {
		return nil, err
	}
	if result.FaceTrxNo != faceTrxNo {
		return nil, ErrIdentity
	}
	return result, nil
}

// VerifyFaceCallbackDetail 校验异步回调。浏览器回跳参数不属于此接口。
func (c *FastpayClient) VerifyFaceCallbackDetail(ctx context.Context, raw []byte, orderNo, faceTrxNo string) (*FaceResult, error) {
	if !faceOrderNumber.MatchString(orderNo) || !validFastpayText(faceTrxNo, 50, true) {
		return nil, ErrInput
	}
	result, err := c.verifyFaceCallback(ctx, raw)
	if err != nil {
		return nil, err
	}
	if result.OrderNo != orderNo || result.FaceTrxNo != faceTrxNo {
		return nil, ErrIdentity
	}
	return result, nil
}

func parseFaceResult(r *FastpayResp, notify bool) (*FaceResult, error) {
	var result FaceResult
	if json.Unmarshal([]byte(r.DataRaw), &result) != nil || !faceOrderNumber.MatchString(result.OrderNo) ||
		!validFastpayText(result.FaceTrxNo, 50, true) || !validFastpayText(result.ErrCode, 8, false) || (result.UsedStatus != "0" && result.UsedStatus != "1") {
		return nil, errors.New("汇聚核身结果字段不完整")
	}
	if result.UsedBizType != "" && result.UsedBizType != "FASTPAY_SIGN" && result.UsedBizType != "FASTPAY_PAY" {
		return nil, ErrIdentity
	}
	if result.Status == "100" && result.ErrCode != "" && result.ErrCode != "0" {
		return nil, ErrIdentity
	}
	switch result.Status {
	case "100", "101", "102":
		return &result, nil
	case "107", "108":
		if !notify {
			return &result, nil
		}
	}
	return nil, errors.New("汇聚核身认证状态不符合当前接口")
}
