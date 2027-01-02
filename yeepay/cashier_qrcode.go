package yeepay

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/go-pay/gopay/internal/paywire"
)

const (
	// CashierSiteBaseURL 是收银台站点。此处不使用 YOP 网关地址。
	CashierSiteBaseURL      = "https://cash.yeepay.com"
	cashierQRCodeAPIPath    = "/newpc/qrcode/pay/request"
	newpcRequestTokenPrefix = "/newpc/request/"
	cashierPCUserAgent      = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Safari/537.36"
)

var cashierErrorCode = regexp.MustCompile(`^[0-9]{1,8}$`)

// FetchCashierQRCodeURL 使用收银台页面协议换取主扫链接，链接仅用于调起。
func FetchCashierQRCodeURL(h *http.Client, baseURL, cashierURL, payType string) (string, error) {
	return FetchCashierQRCodeURLContext(context.Background(), h, baseURL, cashierURL, payType)
}

// FetchCashierQRCodeURLContext 仅接受同源入口，读取 302 的 Location 而不访问跳转页。
// 这是页面配套能力，非签名交易接口。两步共享一个最长三秒的期限。
func FetchCashierQRCodeURLContext(ctx context.Context, h *http.Client, baseURL, cashierURL, payType string) (string, error) {
	if ctx == nil || payType != "ALIPAY" && payType != "WECHAT" {
		return "", ErrInput
	}
	base, err := url.Parse(baseURL)
	if err != nil || !paywire.BaseURL(baseURL) || base.Path != "" && base.Path != "/" {
		return "", paywire.ErrEndpoint
	}
	loopback := net.ParseIP(base.Hostname()).IsLoopback()
	if !loopback && strings.TrimSuffix(baseURL, "/") != CashierSiteBaseURL {
		return "", paywire.ErrEndpoint
	}
	entry, err := url.Parse(cashierURL)
	if err != nil || !cashierOrigin(base, entry) || entry.Path != "/cashier/uc" {
		return "", paywire.ErrEndpoint
	}
	values, err := paywire.Form([]byte(entry.RawQuery))
	if err != nil || values.Get("token") == "" {
		return "", ErrInput
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	client := paywire.Client(h)
	client.Jar = nil
	token, err := exchangeCashierToken(ctx, client, entry)
	if err != nil {
		return "", err
	}
	base.Path = cashierQRCodeAPIPath
	base.RawQuery = url.Values{"token": {token}, "payType": {payType}}.Encode()
	req, err := cashierRequest(ctx, base)
	if err != nil {
		return "", securityError(ctx, paywire.ErrEndpoint)
	}
	status, _, body, err := paywire.Do(client, req, 64<<10)
	if err != nil {
		return "", err
	}
	if status != http.StatusOK {
		return "", &HTTPError{StatusCode: status}
	}
	return parseCashierQRCode(body, payType, loopback)
}

func cashierOrigin(base, target *url.URL) bool {
	return base.Scheme == target.Scheme && base.Host == target.Host && target.User == nil && target.Fragment == "" && target.RawPath == "" && target.Opaque == ""
}

func cashierRequest(ctx context.Context, u *url.URL) (*http.Request, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
}

func exchangeCashierToken(ctx context.Context, client *http.Client, entry *url.URL) (string, error) {
	req, err := cashierRequest(ctx, entry)
	if err != nil {
		return "", securityError(ctx, paywire.ErrEndpoint)
	}
	req.Header.Set("User-Agent", cashierPCUserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return "", securityError(ctx, paywire.ErrTransport)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusFound || len(resp.Header.Values("Location")) != 1 {
		return "", errors.New("收银台入口未跳转到主扫页面")
	}
	target, err := resp.Location()
	if err != nil || !cashierOrigin(entry, target) {
		return "", paywire.ErrEndpoint
	}
	token, ok := strings.CutPrefix(target.Path, newpcRequestTokenPrefix)
	if !ok || token == "" || len(token) > 2048 || strings.ContainsAny(token, "/\\ \t\n\r?#") || token == "." || token == ".." {
		return "", paywire.ErrMessage
	}
	return token, nil
}

func parseCashierQRCode(body []byte, payType string, loopback bool) (string, error) {
	var result struct {
		BizStatus string `json:"bizStatus"`
		ErrorCode any    `json:"errorcode"`
		Data      struct {
			QRCodeURL string `json:"qrCodeUrl"`
			PayType   string `json:"payType"`
		} `json:"data"`
	}
	if err := paywire.DecodeObject(body, 64<<10, &result); err != nil {
		return "", err
	}
	if result.BizStatus != "success" {
		code, _ := result.ErrorCode.(string)
		if n, ok := result.ErrorCode.(json.Number); ok {
			code = n.String()
		}
		if cashierErrorCode.MatchString(code) {
			return "", &BusinessError{Code: code}
		}
		return "", ErrGateway
	}
	if result.Data.PayType != "" && result.Data.PayType != payType {
		return "", ErrIdentity
	}
	qr := result.Data.QRCodeURL
	if strings.TrimSpace(qr) == "" {
		return "", errors.New("收银台未返回收款链接")
	}
	u, err := url.Parse(qr)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.Port() != "" {
		return "", paywire.ErrMessage
	}
	if u.Scheme == "https" && (loopback || payType == "ALIPAY" && u.Host == "qr.alipay.com") {
		return qr, nil
	}
	if payType == "WECHAT" && u.Scheme == "weixin" && u.Host == "wxpay" && u.Path == "/bizpayurl" && u.Query().Get("pr") != "" {
		return qr, nil
	}
	return "", paywire.ErrMessage
}
