package yeepay

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// fastClient 快速失败客户端(测试不等待真实 3s 超时)。
var fastClient = &http.Client{Timeout: 2 * time.Second}

// cashierTestServer 模拟收银台两步协议:/cashier/uc 入口(PC UA 才 302 到 newpc) + 主扫二维码接口。
// 2026-09-06 实测锚定:下单返回 /cashier/uc?token=<原始token>;PC UA GET 入口 → 302 →
// /newpc/request/<newpc token>;主扫接口只认 newpc token,拿原始 token 调报 3100016。
func cashierTestServer(t *testing.T, qrcodeJSON string) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/cashier/uc", func(w http.ResponseWriter, r *http.Request) {
		// PC UA 判定是协议的一部分:移动 UA 下真实收银台直接渲染 H5 页(未签约即 3100022),不跳转。
		if !strings.Contains(r.UserAgent(), "Mozilla/5.0 (Windows NT") {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("<html><body>支付失败 商户未开通此支付方式(3100022)</body></html>"))
			return
		}
		http.Redirect(w, r, "/newpc/request/newpc-tok-123", http.StatusFound)
	})
	mux.HandleFunc(cashierQRCodeAPIPath, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("token") != "newpc-tok-123" {
			_, _ = w.Write([]byte(`{"errorcode":"3100016","errormsg":"业务参数有误","bizStatus":"failed","data":null}`))
			return
		}
		_, _ = w.Write([]byte(qrcodeJSON))
	})
	return httptest.NewServer(mux)
}

// TestFetchCashierQRCodeURL_Success 完整两步:入口换 token(带 PC UA) → 主扫接口拿 qrCodeUrl。
// 同时锚定:原始 uc token 不被主扫接口接受(3100016)、PC UA 缺失则入口不跳转。
func TestFetchCashierQRCodeURL_Success(t *testing.T) {
	srv := cashierTestServer(t, `{
  "token" : "newpc-tok-123",
  "errorcode" : null,
  "errormsg" : null,
  "bizStatus" : "success",
  "data" : { "qrCodeUrl" : "https://qr.fixture.invalid/test-token", "payType" : "ALIPAY" }
}`)
	defer srv.Close()

	qr, err := FetchCashierQRCodeURL(fastClient, srv.URL,
		srv.URL+"/cashier/uc?token=raw-uc-token&merchantNo=FIXTURE_MERCHANT", "ALIPAY")
	if err != nil {
		t.Fatalf("应成功: %v", err)
	}
	if qr != "https://qr.fixture.invalid/test-token" {
		t.Fatalf("qrCodeUrl 不符: %q", qr)
	}
}

// TestFetchCashierQRCodeURL_Failures 失败路径:未跳转/原始token直调/业务失败/空payType/空码/HTTP500/网络错。
func TestFetchCashierQRCodeURL_Failures(t *testing.T) {
	t.Run("入口未跳转(无newpc路径)", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`<html>支付失败 3100022</html>`)) // 200 直渲染,不 302
		}))
		defer srv.Close()
		if _, err := FetchCashierQRCodeURL(fastClient, srv.URL, srv.URL+"/cashier/uc?token=x", "ALIPAY"); err == nil || !strings.Contains(err.Error(), "未跳转") {
			t.Fatalf("未跳转应报错: %v", err)
		}
	})
	t.Run("主扫接口业务失败带错误码", func(t *testing.T) {
		srv := cashierTestServer(t, `{"bizStatus":"fail","errorcode":"3100022","errormsg":"商户未开通此支付方式","data":{}}`)
		defer srv.Close()
		if _, err := FetchCashierQRCodeURL(fastClient, srv.URL, srv.URL+"/cashier/uc?token=x", "ALIPAY"); err == nil || !strings.Contains(err.Error(), "3100022") {
			t.Fatalf("业务失败应带错误码: %v", err)
		}
	})
	t.Run("payType为空", func(t *testing.T) {
		if _, err := FetchCashierQRCodeURL(fastClient, "https://fixture.invalid", "https://cashier.fixture.invalid/cashier/uc?token=x", ""); err == nil {
			t.Fatalf("空 payType 应报错")
		}
	})
	t.Run("未返回收款链接", func(t *testing.T) {
		srv := cashierTestServer(t, `{"bizStatus":"success","data":{"qrCodeUrl":"  "}}`)
		defer srv.Close()
		if _, err := FetchCashierQRCodeURL(fastClient, srv.URL, srv.URL+"/cashier/uc?token=x", "WECHAT"); err == nil || !strings.Contains(err.Error(), "未返回") {
			t.Fatalf("空码应报错: %v", err)
		}
	})
	t.Run("异常响应不泄露原文", func(t *testing.T) {
		srv := cashierTestServer(t, `{SENSITIVE_RAW_BODY`)
		defer srv.Close()
		_, err := FetchCashierQRCodeURL(fastClient, srv.URL, srv.URL+"/cashier/uc?token=x", "ALIPAY")
		if err == nil || strings.Contains(err.Error(), "SENSITIVE_RAW_BODY") {
			t.Fatalf("错误泄露原响应: %v", err)
		}
	})
	t.Run("主扫接口HTTP500", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/newpc/qrcode") {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			http.Redirect(w, r, "/newpc/request/newpc-tok-123", http.StatusFound)
		}))
		defer srv.Close()
		if _, err := FetchCashierQRCodeURL(fastClient, srv.URL, srv.URL+"/cashier/uc?token=x", "ALIPAY"); err == nil {
			t.Fatalf("HTTP 500 应报错")
		}
	})
	t.Run("网络错误", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
		srv.Close() // 立即关闭制造连接失败
		if _, err := FetchCashierQRCodeURL(fastClient, srv.URL, srv.URL+"/cashier/uc?token=x", "ALIPAY"); err == nil {
			t.Fatalf("连接失败应报错")
		}
	})
}

func TestCashierCancellationBetweenSteps(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	calls := 0
	client := &http.Client{Transport: yeepayRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		cancel()
		return &http.Response{Request: r, StatusCode: http.StatusFound, Body: io.NopCloser(strings.NewReader("")),
			Header: http.Header{"Location": {newpcRequestTokenPrefix + "synthetic"}}}, nil
	})}
	result, err := FetchCashierQRCodeURLContext(ctx, client, CashierSiteBaseURL, CashierSiteBaseURL+"/cashier/uc?token=demo", "ALIPAY")
	if !errors.Is(err, context.Canceled) || result != "" || calls != 1 {
		t.Fatalf("cashier continued after cancellation: calls=%d err=%v", calls, err)
	}
}
