package huiju

import (
	"context"
	"crypto"
	"crypto/md5"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/go-pay/gopay"
)

func batchFixture() BatchRemitRequest {
	return BatchRemitRequest{MerchantBatchNo: "BATCH_1", Details: []BatchRemitDetail{
		{MerchantOrderNo: "ORDER1", ReceiverAccountNo: "account-A", ReceiverName: "holder-A", ReceiverAccountType: "201", PaidAmount: "1.00", IsChecked: "201", PaidDesc: "货款", PaidUse: "204"},
		{MerchantOrderNo: "ORDER2", ReceiverAccountNo: "account-B", ReceiverName: "holder-B", ReceiverAccountType: "204", ReceiverBankChannelNo: "BRANCH", PaidAmount: "2.00", IsChecked: "202", PaidDesc: "说明", PaidUse: "201", TradeMerchantNo: "CHILD"},
	}}
}

const batchAck = `{"merchant_batch_no":"BATCH_1","status":"201","request_count":2,"request_amount":"3.00","accept_count":2,"accept_amount":"3.00"}`

// V2.0.1 §4.3.5 的通知没有查询才有的 process_count 和 process_amount。
func batchReply(t *testing.T, f *fixtureGateway, notify bool, change func(map[string]any, []map[string]any)) []byte {
	t.Helper()
	key := strings.Repeat("a", 16)
	enc, err := RsaEncryptPKCS1(key, &f.m.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	var rows []map[string]any
	for i, d := range batchFixture().Details {
		account, err := AesECBEncrypt(d.ReceiverAccountNo, key)
		if err != nil {
			t.Fatal(err)
		}
		name, err := AesECBEncrypt(d.ReceiverName, key)
		if err != nil {
			t.Fatal(err)
		}
		row := map[string]any{"status": "205", "merchant_order_no": d.MerchantOrderNo, "trade_merchant_no": d.TradeMerchantNo,
			"platform_serial_no": "P" + d.MerchantOrderNo, "paid_amount": d.PaidAmount, "fee": "0.10", "receiver_account_no": account, "receiver_name": name,
			"complete_time": "2026-01-02 03:04:05"}
		if i == 1 {
			row["status"] = "204"
			row["err_code"] = "300002008"
		}
		rows = append(rows, row)
	}
	slices.Reverse(rows)
	var data = map[string]any{"merchant_batch_no": "BATCH_1", "batch_status": "203", "platform_batch_no": "PB",
		"request_count": 2, "request_amount": "3.00", "accept_count": 2, "accept_amount": "3.00", "success_count": 1, "success_amount": "1.00",
		"fail_count": 1, "fail_amount": "2.00", "fee_sum": "0.20", "details": rows}
	var extra = map[string]string{"sec_key": enc}
	if !notify {
		data["process_count"] = 0
		data["process_amount"] = "0.00"
		extra["resp_code"] = "SUCCESS"
	}
	if change != nil {
		change(data, rows)
	}
	b, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	return f.sign(t, string(b), extra)
}

func batchTransport(t *testing.T, f *fixtureGateway, method string, reply []byte) *FastpayClient {
	t.Helper()
	calls := 0
	c, err := f.client.WithTransport(queryFixtureTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		var env map[string]string
		if r.Method != "POST" || r.URL.Path != "/remit" || json.NewDecoder(r.Body).Decode(&env) != nil || env["method"] != method || env["version"] != "2.0" || env["mch_no"] != "M" || len(env["rand_str"]) != 32 || env["sign_type"] != "2" {
			t.Fatal("unexpected envelope")
		}
		var fields []string
		for k, v := range env {
			if k != "sign" && k != "sec_key" {
				fields = append(fields, k+"="+v)
			}
		}
		slices.Sort(fields)
		sum := md5.Sum([]byte(strings.Join(fields, "&")))
		sig, err := base64.StdEncoding.DecodeString(env["sign"])
		if err != nil || rsa.VerifyPKCS1v15(&f.m.PublicKey, crypto.MD5, sum[:], sig) != nil {
			t.Fatal("invalid client signature")
		}
		if method == "pay.batchPayQuery" {
			if env["sec_key"] != "" || env["data"] != `{"merchant_batch_no":"BATCH_1"}` {
				t.Fatal("query should contain only the batch number")
			}
		} else {
			var req struct {
				Product string              `json:"product_code"`
				Batch   string              `json:"merchant_batch_no"`
				Rows    []map[string]string `json:"details"`
			}
			if json.Unmarshal([]byte(env["data"]), &req) != nil || req.Product != "BANK_PAY_DAILY_ORDER" || req.Batch != "BATCH_1" || len(req.Rows) != 2 {
				t.Fatal("invalid batch data")
			}
			key, err := RsaDecryptPKCS1(env["sec_key"], f.p)
			if err != nil || len(key) != 16 {
				t.Fatal("invalid session key")
			}
			for i, want := range batchFixture().Details {
				row := req.Rows[i]
				account, e1 := AesECBDecrypt(row["receiver_account_no"], key)
				name, e2 := AesECBDecrypt(row["receiver_name"], key)
				if e1 != nil || e2 != nil || account != want.ReceiverAccountNo || name != want.ReceiverName || row["merchant_order_no"] != want.MerchantOrderNo || row["is_checked"] != want.IsChecked || row["paid_amount"] != want.PaidAmount || strings.Contains(env["data"], want.ReceiverName) || strings.Contains(env["data"], want.ReceiverAccountNo) {
					t.Fatal("wrong order, encrypted fields or review decision")
				}
			}
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(reply))), Request: r}, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if calls != 1 {
			t.Errorf("got %d provider calls", calls)
		}
	})
	return c
}

