package huifu

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func frontpayFixture() QuickpayFrontpayRequest {
	return QuickpayFrontpayRequest{
		HuifuId: "MERCHANT", ReqDate: "20261201", ReqSeqId: "FRONT", TransAmt: "0.01",
		NotifyUrl:          "https://merchant.invalid/notify",
		ExtendPayData:      `{"goods_short_name":"图书","biz_tp":"100001","gw_chnnl_tp":"01"}`,
		TerminalDeviceData: `{"device_type":"4","device_ip":"192.0.2.1"}`,
		RiskCheckData:      `{"ip_addr":"192.0.2.1"}`,
		ExtendInfos:        map[string]any{"order_type": "P", "goods_desc": "图书"},
	}
}

func TestQuickpayFrontpayWire(t *testing.T) {
	f := newResponseFixture(t)
	q := frontpayFixture()
	q.ExtendInfos = map[string]any{
		"user_huifu_id": "USER", "order_type": "P", "request_type": "M", "time_expire": "20261201235959",
		"goods_desc": "图书", "delay_acct_flag": "N", "fee_flag": "1", "remark": "book", "front_url": "https://merchant.invalid/back",
		"acct_split_bunch": `{"acct_infos":[{"huifu_id":"M","div_amt":"0.01"}]}`,
	}
	q.TerminalDeviceData = `{"device_type":"1","device_ip":"2001:db8::10"}`
	q.RiskCheckData = `{"ip_addr":"2001:db8::10"}`
	q.ExtendPayData = `{"goods_short_name":"产品 A","biz_tp":"100003","gw_chnnl_tp":"03"}`
	const data = `{"huifu_id":"MERCHANT","req_seq_id":"FRONT","req_date":"20261201","resp_code":"00000000","hf_seq_id":"HF","request_type":"M","trans_stat":"P","trans_amt":"0.01","form_url":"https://pay.invalid/h5?id=F"}`
	c := f.withGateway(t, "/v2/trade/onlinepayment/quickpay/frontpay", data, func(got map[string]any) {
		if got["extend_pay_data"] != q.ExtendPayData || got["terminal_device_data"] != q.TerminalDeviceData || got["risk_check_data"] != q.RiskCheckData ||
			got["time_expire"] != "20261201235959" || got["request_type"] != "M" || got["order_type"] != "P" {
			t.Fatal("extension encoding or deadline changed")
		}
	})
	r, err := c.QuickpayFrontpay(t.Context(), q)
	if err != nil {
		t.Fatal(err)
	}
	if u, err := r.QuickpayFormURL(q); err != nil || u != "https://pay.invalid/h5?id=F" {
		t.Fatalf("link unavailable %v", err)
	}
}

