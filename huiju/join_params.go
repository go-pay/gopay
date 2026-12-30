package huiju

import (
	"bytes"
	"sort"
	"strings"
)

var legacyUniPayRequestFields = []string{
	"p0_Version", "p1_MerchantNo", "p2_OrderNo", "p3_Amount", "p4_Cur", "p5_ProductName", "p6_ProductDesc", "p7_Mp", "p8_ReturnUrl", "p9_NotifyUrl",
	"q1_FrpCode", "q2_MerchantBankCode", "q4_IsShowPic", "q5_OpenId", "q6_AuthCode", "q7_AppId", "q8_TerminalNo", "q9_TransactionModel", "qa_TradeMerchantNo",
	"qb_buyerId", "qh_HbFqNum", "qi_FqSellerPercen", "qj_DJPlan", "qk_DisablePayModel", "ql_TerminalIp", "qm_ContractId", "qn_SpecialInfo",
}

var legacyOrderQueryResponseFields = []string{
	"r0_Version", "r1_MerchantNo", "r2_OrderNo", "r3_Amount", "r4_Cur", "r5_Mp", "r6_Status", "r7_TrxNo", "r8_BankOrderNo", "r9_BankTrxNo",
	"ra_PayTime", "rb_DealTime", "rc_BankCode", "rd_OpenId", "re_DiscountAmount", "rh_cardType", "rj_Fee", "rk_FrpCode", "rl_ContractId", "rm_SpecialInfo", "ro_SettleAmount",
}

var legacyRefundResponseFields = []string{
	"r0_Version", "r1_MerchantNo", "r2_OrderNo", "r3_RefundOrderNo", "r4_RefundAmount", "ra_Status", "rb_Code", "rc_CodeMsg",
}

var legacyRefundQueryResponseFields = []string{
	"r0_Version", "r1_MerchantNo", "r2_OrderNo", "r3_RefundOrderNo", "r4_RefundAmount", "r5_RefundTrxNo", "r6_RefundCompleteTime", "r7_RefundWay", "r8_ReceiveAccountNo",
	"ra_Status", "rb_Code", "rc_CodeMsg", "rd_MarketRefAmount", "re_FundsAccount", "rf_RefundDiscountAmount",
}

func buildUniPayReqSignString(params BodyMap) string {
	var builder strings.Builder
	for _, field := range legacyUniPayRequestFields {
		builder.WriteString(params.Get(field))
	}
	return builder.String()
}

func buildUniPayReqSign(params BodyMap, apiKey string) string {
	return md5Upper(buildUniPayReqSignString(params) + apiKey)
}

// 获取根据Key排序后的请求参数字符串
func SortJoinSignParams(apiKey string, body BodyMap) string {
	keyList := make([]string, 0)
	for k := range body {
		keyList = append(keyList, k)
	}
	sort.Strings(keyList)
	buffer := new(bytes.Buffer)
	for _, k := range keyList {
		buffer.WriteString(body.Get(k))
	}
	buffer.WriteString(apiKey)
	return buffer.String()
}
