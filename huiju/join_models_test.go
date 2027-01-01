package huiju

import (
	"encoding/json"
	"testing"
)

func TestLegacySinglePayOptionalFields(t *testing.T) {
	m := BodyMap{"tradeMerchantNo": "A", "productCode": "B", "requestTime": "C", "merchantOrderNo": "D",
		"receiverAccountNoEnc": "E", "receiverNameEnc": "F", "receiverAccountType": "G", "receiverBankChannelNo": "H",
		"paidAmount": "1.00", "currency": "201", "isChecked": "201", "paidDesc": "I", "paidUse": "J",
		"callbackUrl": "K", "firstProductCode": "L"}
	r := BuildSinglePayReq(m, "M")
	if r.SignString() != "MABCDEFGH1.00201201IJKL" || len(r.ToBodyMap()) != len(m)+1 {
		t.Fatal("wrong signed field order")
	}
	for k, v := range m {
		if r.ToBodyMap()[k] != v {
			t.Errorf("missing field %s", k)
		}
	}
	if _, ok := m["userNo"]; ok {
		t.Error("caller data mutated")
	}
	q := BuildSinglePayQueryReq(m, "M")
	if q.SignString() != "MD" || q.ToBodyMap().Get("userNo") != "M" {
		t.Fatal("missing query merchant")
	}
	if BuildSinglePayQueryReq(r.ToBodyMap(), "other") != q || BuildSinglePayReq(r.ToBodyMap(), "other") != r {
		t.Fatal("explicit merchant replaced")
	}
}

func TestLegacyNoticeSignedFieldOrder(t *testing.T) {
	n := Notify{
		Common:       Common{R0Version: "2.6", Hmac: "not part of the message"},
		R1MerchantNo: "A", R2OrderNo: "B", R3Amount: "3.00", R4Cur: "1", R5Mp: "C", R6_Status: "100",
		R7TrxNo: "D", R8BankOrderNo: "E", R9BankTrxNo: " F ", RaPayTime: "G", RbDealTime: "H", RcBankCode: "I", RdOpenId: "J",
		ReDiscountAmount: "K", RhCardType: "L", RjFee: "M", RkFrpCode: "N", RlContractId: "O", RmSpecialInfo: "P", RoSettleAmount: "Q",
	}
	if n.BuildVerifyString() != "2.6AB3.001C100DE F GHIJKLMNOPQ" || n.UpstreamTradeNo() != "F" || (*Notify)(nil).UpstreamTradeNo() != "" {
		t.Fatal("wallet identity or signed notice changed")
	}
	r := RefundNotifyResponse{
		Common: Common{R0Version: "2.4", Hmac: "signature"}, R1MerchantNo: "A", R2OrderNo: "B", R3RefundOrderNo: "C",
		R4RefundAmount: json.Number("1.00"), R5RefundTrxNo: "D", R6RefundCompleteTime: "E", R7RefundWay: "F",
		R8ReceiveAccountNo: "G", RaStatus: "100", RbCode: "100", RcCodeMsg: "H", RDMarketRefAmount: "I", REFundsAccount: "J", RefundDiscountAmount: "K",
	}
	if r.BuildVerifyString() != "2.4ABC1.00DEFG100100HIJK" {
		t.Fatal("refund signed fields changed")
	}
}

func TestLegacyScalarPreservesSignedText(t *testing.T) {
	v := StringOrNumber("before")
	if err := v.UnmarshalJSON([]byte("false")); err == nil || v != "before" {
		t.Fatal("boolean accepted")
	}
	if err := v.UnmarshalJSON([]byte("123456789012345678.00")); err != nil || v != "123456789012345678.00" {
		t.Fatal("numeric literal changed")
	}
	f := FlexString("before")
	if err := f.UnmarshalJSON([]byte("\"unfinished")); err == nil || f != "before" {
		t.Fatal("incomplete string accepted")
	}
}
