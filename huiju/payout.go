package huiju

import (
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-pay/gopay"
	"github.com/go-pay/gopay/internal/paywire"
)

var legacyNumber = regexp.MustCompile(`^[a-zA-Z0-9]{12,25}$`)

const (
	batchHeader  = "userNo productCode merchantBatchNo requestCount requestAmount requestTime callbackUrl firstProductCode"
	detailFields = "userNo tradeMerchantNo merchantOrderNo receiverAccountNoEnc receiverNameEnc receiverAccountType receiverBankChannelNo paidAmount currency isChecked paidDesc paidUse"
	singleFields = "userNo tradeMerchantNo productCode requestTime merchantOrderNo receiverAccountNoEnc receiverNameEnc receiverAccountType receiverBankChannelNo paidAmount currency isChecked paidDesc paidUse callbackUrl firstProductCode"
)

func checkFields(m BodyMap, allowed string) error {
	for k, v := range m {
		if !slices.Contains(strings.Fields(allowed), k) {
			return ErrInput
		}
		switch v.(type) {
		case string, json.Number, int, int64, uint, uint64:
		default:
			return ErrInput
		}
	}
	return nil
}

func (c *JoinClient) preparePayout(b BodyMap, fields string) (BodyMap, error) {
	if c == nil || c.apiKey == "" || c.MerchantNo == "" {
		return nil, ErrInput
	}
	if err := c.context().Err(); err != nil {
		return nil, err
	}
	if b == nil {
		b = BodyMap{}
	}
	v := maps.Clone(b)
	if checkFields(v, fields) != nil || v.Get("userNo") != "" && v.Get("userNo") != c.MerchantNo {
		return nil, ErrInput
	}
	v.Set("userNo", c.MerchantNo)
	return v, nil
}

func checkPayoutDetail(v BodyMap) error {
	for _, k := range strings.Fields("merchantOrderNo receiverAccountNoEnc receiverNameEnc receiverAccountType paidAmount currency isChecked paidDesc paidUse") {
		if strings.TrimSpace(v.Get(k)) == "" {
			return ErrInput
		}
	}
	if !legacyNumber.MatchString(v.Get("merchantOrderNo")) || utf8.RuneCountInString(v.Get("paidDesc")) > 30 || v.Get("currency") != "201" || v.Get("isChecked") != "201" && v.Get("isChecked") != "202" || !requestAmount.MatchString(v.Get("paidAmount")) || aggregateCents(v.Get("paidAmount")) == "" {
		return ErrInput
	}
	switch v.Get("receiverAccountType") {
	case "201":
	case "204":
		if v.Get("receiverBankChannelNo") == "" {
			return ErrInput
		}
	default:
		return ErrInput
	}
	return nil
}

func checkPayoutHeader(v BodyMap) error {
	if v.Get("productCode") == "" {
		return ErrInput
	}
	if v.Get("requestTime") == "" {
		v.Set("requestTime", time.Now().In(time.FixedZone("CST", 8*3600)).Format(TimeLayout))
	}
	if _, err := time.Parse(TimeLayout, v.Get("requestTime")); err != nil {
		return ErrInput
	}
	if callback := v.Get("callbackUrl"); callback != "" && !validOrderURL(callback) {
		return ErrInput
	}
	return nil
}

// payLegacy checks the gateway signature and the merchant/order or batch
// before releasing the wire response. statusCode is not the transfer status.
func (c *JoinClient) payLegacy(kind, endpoint string, b BodyMap, source string) ([]byte, error) {
	raw, _, err := c.legacyPayment(kind, endpoint, b, source)
	return raw, err
}

func (c *JoinClient) legacyPayment(kind, endpoint string, b BodyMap, source string) ([]byte, *legacyPayment, error) {
	b.Set("hmac", md5Upper(source+c.apiKey))
	raw, err := c.postJSON(c.url(endpoint), b)
	if err != nil {
		return nil, nil, err
	}
	r, ok, _, err := signedPayment(raw, kind, c.apiKey)
	if err != nil {
		return nil, nil, err
	}
	if !ok {
		return nil, nil, gopay.VerifySignatureErr
	}
	if r.data["userNo"] != c.MerchantNo {
		return nil, nil, ErrIdentity
	}
	for _, name := range []string{"merchantOrderNo", "merchantBatchNo"} {
		if b.Get(name) != "" && r.data[name] != b.Get(name) {
			return nil, nil, ErrIdentity
		}
	}
	return raw, r, nil
}

func (c *JoinClient) SinglePay(b BodyMap) ([]byte, error) {
	v, err := c.preparePayout(b, singleFields)
	if err != nil {
		return nil, err
	}
	if checkPayoutHeader(v) != nil || checkPayoutDetail(v) != nil {
		return nil, ErrInput
	}
	r := BuildSinglePayReq(v, c.MerchantNo)
	return c.payLegacy("single", joinURL_SinglePay, r.ToBodyMap(), r.SignString())
}

func (c *JoinClient) SinglePayQuery(b BodyMap) ([]byte, error) {
	v, err := c.preparePayout(b, "userNo merchantOrderNo")
	if err != nil {
		return nil, err
	}
	if !legacyNumber.MatchString(v.Get("merchantOrderNo")) {
		return nil, ErrInput
	}
	r := BuildSinglePayQueryReq(v, c.MerchantNo)
	return c.payLegacy("single_query", joinURL_SinglePayQuery, r.ToBodyMap(), r.SignString())
}

