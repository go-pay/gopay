package huiju

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"
)

func TestBatchSubmissionCodesAndShape(t *testing.T) {
	f := newFixtureGateway(t)
	local := *f.client
	local.priv, local.platformPub, local.security = f.m, &f.p.PublicKey, nil
	f.client = &local
	rejected := strings.NewReplacer(`"status":"201"`, `"status":"204"`, `"accept_count":2`, `"accept_count":0`, `"accept_amount":"3.00"`, `"accept_amount":"0.00"`).Replace(batchAck)
	for _, tc := range []struct {
		resp, data string
		valid      bool
	}{
		{"UNKNOWN", batchAck, false}, {"FAIL", batchAck, false},
		{"SUCCESS", batchAck, true}, {"SUCCESS", rejected, true},
		{"SUCCESS", strings.Replace(batchAck, "201", "204", 1), false},
		{"SUCCESS", strings.Replace(batchAck, "{", `{"batch_status":"201",`, 1), false},
		{"SUCCESS", strings.Replace(batchAck, "{", `{"batch_status":null,`, 1), false},
		{"SUCCESS", strings.Replace(batchAck, "{", `{"details":[],`, 1), false},
		{"SUCCESS", strings.Replace(batchAck, `"request_count":2`, `"request_count":" 2 "`, 1), false},
		{"SUCCESS", strings.Replace(batchAck, `"request_amount":"3.00"`, `"request_amount":" 3.00"`, 1), false},
	} {
		c := batchTransport(t, f, MethodBatchRemit, f.sign(t, tc.data, map[string]string{"resp_code": tc.resp}))
		r, err := c.SubmitBatchRemit(t.Context(), batchFixture())
		if tc.valid != (err == nil) || tc.valid != (r != nil) {
			t.Errorf("wrong response class %s/%t", tc.resp, tc.valid)
		}
		if tc.valid && r != nil && (r.Status != "" || r.SubmitStatus == "") {
			t.Error("submission promoted to batch status")
		}
		if tc.resp != "SUCCESS" {
			var e *RemitError
			if !errors.As(err, &e) || e.ResponseCode != tc.resp {
				t.Error("missing acceptance code")
			}
		}
	}
}

func TestBatchSignedSummaryContradictions(t *testing.T) {
	f := newFixtureGateway(t)
	for name, change := range map[string]func(map[string]any, []map[string]any){
		"wrong-case": func(_ map[string]any, rows []map[string]any) {
			rows[0]["STATUS"] = rows[0]["status"]
			delete(rows[0], "status")
		},
		"mixed-status":         func(m map[string]any, _ []map[string]any) { m["status"] = "203" },
		"missing-batch-status": func(m map[string]any, _ []map[string]any) { delete(m, "batch_status"); m["status"] = "203" },
		"missing-id":           func(m map[string]any, _ []map[string]any) { delete(m, "platform_batch_no") },
		"process-in-notice":    func(m map[string]any, _ []map[string]any) { m["process_count"] = 1; m["process_amount"] = "1.00" },
		"fee-sum":              func(m map[string]any, _ []map[string]any) { m["fee_sum"] = "0.19" },
		"duplicate-serial":     func(_ map[string]any, d []map[string]any) { d[0]["platform_serial_no"] = d[1]["platform_serial_no"] },
		"missing-order":        func(_ map[string]any, d []map[string]any) { d[0]["status"] = "214" },
		"bad-time":             func(_ map[string]any, d []map[string]any) { d[0]["complete_time"] = "2026-02-30 01:02:03" },
		"zero-amount": func(m map[string]any, d []map[string]any) {
			d[1]["paid_amount"] = "0.00"
			m["success_amount"] = "0.00"
			m["request_amount"] = "2.00"
			m["accept_amount"] = "2.00"
		},
		"oversized-detail": func(m map[string]any, d []map[string]any) {
			d[1]["paid_amount"] = "10000000000.00"
			m["success_amount"] = "10000000000.00"
			m["request_amount"] = "10000000002.00"
			m["accept_amount"] = "10000000002.00"
		},
		"invalid-account":          func(_ map[string]any, d []map[string]any) { d[0]["receiver_account_no"] = "not-ciphertext" },
		"partial-count":            func(m map[string]any, _ []map[string]any) { m["request_count"] = 3 },
		"same-count-larger-amount": func(m map[string]any, _ []map[string]any) { m["request_amount"] = "3.01" },
		"over-limit":               func(m map[string]any, _ []map[string]any) { m["request_count"] = 201; m["request_amount"] = "201.00" },
		"unresolved":               func(_ map[string]any, d []map[string]any) { d[0]["err_code"] = "300002011" },
		"contradictory-code":       func(_ map[string]any, d []map[string]any) { d[1]["err_code"] = "300002008" },
	} {
		t.Run(name, func(t *testing.T) {
			if r, err := f.client.VerifyBatchRemitNotify(t.Context(), batchReply(t, f, true, change), "BATCH_1"); r != nil || err == nil {
				t.Fatal("inconsistent signed batch accepted")
			}
		})
	}
}

