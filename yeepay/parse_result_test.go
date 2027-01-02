package yeepay

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/go-pay/gopay/internal/paywire"
)

// 收银台使用五位成功码 00000，交易查询单独使用 OPR00000。

func yopResp(t *testing.T, content string) []byte { t.Helper(); return []byte(content) }

func parseResult(raw []byte) (json.RawMessage, error) {
	result, err := decodeEnvelope(raw)
	if err != nil {
		return nil, err
	}
	var f resultFields
	if json.Unmarshal(result, &f) != nil {
		return nil, paywire.ErrMessage
	}
	return result, resultCode("", f)
}

func TestParseCashierSuccessCode(t *testing.T) {
	// 收银台统一下单成功响应(文档:code/message/uniqueOrderNo/cashierUrl 扁平结构)
	got, err := parseResult(yopResp(t, `{"result":{"code":"00000","message":"成功","uniqueOrderNo":"FIXTURE_UNIQUE_ORDER","cashierUrl":"https://cashier.fixture.invalid/x"}}`))
	if err != nil {
		t.Fatalf("code=00000 应为成功: %v", err)
	}
	var cashier struct {
		UniqueOrderNo string `json:"uniqueOrderNo"`
		CashierUrl    string `json:"cashierUrl"`
	}
	if err := json.Unmarshal(got, &cashier); err != nil {
		t.Fatalf("result 透传应可解析: %v", err)
	}
	if cashier.CashierUrl == "" || cashier.UniqueOrderNo == "" {
		t.Fatalf("收银台字段应完整透传: %+v", cashier)
	}
}

func TestParseTradeQuerySuccessCode(t *testing.T) {
	// 交易查询成功响应:code=OPR00000
	got, err := parseResult(yopResp(t, `{"result":{"code":"OPR00000","message":"成功","orderId":"FIXTURE_ORDER","status":"SUCCESS"}}`))
	if err != nil {
		t.Fatalf("code=OPR00000 应为成功: %v", err)
	}
	if !strings.Contains(string(got), "SUCCESS") {
		t.Fatalf("result 应原样透传: %s", got)
	}
}

func TestParseResultWithoutBusinessCode(t *testing.T) {
	// 个别接口 result 可能不带码:宽容放行,由调用方按字段语义解析
	if _, err := parseResult(yopResp(t, `{"result":{"orderId":"O1","status":"SUCCESS"}}`)); err != nil {
		t.Fatalf("code 缺省应视为成功: %v", err)
	}
}

func TestParseBusinessError(t *testing.T) {
	cases := []struct {
		name    string
		content string
		wantSub string
	}{
		{"收银台参数错误", `{"result":{"code":"00002","message":"参数错误"}}`, "00002"},
		{"订单已存在", `{"result":{"code":"00102","message":"订单已经成功"}}`, "00102"},
		{"下单失败", `{"result":{"code":"00201","message":"下单失败"}}`, "00201"},
		{"查询失败形态", `{"result":{"code":"OPR0000F","message":"查询失败"}}`, "OPR0000F"},
		{"旧错误码(8个0如今不是成功码)", `{"result":{"code":"00000000","message":"?"}}`, "00000000"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseResult(yopResp(t, tc.content))
			if err == nil {
				t.Fatalf("code 非成功码应报错")
			}
			if !strings.Contains(err.Error(), "易宝业务失败") || !strings.Contains(err.Error(), tc.wantSub) {
				t.Fatalf("错误应带业务失败标记与码: %v", err)
			}
		})
	}
}

func TestParseInvalidResponse(t *testing.T) {
	if _, err := parseResult(nil); err == nil {
		t.Fatalf("空响应应报错")
	}
	if _, err := parseResult(yopResp(t, "")); err == nil {
		t.Fatalf("空内容应报错")
	}
	if _, err := parseResult(yopResp(t, `{"error":"业务处理失败"}`)); err == nil {
		t.Fatalf("缺 result 节点应报错")
	}
	if _, err := parseResult(yopResp(t, `{"result":null}`)); err == nil {
		t.Fatalf("result=null 应报错")
	}
	if _, err := parseResult(yopResp(t, `not-json SENSITIVE_RAW_BODY`)); err == nil || strings.Contains(err.Error(), "SENSITIVE_RAW_BODY") {
		t.Fatalf("非 JSON 应报错且不可泄露原响应: %v", err)
	}
	if _, err := parseResult(yopResp(t, `{"secret":"SENSITIVE_RAW_BODY"}`)); err == nil || strings.Contains(err.Error(), "SENSITIVE_RAW_BODY") {
		t.Fatalf("缺失 result 不可泄露原响应: %v", err)
	}
}

func TestParseResultBusinessFailurePreservesProviderResult(t *testing.T) {
	const result = `{"code":"00012","message":"产品未开通","status":"FAIL","orderId":"YEEPAYTEST_failed"}`
	got, err := parseResult(yopResp(t, `{"result":`+result+`}`))
	if err == nil || string(got) != result {
		t.Fatalf("business failure must preserve result with error: result=%s err=%v", got, err)
	}
	var businessErr *BusinessError
	if !errors.As(fmt.Errorf("易宝收银台下单失败: %w", err), &businessErr) ||
		businessErr.Code != ProductNotOpenedCode || businessErr.Message != "产品未开通" {
		t.Fatalf("wrapped error must preserve provider code and message: %v", err)
	}
	if err.Error() != "易宝业务失败: code=00012" {
		t.Fatalf("business error must not include the provider message: %v", err)
	}
}
