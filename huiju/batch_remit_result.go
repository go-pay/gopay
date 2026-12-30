package huiju

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/go-pay/gopay/internal/paywire"
)

// V2.0.1 §4.3.4 的 status 是提交受理状态。§4.3.5 和 §4.4.3 的
// batch_status 是批次状态。两者即便取值相同也不能互相补齐。
func parseBatchRemitResult(r *FastpayResp, batchNo, method string) (*BatchRemitResult, error) {
	if r == nil {
		return nil, ErrInput
	}
	if r.BizCode != "JS000000" || method != "" && !r.AcceptOK() {
		return nil, &RemitError{r.RespCode, r.BizCode}
	}
	var envelope map[string]json.RawMessage
	if json.Unmarshal([]byte(r.Raw), &envelope) != nil {
		return nil, paywire.ErrMessage
	}
	if v := envelope["version"]; v != nil && rawJSONToString(v) != "2.0" {
		return nil, ErrIdentity
	}
	if method == "" {
		if envelope["resp_code"] != nil || r.Method != "" && r.Method != MethodBatchRemit {
			return nil, ErrIdentity
		}
	} else if r.Method != "" && r.Method != method {
		return nil, ErrIdentity
	}
	var result BatchRemitResult
	if err := paywire.DecodeObject([]byte(r.DataRaw), maxGatewayBody, &result); err != nil {
		return nil, err
	}
	if result.MerchantBatchNo != batchNo || r.Data["merchant_batch_no"] != batchNo {
		return nil, ErrIdentity
	}
	for key := range r.Data {
		if key != strings.ToLower(key) {
			return nil, ErrIdentity
		}
	}
	if rows, ok := r.Data["details"].([]any); ok {
		for _, row := range rows {
			detail, ok := row.(map[string]any)
			if !ok {
				return nil, ErrIdentity
			}
			for key := range detail {
				if strings.ToLower(key) != key {
					return nil, ErrIdentity
				}
			}
		}
	}
	if method == MethodBatchRemit {
		for _, field := range strings.Fields("batch_status details platform_batch_no fee_sum success_count success_amount fail_count fail_amount process_count process_amount") {
			if _, ok := r.Data[field]; ok {
				return nil, ErrIdentity
			}
		}
		return &result, nil
	}
	if _, present := r.Data["status"]; present || result.Status == "" {
		return nil, ErrIdentity
	}
	if method == "" {
		for _, k := range []string{"process_count", "process_amount"} {
			if _, ok := r.Data[k]; ok {
				return nil, ErrIdentity
			}
		}
	}
	if result.Status == "204" {
		if method != MethodBatchRemitQuery || !emptyBatch(&result) {
			return nil, ErrIdentity
		}
		return &result, nil
	}
	if _, ok := r.Data["fee_sum"]; ok && result.FeeSum == "" {
		return nil, ErrIdentity
	}
	if !sealedValue(rawJSONToString(envelope["sec_key"])) {
		return nil, ErrIdentity
	}
	if err := validateBatchRemitResult(&result, method == ""); err != nil {
		return nil, err
	}
	return &result, nil
}

// 204 仅在查询时表示批次不存在。不能同时带已受理的金额、平台批次或付款明细。
func emptyBatch(r *BatchRemitResult) bool {
	if r.PlatformBatchNo != "" || len(r.Details) != 0 {
		return false
	}
	for _, v := range []FlexString{r.RequestCount, r.AcceptCount, r.SuccessCount, r.FailCount, r.ProcessCount} {
		if v != "" && v != "0" {
			return false
		}
	}
	for _, v := range []FlexString{r.RequestAmount, r.AcceptAmount, r.SuccessAmount, r.FailAmount, r.ProcessAmount, r.FeeSum} {
		if v != "" && v != "0" && v != "0.0" && v != "0.00" {
			return false
		}
	}
	return true
}

func validateBatchRemitAcknowledgement(result *BatchRemitResult, req BatchRemitRequest) error {
	if result == nil || result.Status != "" || result.SubmitStatus != "201" && result.SubmitStatus != "204" {
		return ErrIdentity
	}
	submitted, err := batchTotals(result.RequestCount, result.RequestAmount, 12)
	if err != nil || submitted.count != len(req.Details) {
		return ErrIdentity
	}
	expected, err := batchRemitRequestAmount(req)
	if err != nil || submitted.cents != expected {
		return ErrIdentity
	}
	accepted, err := batchTotals(result.AcceptCount, result.AcceptAmount, 12)
	if err != nil || result.SubmitStatus == "201" && accepted != submitted || result.SubmitStatus == "204" && accepted != (batchTotal{}) {
		return ErrIdentity
	}
	return nil
}

type batchTotal struct {
	count int
	cents int64
}