func TestQuickpayFrontpayValidation(t *testing.T) {
	for _, expiry := range []string{"20261201230000.5", "00000000000000", "20261231240000", "20260229000000"} {
		q := frontpayFixture()
		q.ExtendInfos["time_expire"] = expiry
		if ValidateQuickpayFrontpay(q) == nil {
			t.Error("invalid absolute deadline", expiry)
		}
	}
	for name, change := range map[string]func(*QuickpayFrontpayRequest){
		"order-length": func(q *QuickpayFrontpayRequest) { q.ReqSeqId = strings.Repeat("a", 65) },
		"merchant":     func(q *QuickpayFrontpayRequest) { q.HuifuId = " M" },
		"invalid date": func(q *QuickpayFrontpayRequest) { q.ReqDate = "20260229" },
		"amount":       func(q *QuickpayFrontpayRequest) { q.TransAmt = "0.001" },
		"ambiguous": func(q *QuickpayFrontpayRequest) {
			q.ExtendPayData = `{"biz_tp":"100001","Biz_tp":"100003","goods_short_name":"book","gw_chnnl_tp":"01"}`
		},
		"example code": func(q *QuickpayFrontpayRequest) {
			q.ExtendPayData = strings.Replace(q.ExtendPayData, "100001", "123451", 1)
		},
		"other product": func(q *QuickpayFrontpayRequest) {
			q.ExtendPayData = strings.Replace(q.ExtendPayData, "100001", "130001", 1)
		},
		"goods": func(q *QuickpayFrontpayRequest) {
			q.ExtendPayData = strings.Replace(q.ExtendPayData, "图书", "A&B", 1)
		},
		"channel": func(q *QuickpayFrontpayRequest) {
			q.ExtendPayData = strings.Replace(q.ExtendPayData, `"01"`, `"04"`, 1)
		},
		"device": func(q *QuickpayFrontpayRequest) { q.TerminalDeviceData = "{}" },
		"lan": func(q *QuickpayFrontpayRequest) {
			q.TerminalDeviceData = `{"device_type":"1","device_ip":"::ffff:192.168.1.1"}`
		},
		"shared":     func(q *QuickpayFrontpayRequest) { q.RiskCheckData = `{"ip_addr":"100.64.0.1"}` },
		"loopback":   func(q *QuickpayFrontpayRequest) { q.RiskCheckData = `{"ip_addr":"127.0.0.1"}` },
		"risk":       func(q *QuickpayFrontpayRequest) { q.RiskCheckData = `{"latitude":"90.1","longitude":"1"}` },
		"split":      func(q *QuickpayFrontpayRequest) { q.ExtendInfos["acct_split_bunch"] = "{}" },
		"time":       func(q *QuickpayFrontpayRequest) { q.ExtendInfos["time_expire"] = "1" },
		"earlier":    func(q *QuickpayFrontpayRequest) { q.ExtendInfos["time_expire"] = "20261130235959" },
		"front":      func(q *QuickpayFrontpayRequest) { q.ExtendInfos["front_url"] = "https://name@pay.invalid/" },
		"unknown":    func(q *QuickpayFrontpayRequest) { q.ExtendInfos["time_expire_ms"] = "12345" },
		"mode":       func(q *QuickpayFrontpayRequest) { q.ExtendInfos["request_type"] = "H5" },
		"wrong type": func(q *QuickpayFrontpayRequest) { q.ExtendInfos["user_huifu_id"] = 42 },
		"reserved":   func(q *QuickpayFrontpayRequest) { q.ExtendInfos["REQ_DATE"] = "20261201" },
	} {
		t.Run(name, func(t *testing.T) {
			q := frontpayFixture()
			change(&q)
			if _, err := (*Client)(nil).QuickpayFrontpay(t.Context(), q); !errors.Is(err, errQuickpayInput) {
				t.Fatalf("failure before transport required, got %v", err)
			}
		})
	}
}

func TestQuickpayFormURL(t *testing.T) {
	f := newResponseFixture(t)
	q := frontpayFixture()
	if u, err := (*Response)(nil).QuickpayFormURL(q); u != "" || !errors.Is(err, ErrIdentity) {
		t.Fatal("nil accepted")
	}
	for _, tc := range []struct {
		field  string
		v      any
		accept bool
	}{
		{"request_type", "P", true}, {"trans_stat", "P", true}, {"resp_code", "00000000", true},
		{"req_seq_id", "OTHER", false}, {"huifu_id", "M", false}, {"hf_seq_id", nil, false},
		{"req_date", "20261130", false}, {"trans_amt", "0.02", false}, {"request_type", "M", false},
		{"trans_stat", "F", false}, {"trans_stat", "S", false}, {"resp_code", "90000000", false},
		{"form_url", "", false}, {"form_url", "javascript:alert(1)", false}, {"form_url", "https://x@pay.invalid/", false},
	} {
		data := map[string]any{"huifu_id": "MERCHANT", "req_date": "20261201", "req_seq_id": "FRONT", "hf_seq_id": "H", "form_url": "https://pay.invalid/", "resp_code": "00000100"}
		data[tc.field] = tc.v
		b, err := json.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		r, err := f.VerifyResponse(f.reply(t, string(b)))
		if err != nil {
			t.Fatal(err)
		}
		u, err := r.QuickpayFormURL(q)
		if (err == nil) != tc.accept || (u != "") != tc.accept {
			t.Error("unexpected form verdict", tc.field)
		}
	}
}
