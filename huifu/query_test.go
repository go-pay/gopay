package huifu

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestV4OriginalOrderBinding(t *testing.T) {
	f := newResponseFixture(t)
	const pay = `{"resp_code":"00000000","huifu_id":"SHOP","req_date":"20260102","req_seq_id":"REQ","trans_amt":"1.20","hf_seq_id":"ID","trans_stat":"S"}`
	const refund = `{"resp_code":"00000000","huifu_id":"SHOP","org_req_date":"20260102","org_req_seq_id":"REQ","ord_amt":"1.20","actual_ref_amt":"1.10","org_hf_seq_id":"ID","trans_stat":"S"}`
	original := ScanpayOrder{HuifuID: "SHOP", ReqDate: "20260102", ReqSeqID: "REQ", HFSeqID: "ID", Amount: "1.20"}
	var raw []byte
	var route string
	calls := 0
	f.SetHttpClient(&http.Client{Transport: huifuRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		var request struct{ Data map[string]string }
		if r.URL.Path != route || json.NewDecoder(r.Body).Decode(&request) != nil || len(request.Data) != 3 ||
			request.Data["huifu_id"] != "SHOP" || request.Data["trans_amt"] != "" || request.Data["ord_amt"] != "" {
			t.Fatal("unexpected detail query payload")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(raw)), Request: r}, nil
	})})
	for _, tc := range []struct {
		refund    bool
		value     string
		known, ok bool
	}{
		{false, pay, true, true}, {false, pay, false, true},
		{false, strings.Replace(pay, "1.20", "1.19", 1), true, false},
		{false, strings.Replace(pay, "ID", "OTHER", 1), true, false},
		{false, strings.Replace(pay, "20260102", "20260103", 1), true, false},
		{false, strings.Replace(pay, "00000000", "00000100", 1), true, false},
		{false, strings.Replace(pay, `"hf_seq_id":"ID",`, "", 1), false, false},
		{false, strings.Replace(pay, `"S"`, `"P"`, 1), true, true},
		{true, refund, true, true},
		{true, strings.Replace(refund, `"org_req_date":"20260102",`, "", 1), true, true},
		{true, strings.Replace(refund, `"org_req_date":"20260102",`, "", 1), false, false},
		{true, strings.Replace(refund, "1.20", "1.10", 1), true, false},
		{true, strings.Replace(refund, "org_req_seq_id", "req_seq_id", 1), true, false},
		{true, strings.Replace(refund, `"ID"`, `null`, 1), false, false},
	} {
		raw = f.reply(t, tc.value)
		req := original
		if !tc.known {
			req.HFSeqID = ""
		}
		run := f.V4ScanpayQueryDetail
		route = V4ScanpayQueryPath
		if tc.refund {
			run = f.V4ScanpayRefundQueryDetail
			route = V4ScanpayRefundQueryPath
		}
		result, err := run(t.Context(), req)
		if (err == nil) != tc.ok || (result != nil) != tc.ok {
			t.Error("wrong detail result", tc.refund, tc.known, err)
		}
		if result != nil && tc.refund && result.DataString("actual_ref_amt") != "1.10" {
			t.Error("actual refund amount lost")
		}
	}
	before := calls
	for _, edit := range []func(*ScanpayOrder){func(x *ScanpayOrder) { x.Amount = "0.00" }, func(x *ScanpayOrder) { x.ReqDate = "20260229" }, func(x *ScanpayOrder) { x.HFSeqID = " " }, func(x *ScanpayOrder) { x.ReqSeqID = "" }} {
		x := original
		edit(&x)
		if r, err := f.V4ScanpayQueryDetail(t.Context(), x); r != nil || err == nil || calls != before {
			t.Fatal("invalid expectation sent")
		}
	}
}

func TestCheckPaymentOriginal(t *testing.T) {
	f := newResponseFixture(t)
	original := ScanpayOrder{HuifuID: "SYSTEM", ReqDate: "20260102", ReqSeqID: "O", HFSeqID: "H", Amount: "1.00"}
	const data = `{"huifu_id":"SYSTEM","req_date":"20260102","req_seq_id":"O","hf_seq_id":"H","trans_amt":1.00,"trans_stat":"S","resp_code":"00000000"}`
	wire := []byte(`{"resp_data":` + data + `,"sign":"` + f.sign(t, data) + `"}`)
	n, err := f.VerifyCallback(wire)
	if err != nil || n.CheckPayment(original) != nil {
		t.Fatal("valid payment notice rejected")
	}
	for _, change := range []func(*ScanpayOrder){
		func(r *ScanpayOrder) { r.Amount = "0.01" }, func(r *ScanpayOrder) { r.ReqDate = "20260103" }, func(r *ScanpayOrder) { r.HuifuID = "OTHER" },
		func(r *ScanpayOrder) { r.HFSeqID = "OTHER" }, func(r *ScanpayOrder) { r.ReqSeqID = "OTHER" },
	} {
		x := original
		change(&x)
		if n.CheckPayment(x) == nil {
			t.Fatal("wrong local record accepted")
		}
	}
}