func TestBatchRemitProtocol(t *testing.T) {
	f := newFixtureGateway(t)
	original := batchFixture()
	keyless := *f.client
	keyless.security = basicFastpaySecurity{keyless.security}
	local := *f.client
	local.priv, local.platformPub, local.security = f.m, &f.p.PublicKey, nil
	f.client = &local
	c := batchTransport(t, f, "pay.batchPay", f.sign(t, batchAck, map[string]string{"resp_code": "SUCCESS"}))
	ack, err := c.SubmitBatchRemit(t.Context(), original)
	if err != nil || ack == nil || ack.SubmitStatus != "201" || ack.RequestCount != "2" || ack.AcceptAmount != "3.00" {
		t.Fatal("submission", err)
	}
	if !slices.Equal(original.Details, batchFixture().Details) {
		t.Fatal("mutated input")
	}
	if _, err := keyless.SubmitBatchRemit(t.Context(), original); !errors.Is(err, ErrInput) {
		t.Fatal("signer without batch support was accepted")
	}
	response := batchReply(t, f, false, nil)
	queryClient := batchTransport(t, f, "pay.batchPayQuery", response)
	result, err := queryClient.QueryBatchRemit(t.Context(), "BATCH_1")
	if err != nil || result.Status != "203" || len(result.Details) != 2 || result.Details[0].Status != "204" || result.Details[1].Status != "205" {
		t.Fatal("batch query", err)
	}
	n, err := queryClient.VerifyBatchRemitNotify(t.Context(), batchReply(t, f, true, nil), "BATCH_1")
	if err != nil || n.Status != "203" || n.ProcessAmount != "" {
		t.Fatal("batch notice", err)
	}
	if _, err = queryClient.VerifyBatchRemitNotify(t.Context(), response, "BATCH_1"); err == nil {
		t.Error("synchronous response accepted as callback")
	}
	if _, err = queryClient.VerifyBatchRemitNotify(t.Context(), batchReply(t, f, true, nil), "OTHER"); !errors.Is(err, ErrIdentity) {
		t.Error("other batch accepted")
	}
}

