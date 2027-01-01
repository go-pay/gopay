package huiju

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/go-pay/gopay"
)

// 固定值来自独立的合成报文，不能从被测代码的字段表生成期望签名。
const (
	submitReply = `{"r0_Version":"2.3","r1_MerchantNo":"M","r2_OrderNo":"O","r3_RefundOrderNo":"R","r4_RefundAmount":1.20,"r5_RefundTrxNo":"S","ra_Status":100,"rb_Code":100,"rc_CodeMsg":"","re_FundsAccount":"ADVANCE","hmac":"c43ba5c0e8e5337f4e3edb3a4a3847b1"}`
	query23     = `{"r0_Version":"2.3","r1_MerchantNo":"M","r2_RefundOrderNo":"R","r3_RefundAmount":1.20,"r4_RefundTrxNo":"S","r5_RefundCompleteTime":"T","r8_RefundWay":"ORIGINAL","r9_ReceiveAccountNo":"tail","ra_Status":"100","rb_Code":"100","rd_MarketRefAmount":0.00,"re_FundsAccount":"ADVANCE","hmac":"84338b505f9b2fe01164bb5b9a120520"}`
	query24     = `{"r0_Version":"2.4","r1_MerchantNo":"M","r2_RefundOrderNo":"R","r3_RefundAmount":1.20,"r4_RefundTrxNo":"S","r5_RefundCompleteTime":"T","r8_RefundWay":"ORIGINAL","r9_ReceiveAccountNo":"tail","ra_Status":"100","rb_Code":"100","rd_MarketRefAmount":0.00,"re_FundsAccount":"ADVANCE","rf_RefundDiscountAmount":"0.05","hmac":"afc9a88d5f1c8e15634a2ea9a35bed1a"}`
	notify23    = "r0_Version=2.3&r1_MerchantNo=M&r2_OrderNo=O&r3_RefundOrderNo=R&r4_RefundAmount=1.20&r5_RefundTrxNo=S&r6_RefundCompleteTime=T&r7_RefundWay=ORIGINAL&r8_ReceiveAccountNo=tail&ra_Status=100&rb_Code=100&hmac=fa8f809e65f1f3e4de647c6a8cf55351"
	notify24    = "r0_Version=2.4&r1_MerchantNo=M&r2_OrderNo=O&r3_RefundOrderNo=R&r4_RefundAmount=1.20&r5_RefundTrxNo=S&r6_RefundCompleteTime=T&r7_RefundWay=ORIGINAL&r8_ReceiveAccountNo=tail&ra_Status=100&rb_Code=100&rd_MarketRefAmount=0.00&re_FundsAccount=ADVANCE&rf_RefundDiscountAmount=0.05&hmac=acd9c234da48b4c60b752d8b0ddcb4c2"
)

func mockRefund(t *testing.T, c *JoinClient, path, version, signature, result string) {
	t.Helper()
	calls := 0
	c.SetHTTPClient(&http.Client{Transport: queryFixtureTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.String() != "https://trade.joinpay.com/tradeRt/"+path || r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" || r.ParseForm() != nil {
			t.Fatal("wrong gateway, method or encoding")
		}
		if r.PostForm.Get("p0_Version") != version || r.PostForm.Get("p1_MerchantNo") != "M" || !strings.EqualFold(r.PostForm.Get("hmac"), signature) {
			t.Fatal("unexpected version, merchant or signature")
		}
		switch path {
		case "refund":
			if len(r.PostForm) != 9 || r.PostForm.Get("p5_RefundReason") != "a + b" || r.PostForm.Get("p3_RefundOrderNo") != "R" || r.PostForm.Get("p2_OrderNo") != "O" {
				t.Fatal("refund parameters")
			}
		case "queryRefund":
			if len(r.PostForm) != 4 || r.PostForm.Get("p2_RefundOrderNo") != "R" {
				t.Fatal("refund query parameters")
			}
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(result)), Request: r}, nil
	})})
	t.Cleanup(func() {
		if calls != 1 {
			t.Errorf("got %d requests, expected one", calls)
		}
	})
}