func batchTotals(count, amount FlexString, digits int) (batchTotal, error) {
	s := count.String()
	if len(s) == 0 || len(s) > 3 {
		return batchTotal{}, ErrIdentity
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 || n > 200 || strconv.Itoa(n) != s {
		return batchTotal{}, ErrIdentity
	}
	cents, err := batchAmount(amount, digits)
	if err != nil || cents < int64(n) || n == 0 && cents != 0 {
		return batchTotal{}, ErrIdentity
	}
	return batchTotal{n, cents}, nil
}

func batchAmount(v FlexString, digits int) (int64, error) {
	s := v.String()
	whole, _, _ := strings.Cut(s, ".")
	if len(whole) > digits || len(whole) > 1 && whole[0] == '0' || !aggregateYuan.MatchString(s) {
		return 0, ErrIdentity
	}
	cents := aggregateCents(s)
	if cents == "" {
		return 0, nil
	}
	n, err := strconv.ParseInt(cents, 10, 64)
	if err != nil {
		return 0, ErrIdentity
	}
	return n, nil
}

// TotalAmount 校验整批指令并返回精确到分的元字符串，不进行浮点换算。
func (req BatchRemitRequest) TotalAmount() (string, error) {
	if err := req.validate(); err != nil {
		return "", err
	}
	total, err := batchRemitRequestAmount(req)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%d.%02d", total/100, total%100), nil
}

func batchRemitRequestAmount(req BatchRemitRequest) (int64, error) {
	if len(req.Details) == 0 || len(req.Details) > 200 {
		return 0, ErrInput
	}
	var total int64
	for _, d := range req.Details {
		amount, err := batchAmount(FlexString(d.PaidAmount), 10)
		if err != nil || amount <= 0 {
			return 0, ErrInput
		}
		total += amount
	}
	return total, nil
}

func validateBatchRemitResult(r *BatchRemitResult, notify bool) error {
	if r == nil || len(r.Details) == 0 || len(r.Details) > 200 || !validFastpayText(r.PlatformBatchNo, 30, true) ||
		r.Status != "201" && r.Status != "202" && r.Status != "203" || notify && r.Status != "203" {
		return ErrIdentity
	}
	requested, err := batchTotals(r.RequestCount, r.RequestAmount, 10)
	if err != nil {
		return err
	}
	accepted, err := batchTotals(r.AcceptCount, r.AcceptAmount, 10)
	if err != nil || accepted.count != len(r.Details) || accepted.count > requested.count || accepted.cents > requested.cents ||
		requested.count == accepted.count && requested.cents != accepted.cents ||
		requested.cents-accepted.cents < int64(requested.count-accepted.count) {
		return ErrIdentity
	}
	success, err := batchTotals(r.SuccessCount, r.SuccessAmount, 10)
	if err != nil {
		return err
	}
	failed, err := batchTotals(r.FailCount, r.FailAmount, 10)
	if err != nil {
		return err
	}
	var process batchTotal
	if !notify {
		process, err = batchTotals(r.ProcessCount, r.ProcessAmount, 10)
		if err != nil {
			return err
		}
	}
	if success.count+failed.count+process.count != accepted.count || success.cents+failed.cents+process.cents != accepted.cents ||
		(r.Status == "203") != (process.count == 0) {
		return ErrIdentity
	}
	totals, err := sumBatchDetails(r.Details, notify)
	if err != nil || totals.success != success || totals.failed != failed || totals.process != process {
		return ErrIdentity
	}
	if r.FeeSum != "" {
		fee, err := batchAmount(r.FeeSum, 10)
		if err != nil || totals.fees != fee {
			return ErrIdentity
		}
	}
	return nil
}

type batchDetailTotals struct {
	success, failed, process batchTotal
	fees                     int64
}

func sumBatchDetails(rows []BatchRemitDetailResult, notify bool) (batchDetailTotals, error) {
	seen := make(map[string]bool, len(rows))
	serials := make(map[string]bool, len(rows))
	var totals batchDetailTotals
	for _, row := range rows {
		if !remitDetailOrder.MatchString(row.MerchantOrderNo) || seen[row.MerchantOrderNo] ||
			!validFastpayText(row.PlatformSerialNo, 30, true) || serials[row.PlatformSerialNo] || !validFastpayText(row.TradeMerchantNo, 15, false) ||
			!sealedValue(row.ReceiverAccountNo) || !sealedValue(row.ReceiverName) || !validCompleteTime(row.CompleteTime, notify) {
			return batchDetailTotals{}, ErrIdentity
		}
		seen[row.MerchantOrderNo] = true
		serials[row.PlatformSerialNo] = true
		paid, err := batchAmount(row.PaidAmount, 10)
		if err != nil || paid <= 0 {
			return batchDetailTotals{}, ErrIdentity
		}
		fee, err := batchAmount(row.Fee, 10)
		if err != nil {
			return batchDetailTotals{}, ErrIdentity
		}
		totals.fees += fee
		var total *batchTotal
		switch row.Status {
		case "205":
			if row.ErrorCode != "" {
				return batchDetailTotals{}, ErrIdentity
			}
			total = &totals.success
		case "204", "208":
			if unresolvedRemit(row.ErrorCode) {
				return batchDetailTotals{}, ErrIdentity
			}
			total = &totals.failed
		case "201", "202", "203", "210", "211", "212", "213":
			total = &totals.process
		default:
			return batchDetailTotals{}, ErrIdentity
		}
		total.count++
		total.cents += paid
	}
	return totals, nil
}

func unresolvedRemit(code string) bool {
	return code == "300002011" || code == "300002015" || code == "300003017"
}

func sealedValue(s string) bool {
	if s == "" || strings.ContainsAny(s, "\r\n") {
		return false
	}
	b, err := base64.StdEncoding.Strict().DecodeString(s)
	return err == nil && len(b) > 0 && len(b)%16 == 0
}

func validCompleteTime(value string, required bool) bool {
	if value == "" {
		return !required
	}
	for _, layout := range []string{TimeLayout, "2006-01-0215:04:05"} {
		if t, err := time.Parse(layout, value); err == nil && t.Format(layout) == value {
			return true
		}
	}
	return false
}