// BatchPay enforces the detail order, positive integral cents, exact
// request count, total and distinct merchant order numbers before submission.
func (c *JoinClient) BatchPay(b BodyMap) ([]byte, error) {
	if b == nil {
		return nil, ErrInput
	}
	header := maps.Clone(b)
	delete(header, "details")
	v, err := c.preparePayout(header, batchHeader)
	if err != nil {
		return nil, err
	}
	if checkPayoutHeader(v) != nil || !legacyNumber.MatchString(v.Get("merchantBatchNo")) || !requestAmount.MatchString(v.Get("requestAmount")) {
		return nil, ErrInput
	}
	raw, err := json.Marshal(b["details"])
	if err != nil || len(raw) > maxGatewayBody {
		return nil, ErrInput
	}
	var rows []BodyMap
	d := json.NewDecoder(strings.NewReader(string(raw)))
	d.UseNumber()
	if d.Decode(&rows) != nil || len(rows) == 0 || strconv.Itoa(len(rows)) != v.Get("requestCount") {
		return nil, ErrInput
	}
	var source strings.Builder
	for _, k := range strings.Fields(batchHeader) {
		source.WriteString(v.Get(k))
	}
	total, err := strconv.ParseUint(aggregateCents(v.Get("requestAmount")), 10, 64)
	if err != nil {
		return nil, ErrInput
	}
	seen := map[string]bool{}
	for i, row := range rows {
		detail, err := c.preparePayout(row, detailFields)
		if err != nil || checkPayoutDetail(detail) != nil || seen[detail.Get("merchantOrderNo")] {
			return nil, ErrInput
		}
		seen[detail.Get("merchantOrderNo")] = true
		cents, err := strconv.ParseUint(aggregateCents(detail.Get("paidAmount")), 10, 64)
		if err != nil || cents > total {
			return nil, ErrInput
		}
		total -= cents
		for _, k := range strings.Fields(detailFields) {
			source.WriteString(detail.Get(k))
		}
		rows[i] = detail
	}
	if total != 0 {
		return nil, ErrInput
	}
	v.Set("details", rows)
	return c.payLegacy("batch", joinURL_BatchPay, v, source.String())
}
func (c *JoinClient) BatchPayQuery(b BodyMap) ([]byte, error) {
	v, err := c.preparePayout(b, "userNo merchantBatchNo")
	if err != nil {
		return nil, err
	}
	if !legacyNumber.MatchString(v.Get("merchantBatchNo")) {
		return nil, ErrInput
	}
	return c.payLegacy("batch_query", joinURL_BatchPayQuery, v, c.MerchantNo+v.Get("merchantBatchNo"))
}
func (c *JoinClient) AccountBalanceQuery(b BodyMap) ([]byte, error) {
	v, err := c.preparePayout(b, "userNo")
	if err != nil {
		return nil, err
	}
	return c.payLegacy("account", joinURL_AccountBalanceQuery, v, c.MerchantNo)
}
func (c *JoinClient) AdvanceQuery(b BodyMap) ([]byte, error) {
	v, err := c.preparePayout(b, "userNo")
	if err != nil {
		return nil, err
	}
	return c.payLegacy("advance", joinURL_AdvanceQuery, v, c.MerchantNo)
}

// VerifyLegacyPayoutNotify 验证旧代付通知签名和基本身份。按完整原指令核对使用 VerifyLegacyPayoutNotifyDetail。
func (c *JoinClient) VerifyLegacyPayoutNotify(raw []byte) (*LegacyPayoutNotify, error) {
	n, _, err := c.legacyPayoutNotify(raw)
	return n, err
}

func (c *JoinClient) legacyPayoutNotify(raw []byte) (*LegacyPayoutNotify, map[string]any, error) {
	if c == nil || c.apiKey == "" {
		return nil, nil, ErrInput
	}
	var fields map[string]any
	if err := paywire.DecodeObject(raw, maxGatewayBody, &fields); err != nil {
		return nil, nil, err
	}
	var n LegacyPayoutNotify
	if err := json.Unmarshal(raw, &n); err != nil {
		return nil, nil, paywire.ErrMessage
	}
	// encoding/json 会接受大小写不同的字段名；身份字段须按签名表原名出现。
	if fields["userNo"] != n.UserNo || fields["merchantOrderNo"] != n.MerchantOrderNo || fields["hmac"] != n.Hmac {
		return nil, nil, ErrIdentity
	}
	if ok, _ := Verify(&n, c.apiKey); !ok {
		return nil, nil, gopay.VerifySignatureErr
	}
	if n.UserNo != c.MerchantNo || !legacyNumber.MatchString(n.MerchantOrderNo) || aggregateCents(string(n.PaidAmount)) == "" {
		return nil, nil, ErrIdentity
	}
	switch n.Status {
	case "205":
		if n.ErrorCode != "" {
			return nil, nil, ErrIdentity
		}
	case "204", "208":
		if unresolvedRemit(n.ErrorCode) {
			return nil, nil, ErrIdentity
		}
	default:
		return nil, nil, ErrIdentity
	}
	return &n, fields, nil
}