func TestRefundSubmissionIdentity(t *testing.T) {
	req := RefundRequest{OrderNo: "ORDER", RefundNo: "REFUND", Amount: "0.20", FundsAccount: "ADVANCE"}
	if _, err := (*JoinClient)(nil).SubmitRefund(t.Context(), req); !errors.Is(err, ErrInput) {
		t.Fatal("missing client", err)
	}
	for _, tc := range []struct{ field, value string }{
		{"r0_Version", "2.1"}, {"r2_OrderNo", "OTHER"}, {"r3_RefundOrderNo", "OTHER"},
		{"r4_RefundAmount", "0.21"}, {"r5_RefundTrxNo", ""}, {"re_FundsAccount", "SETTLED"},
		{"ra_Status", "10083001"}, {"rb_Code", "110"},
	} {
		t.Run(tc.field, func(t *testing.T) {
			c := New("M", "fixture-secret", true)
			v := map[string]string{"r0_Version": "2.4", "r1_MerchantNo": "M", "r2_OrderNo": "ORDER",
				"r3_RefundOrderNo": "REFUND", "r4_RefundAmount": "0.20", "r5_RefundTrxNo": "S",
				"ra_Status": "100", "rb_Code": "100", "re_FundsAccount": "ADVANCE"}
			v[tc.field] = tc.value
			c.SetHTTPClient(&http.Client{Transport: queryFixtureTransport(func(r *http.Request) (*http.Response, error) {
				body := legacyResponseBody(refundResponseFields, v)
				return &http.Response{StatusCode: http.StatusOK, Request: r, Body: io.NopCloser(strings.NewReader(body))}, nil
			})})
			if result, err := c.SubmitRefund(t.Context(), req); result != nil || !errors.Is(err, ErrIdentity) {
				t.Fatal("unexpected signed refund accepted", err)
			}
		})
	}
}

func TestRefundVersions(t *testing.T) {
	var req = RefundRequest{OrderNo: "O", RefundNo: "R", Amount: "1.20", Reason: "a + b", NotifyURL: "https://notify.invalid/refund", FundsAccount: "ADVANCE"}
	for _, tc := range []struct{ version, submitSign, querySign, query, notify, otherQuery, otherNotify string }{
		{"2.3", "d3228a2e60846b9546bdc50a85d167a7", "4dead3726b7c4f7783bd47e46fd23f89", query23, notify23, query24, notify24},
		{"2.4", "dc09261345dc3b0432bc6d45eae72344", "bfc282ea76e4cc4aadbab874d9ecf874", query24, notify24, query23, notify23},
	} {
		t.Run(tc.version, func(t *testing.T) {
			c := New("M", "fixture-secret", true)
			submit, query, verify := c.SubmitRefund, c.AggregateRefundQuery, c.VerifyRefundNotify
			if tc.version == "2.3" {
				submit, query, verify = c.SubmitRefundV23, c.AggregateRefundQueryV23, c.VerifyRefundNotifyV23
			}
			mockRefund(t, c, "refund", tc.version, tc.submitSign, submitReply)
			out, err := submit(t.Context(), req)
			if err != nil || out["r4_RefundAmount"] != "1.20" || out["r0_Version"] != "2.3" {
				t.Fatal("synchronous reply", err)
			}
			mockRefund(t, c, "queryRefund", tc.version, tc.querySign, tc.query)
			out, err = query(t.Context(), "R")
			if err != nil || out["r3_RefundAmount"] != "1.20" || out["rd_MarketRefAmount"] != "0.00" {
				t.Fatal("single refund query", err)
			}
			mockRefund(t, c, "queryRefund", tc.version, tc.querySign, tc.otherQuery)
			if v, err := query(t.Context(), "R"); err == nil || v != nil {
				t.Error("wrong query version")
			}
			if n, err := verify(t.Context(), []byte(tc.notify)); err != nil || n["r2_OrderNo"] != "O" || n["r3_RefundOrderNo"] != "R" {
				t.Fatal("notice", err)
			}
			for _, s := range []string{tc.otherNotify, tc.query, tc.notify + "&hmac=x", strings.Replace(tc.notify, "1.20", "1.2", 1), strings.Replace(tc.notify, "ORIGINAL", "BALANCE", 1)} {
				if n, err := verify(t.Context(), []byte(s)); err == nil || n != nil {
					t.Error("accepted incompatible or modified notice")
				}
			}
		})
	}
}