func TestBatchQueryAndNoticeEnvelope(t *testing.T) {
	f := newFixtureGateway(t)
	for _, notify := range []bool{true, false} {
		var fields map[string]string
		if err := json.Unmarshal(batchReply(t, f, notify, nil), &fields); err != nil {
			t.Fatal(err)
		}
		delete(fields, "sec_key")
		raw, _ := json.Marshal(fields)
		if notify {
			if r, err := f.client.VerifyBatchRemitNotify(t.Context(), raw, "BATCH_1"); r != nil || err == nil {
				t.Error("missing notify session key")
			}
		} else {
			q := batchTransport(t, f, MethodBatchRemitQuery, raw)
			if r, err := q.QueryBatchRemit(t.Context(), "BATCH_1"); r != nil || err == nil {
				t.Error("missing query session key")
			}
		}
	}
	var outer map[string]string
	if err := json.Unmarshal(batchReply(t, f, false, nil), &outer); err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{"FAIL", "UNKNOWN"} {
		c := batchTransport(t, f, MethodBatchRemitQuery, f.sign(t, outer["data"], map[string]string{"resp_code": code, "sec_key": outer["sec_key"]}))
		if r, err := c.QueryBatchRemit(t.Context(), "BATCH_1"); r != nil || err == nil {
			t.Error("unaccepted query treated as result")
		}
	}
	for _, state := range []string{"201", "202", "204"} {
		bad := batchReply(t, f, false, func(m map[string]any, d []map[string]any) { m["batch_status"] = state })
		c := batchTransport(t, f, MethodBatchRemitQuery, bad)
		if r, err := c.QueryBatchRemit(t.Context(), "BATCH_1"); r != nil || err == nil {
			t.Error("contradictory batch state", state)
		}
	}
}

func TestBatchProcessingAndNotFound(t *testing.T) {
	f := newFixtureGateway(t)
	for _, tc := range []struct{ batch, detail string }{{"201", "201"}, {"202", "202"}, {"202", "203"}, {"202", "210"}, {"202", "211"}, {"202", "212"}, {"202", "213"}} {
		raw := batchReply(t, f, false, func(m map[string]any, rows []map[string]any) {
			m["batch_status"] = tc.batch
			m["success_count"], m["success_amount"] = 0, 0
			m["process_count"], m["process_amount"] = 1, "1.00"
			rows[1]["status"] = tc.detail
			delete(rows[1], "complete_time")
			if tc.batch == "201" {
				m["fail_count"], m["fail_amount"] = 0, "0.00"
				m["process_count"], m["process_amount"] = 2, "3.00"
				rows[0]["status"] = "201"
				delete(rows[0], "complete_time")
				delete(rows[0], "err_code")
			}
		})
		c := batchTransport(t, f, MethodBatchRemitQuery, raw)
		r, err := c.QueryBatchRemit(t.Context(), "BATCH_1")
		if err != nil || r.Status.String() != tc.batch || r.SubmitStatus != "" {
			t.Error("valid processing row rejected", tc.detail, err)
		}
	}
	raw := f.sign(t, `{"merchant_batch_no":"BATCH_1","batch_status":"204"}`, map[string]string{"resp_code": "SUCCESS"})
	c := batchTransport(t, f, MethodBatchRemitQuery, raw)
	if r, err := c.QueryBatchRemit(t.Context(), "BATCH_1"); err != nil || r.Status != "204" || len(r.Details) != 0 {
		t.Fatal("signed absence", err)
	}
	partial := batchReply(t, f, false, func(m map[string]any, rows []map[string]any) {
		m["request_count"] = 3
		m["request_amount"] = "4.01"
		delete(m, "fee_sum")
	})
	c = batchTransport(t, f, MethodBatchRemitQuery, partial)
	if r, err := c.QueryBatchRemit(t.Context(), "BATCH_1"); err != nil || r.AcceptCount != "2" || r.RequestCount != "3" {
		t.Fatal("valid partial acceptance", err)
	}
}

