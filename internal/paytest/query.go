// Package paytest 为渠道外部测试提供同一组离线查单场景。只用于 Go 测试。
package paytest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/go-pay/gopay/internal/paywire"
)

// Query 是接入方保存的测试参数。金额按各产品的原单位填写。
type Query struct {
	Merchant, Order, Transaction, Amount, Status string
}

// Case 在原始签名或报文中只改变一个条件。
type Case struct {
	Query
	OmitSign, BadSign, Duplicate, AlterAmount bool
}

// Contract 中的两个函数相互独立。Lookup 只能使用 SDK 的公开入口，
// Respond 只负责检查请求并按文档生成平台应答。
type Contract struct {
	Original                     Query
	Pending, Failed, OtherAmount string
	Lookup                       func(context.Context, *http.Client) (*Query, error)
	Respond                      func(*testing.T, *http.Request, Case) *http.Response
}

type scenario struct {
	name   string
	change func(*Case)
	accept bool
}

func scenarios(contract Contract) []scenario {
	return []scenario{
		{"success", nil, true},
		{"pending", func(v *Case) { v.Status = contract.Pending }, true},
		{"failed", func(v *Case) { v.Status = contract.Failed }, true},
		{"wrong merchant", func(v *Case) { v.Merchant = "OTHER" }, false},
		{"wrong order", func(v *Case) { v.Order = "OTHER" }, false},
		{"wrong transaction", func(v *Case) { v.Transaction = "OTHER" }, false},
		{"wrong amount", func(v *Case) { v.Amount = contract.OtherAmount }, false},
		{"unknown state", func(v *Case) { v.Status = "UNKNOWN" }, false},
		{"missing signature", func(v *Case) { v.OmitSign = true }, false},
		{"invalid signature", func(v *Case) { v.BadSign = true }, false},
		{"changed after signing", func(v *Case) { v.AlterAmount = true }, false},
		{"duplicate field", func(v *Case) { v.Duplicate = true }, false},
		{"redirect", nil, false}, {"oversized", nil, false}, {"HTTP failure", nil, false},
		{"timeout", nil, false}, {"transport error", nil, false}, {"canceled", nil, false},
	}
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

// Reply 构造一份本地响应。不会请求外部网关。
func Reply(r *http.Request, body string) *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: r}
}

// RunQuery 使用临时凭据，逐项验证成功、待处理、失败、证据错配及网络结果不明。
func RunQuery(t *testing.T, c Contract) {
	t.Helper()
	requireNoError(t, c.validate())
	for _, trial := range scenarios(c) {
		t.Run(trial.name, func(t *testing.T) {
			requireNoError(t, runQueryCase(t, c, trial))
		})
	}
}

func (c Contract) validate() error {
	if c.Lookup == nil || c.Respond == nil || c.OtherAmount == "" || c.OtherAmount == c.Original.Amount || c.Pending == "" || c.Failed == "" {
		return errors.New("incomplete query template")
	}
	return nil
}

// Keep fixture diagnostics separate from the test runner so faulty provider
// adapters can be checked without exposing their raw responses.
func runQueryCase(t *testing.T, c Contract, scenario scenario) error {
	in := Case{Query: c.Original}
	if scenario.change != nil {
		scenario.change(&in)
	}
	var calls atomic.Int32
	client := &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
		if calls.Add(1) != 1 {
			return nil, errors.New("unexpected retry or redirect")
		}
		switch scenario.name {
		case "redirect":
			r := Reply(req, "private-provider-body")
			r.StatusCode = http.StatusTemporaryRedirect
			r.Header.Set("Location", "https://redirect.invalid/payment")
			return r, nil
		case "oversized":
			return Reply(req, strings.Repeat("x", 4<<20+1)), nil
		case "HTTP failure":
			r := Reply(req, "private-provider-body")
			r.StatusCode = http.StatusBadGateway
			return r, nil
		case "timeout":
			return nil, context.DeadlineExceeded
		case "transport error":
			return nil, errors.New("private-network-description")
		default:
			return c.Respond(t, req, in), nil
		}
	})}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	expectedCalls := int32(1)
	if scenario.name == "canceled" {
		cancel()
		expectedCalls = 0
	}
	result, err := c.Lookup(ctx, client)
	if n := calls.Load(); n != expectedCalls {
		return fmt.Errorf("dispatched %d times, expected %d", n, expectedCalls)
	}
	if scenario.accept {
		if err != nil || result == nil || *result != in.Query {
			return errors.New("valid signed result lost or unexpected field changed")
		}
		return nil
	}
	if err == nil || result != nil {
		return errors.New("unconfirmed order returned as usable")
	}
	if strings.Contains(err.Error(), "private-") || strings.Contains(err.Error(), "redirect.invalid") {
		return errors.New("error included gateway data")
	}
	if scenario.name == "oversized" && !errors.Is(err, paywire.ErrTooLarge) {
		return errors.New("missing response size limit")
	}
	if scenario.name == "transport error" && !errors.Is(err, paywire.ErrTransport) {
		return errors.New("missing transport error classification")
	}
	if scenario.name == "canceled" && !errors.Is(err, context.Canceled) {
		return errors.New("cancellation not propagated")
	}
	if scenario.name == "timeout" && !errors.Is(err, context.DeadlineExceeded) {
		return errors.New("timeout not propagated")
	}
	return nil
}