func TestBatchRemitRejectsWrongAcknowledgement(t *testing.T) {
	f := newFixtureGateway(t)
	local := *f.client
	local.priv, local.platformPub, local.security = f.m, &f.p.PublicKey, nil
	f.client = &local
	for _, change := range [][2]string{{"status", "batch_status"}, {"BATCH_1", "OTHER"}, {"201", "203"}, {`"request_count":2`, `"request_count":1`}, {`"accept_count":2`, `"accept_count":3`}, {`"accept_amount":"3.00"`, `"accept_amount":"3.01"`}, {`"request_amount":"3.00"`, `"request_amount":"0.03"`}, {`"status"`, `"batch_status":"203","status"`}} {
		bad := strings.Replace(batchAck, change[0], change[1], 1)
		if bad == batchAck {
			t.Fatal("unchanged test case")
		}
		c := batchTransport(t, f, "pay.batchPay", f.sign(t, bad, map[string]string{"resp_code": "SUCCESS"}))
		if r, err := c.SubmitBatchRemit(t.Context(), batchFixture()); err == nil || r != nil {
			t.Errorf("invalid signed acknowledgement accepted for %s", change[0])
		}
	}
}

func TestBatchRemitSignedContradictions(t *testing.T) {
	f := newFixtureGateway(t)
	for i, change := range []func(map[string]any, []map[string]any){
		func(m map[string]any, _ []map[string]any) { m["details"] = []any{} },
		func(m map[string]any, _ []map[string]any) { m["batch_status"] = "202" },
		func(m map[string]any, _ []map[string]any) { m["success_count"] = 2 },
		func(m map[string]any, _ []map[string]any) { m["accept_amount"] = "4.00" },
		func(m map[string]any, _ []map[string]any) { m["process_amount"] = "1.00" },
		func(m map[string]any, _ []map[string]any) { m["success_amount"] = "0.01" },
		func(_ map[string]any, d []map[string]any) { d[0]["status"] = "203" },
		func(_ map[string]any, d []map[string]any) { d[0]["merchant_order_no"] = "ORDER1" },
		func(_ map[string]any, d []map[string]any) { d[0]["paid_amount"] = "2.001" },
		func(_ map[string]any, d []map[string]any) { d[0]["platform_serial_no"] = "" },
		func(_ map[string]any, d []map[string]any) { d[0]["receiver_name"] = "" },
	} {
		if r, err := f.client.VerifyBatchRemitNotify(t.Context(), batchReply(t, f, true, change), "BATCH_1"); err == nil || r != nil {
			t.Errorf("inconsistent batch notice accepted case %d", i)
		}
	}
	bad := batchReply(t, f, true, nil)
	if r, err := f.client.VerifyBatchRemitNotify(t.Context(), []byte(strings.Replace(string(bad), "ORDER1", "ORDER9", 1)), "BATCH_1"); r != nil || !errors.Is(err, gopay.VerifySignatureErr) {
		t.Error("tampering accepted")
	}
}

func TestBatchRemitRejectsInvalidInputBeforeIO(t *testing.T) {
	for i, change := range []func(*BatchRemitRequest){
		func(x *BatchRemitRequest) { x.Details = nil },
		func(x *BatchRemitRequest) { x.Details = make([]BatchRemitDetail, 201) },
		func(x *BatchRemitRequest) { x.Details[0].PaidAmount = "0.00" },
		func(x *BatchRemitRequest) { x.Details[0].PaidAmount = "10000000000.00" },
		func(x *BatchRemitRequest) { x.Details[0].PaidDesc = "" },
		func(x *BatchRemitRequest) { x.Details[0].IsChecked = "" },
		func(x *BatchRemitRequest) { x.Details[0].TradeMerchantNo = strings.Repeat("M", 16) },
		func(x *BatchRemitRequest) { x.Details[0].MerchantOrderNo = "ORDER2" },
		func(x *BatchRemitRequest) { x.Details[1].ReceiverBankChannelNo = "" },
		func(x *BatchRemitRequest) { x.FirstProductCode = "BANK_PAY_MAT_ENDOW" },
		func(x *BatchRemitRequest) { x.CallbackURL = "http://example.invalid" },
	} {
		req := batchFixture()
		change(&req)
		if req.validate() == nil {
			t.Errorf("invalid batch passed validation case %d", i)
		}
	}
	f := newFixtureGateway(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := f.client.SubmitBatchRemit(ctx, batchFixture()); !errors.Is(err, context.Canceled) {
		t.Errorf("wrong cancellation error %v", err)
	}
}