func TestBatchMissingFields(t *testing.T) {
	f := newFixtureGateway(t)
	for _, k := range strings.Fields("merchant_batch_no batch_status platform_batch_no success_count success_amount fail_count fail_amount process_count process_amount request_count request_amount accept_count accept_amount details") {
		b := batchReply(t, f, false, func(m map[string]any, _ []map[string]any) { delete(m, k) })
		c := batchTransport(t, f, MethodBatchRemitQuery, b)
		if r, err := c.QueryBatchRemit(t.Context(), "BATCH_1"); r != nil || err == nil {
			t.Error("missing query field", k)
		}
	}
	for _, k := range strings.Fields("merchant_order_no platform_serial_no status receiver_account_no receiver_name paid_amount fee complete_time") {
		b := batchReply(t, f, true, func(_ map[string]any, rows []map[string]any) { delete(rows[1], k) })
		if r, err := f.client.VerifyBatchRemitNotify(t.Context(), b, "BATCH_1"); r != nil || err == nil {
			t.Error("missing detail field", k)
		}
	}
	b := batchReply(t, f, true, func(m map[string]any, rows []map[string]any) {
		rows[0]["status"] = "208"
		rows[0]["complete_time"] = "2026-01-0203:04:05"
		delete(m, "fee_sum")
	})
	if r, err := f.client.VerifyBatchRemitNotify(t.Context(), b, "BATCH_1"); err != nil || r.FailCount != "1" {
		t.Error("canceled transfer or optional fee rejected", err)
	}
}

func TestBatchAmountAndCountLimits(t *testing.T) {
	for _, bad := range []FlexString{"", "00", "-1", "201", " 1", "2 ", "1.0", "1000", "+1"} {
		if _, err := batchTotals(bad, "1.00", 10); err == nil {
			t.Errorf("invalid count %q", bad)
		}
	}
	for _, bad := range []FlexString{"", " 1", "1 ", "-1", "00.10", ".01", "1.", "1.001", "1e1", "10000000000.00"} {
		if _, err := batchAmount(bad, 10); err == nil {
			t.Errorf("invalid amount %q", bad)
		}
	}
	for _, s := range []FlexString{"1", "1.0", "1.00"} {
		if got, err := batchAmount(s, 10); err != nil || got != 100 {
			t.Errorf("amount %q", s)
		}
	}
	if got, err := batchAmount("9999999999.99", 10); err != nil || got != 999999999999 {
		t.Error("upper bound", err)
	}
	if _, err := batchTotals("2", "0.01", 10); err == nil {
		t.Error("amount below count")
	}
	if _, err := batchTotals("0", "1.00", 10); err == nil {
		t.Error("amount without rows")
	}
	for _, invalid := range []BatchRemitResult{{RequestCount: "1"}, {SuccessAmount: "0.01"}, {ProcessCount: "1"}, {FeeSum: "0.01"}, {PlatformBatchNo: "PB"}} {
		if emptyBatch(&invalid) {
			t.Error("not found with active totals")
		}
	}
}

func TestBatchRequestAggregateWidth(t *testing.T) {
	r := batchFixture()
	r.Details = nil
	detail := batchFixture().Details[0]
	detail.PaidAmount = "9999999999.99"
	for i := range 100 {
		detail.MerchantOrderNo = "ITEM" + strconv.Itoa(i)
		r.Details = append(r.Details, detail)
	}
	if err := ValidateBatchRemit(r); err != nil {
		t.Fatal("valid 15 byte total", err)
	}
	detail.MerchantOrderNo = "LAST"
	r.Details = append(r.Details, detail)
	if !errors.Is(ValidateBatchRemit(r), ErrInput) {
		t.Fatal("request total cannot be represented in acknowledgement")
	}
}

func TestBatchRequestTotalAmount(t *testing.T) {
	r := batchFixture()
	r.Details[0].PaidAmount = "0.01"
	if total, err := r.TotalAmount(); err != nil || total != "2.01" {
		t.Error("cent precision", total, err)
	}
	r.Details[0].PaidAmount = "0.001"
	if total, err := r.TotalAmount(); total != "" || !errors.Is(err, ErrInput) {
		t.Error("invalid amount before approval")
	}
}