func TestRefundRejectedBeforeIO(t *testing.T) {
	c := New("M", "fixture-secret", true)
	c.SetHTTPClient(&http.Client{Transport: queryFixtureTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("invalid refund reached provider")
		return nil, nil
	})})
	var req = RefundRequest{OrderNo: "O", RefundNo: "R", Amount: "0.01"}
	if _, err := c.SubmitRefundV23(t.Context(), req); !errors.Is(err, ErrInput) {
		t.Fatal("missing v2.3 notify URL")
	}
	req.NotifyURL = "https://notify.invalid/refund"
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.SubmitRefundV23(ctx, req); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	for _, change := range []func(*RefundRequest){
		func(r *RefundRequest) { r.Amount = "0.00" }, func(r *RefundRequest) { r.Amount = "1.001" },
		func(r *RefundRequest) { r.RefundNo = r.OrderNo }, func(r *RefundRequest) { r.RefundNo = strings.Repeat("R", 31) },
		func(r *RefundRequest) { r.FundsAccount = "unknown" }, func(r *RefundRequest) { r.Reason = strings.Repeat("退", 401) },
		func(r *RefundRequest) { r.NotifyURL = "http://invalid.test" },
	} {
		x := req
		change(&x)
		if _, err := c.SubmitRefundV23(t.Context(), x); !errors.Is(err, ErrInput) {
			t.Error("expected validation error")
		}
	}
	if _, err := c.AggregateRefundQueryV23(t.Context(), ""); !errors.Is(err, ErrInput) {
		t.Fatal("empty query")
	}
}

func TestRefundQueryStatus(t *testing.T) {
	for _, tc := range []struct {
		status, code, no, amount string
		valid, success           bool
	}{
		{"100", "100", "R", "1.00", true, true}, {"102", "100", "R", "1.00", true, false},
		{"101", "20090020", "R", "1.00", true, false}, {"", "20090022", "R", "", true, false},
		{"100", "110", "R", "1.00", false, false}, {"101", "100", "R", "1.00", false, false},
		{"100", "100", "OTHER", "1.00", false, false}, {"100", "100", "R", "0.00", false, false},
		{"100", "100", "R", "1e1", false, false}, {"UNKNOWN", "100", "R", "1.00", false, false},
	} {
		t.Run(tc.status+"_"+tc.code, func(t *testing.T) {
			c := New("M", "fixture-secret", true)
			sig := unionFixtureSign("2.4M" + tc.no + tc.amount + tc.status + tc.code)
			data := fmt.Sprintf(`{"r0_Version":"2.4","r1_MerchantNo":"M","r2_RefundOrderNo":%q,"r3_RefundAmount":%q,"ra_Status":%q,"rb_Code":%q,"hmac":%q}`, tc.no, tc.amount, tc.status, tc.code, sig)
			mockRefund(t, c, "queryRefund", "2.4", "bfc282ea76e4cc4aadbab874d9ecf874", data)
			r, err := c.QueryRefundStatus("R")
			if (err == nil) != tc.valid || (r != nil) != tc.valid || r.IsSuccess() != tc.success || r != nil && (r.R3RefundAmount != tc.amount || r.Hmac != "") {
				t.Errorf("unexpected refund state %v", err)
			}
		})
	}
	c := New("M", "fixture-secret", true)
	mockRefund(t, c, "queryRefund", "2.4", "bfc282ea76e4cc4aadbab874d9ecf874", strings.Replace(query24, "0.05", "0.06", 1))
	if r, err := c.QueryRefundStatus("R"); r != nil || !errors.Is(err, gopay.VerifySignatureErr) {
		t.Error("modified discount accepted")
	}
}

func TestRefundValidationVersions(t *testing.T) {
	var r = RefundRequest{OrderNo: "ORDER", RefundNo: "REFUND", Amount: "0.01"}
	if r.Validate("2.3") == nil || r.Validate("2.4") != nil || r.Validate("2.5") == nil {
		t.Fatal("refund version policy")
	}
	r.NotifyURL = "https://example.invalid/refund"
	if r.Validate("2.3") != nil {
		t.Error("2.3 request rejected")
	}
	r.FundsAccount = "invalid"
	if r.Validate("2.4") == nil {
		t.Error("unexpected account accepted")
	}
}
