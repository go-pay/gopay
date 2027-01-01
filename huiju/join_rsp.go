package huiju

import (
	"bytes"
	"encoding/json"
	"strings"
)

type Common struct {
	R0Version string `json:"r0_Version" form:"r0_Version"`
	Hmac      string `json:"hmac" form:"hmac"`
}

func (r *Common) GetHmac() string {
	return r.Hmac
}

type UniPayApiResponse struct {
	R1MerchantNo       string         `json:"r1_MerchantNo" form:"r1_MerchantNo"`
	R2OrderNo          string         `json:"r2_OrderNo" form:"r2_OrderNo"`
	R3Amount           string         `json:"r3_Amount" form:"r3_Amount"`
	R4Cur              string         `json:"r4_Cur" form:"r4_Cur"`
	R5Mp               string         `json:"r5_Mp" form:"r5_Mp"`
	R6FrpCode          string         `json:"r6_FrpCode" form:"r6_FrpCode"`
	R7TrxNo            string         `json:"r7_TrxNo" form:"r7_TrxNo"`
	R8MerchantBankCode string         `json:"r8_MerchantBankCode" form:"r8_MerchantBankCode"`
	R9SubMerchantNo    string         `json:"r9_SubMerchantNo" form:"r9_SubMerchantNo"`
	RaCode             StringOrNumber `json:"ra_Code" form:"ra_Code"`
	RbCodeMsg          string         `json:"rb_CodeMsg" form:"rb_CodeMsg"`
	RcResult           string         `json:"rc_Result" form:"rc_Result"`
	RdPic              string         `json:"rd_Pic" form:"rd_Pic"`
	Hmac               string         `json:"hmac" form:"hmac"`
}

// Processing reports an order that still needs inquiry. Use on the verified
// result of UniPayApi. Processing does not prove payment or authorize a retry.
func (r *UniPayApiResponse) Processing() bool {
	return r != nil && prepayProcessingCode(string(r.RaCode))
}

// Rejected reports an explicit rejection of this signed prepayment only.
// Code 101 has no fixed cause. Any platform transaction or launch information
// requires inquiry even if a rejection code is present.
func (r *UniPayApiResponse) Rejected() bool {
	return r != nil && r.R7TrxNo == "" && r.RcResult == "" && r.RdPic == "" && prepayRejectionCode(string(r.RaCode))
}

type JoinNotifyRequest struct {
	R1MerchantNo  string `json:"r1_MerchantNo" form:"r1_MerchantNo"`
	R2OrderNo     string `json:"r2_OrderNo" form:"r2_OrderNo"`
	R3Amount      string `json:"r3_Amount" form:"r3_Amount"`
	R4Cur         string `json:"r4_Cur" form:"r4_Cur"`
	R5Mp          string `json:"r5_Mp" form:"r5_Mp"`
	R6Status      string `json:"r6_Status" form:"r6_Status"`
	R7TrxNo       string `json:"r7_TrxNo" form:"r7_TrxNo"`
	R8BankOrderNo string `json:"r8_BankOrderNo" form:"r8_BankOrderNo"`
	R9BankTrxNo   string `json:"r9_BankTrxNo" form:"r9_BankTrxNo"`
	RaPayTime     string `json:"ra_PayTime" form:"ra_PayTime"`
	RbDealTime    string `json:"rb_DealTime" form:"rb_DealTime"`
	RcBankCode    string `json:"rc_BankCode" form:"rc_BankCode"`
	Hmac          string `json:"hmac" form:"hmac"`
}

type RefundResponse struct {
	R1MerchantNo    string      `json:"r1_MerchantNo" form:"r1_MerchantNo"`
	R2OrderNo       string      `json:"r2_OrderNo" form:"r2_OrderNo"`
	R3RefundOrderNo string      `json:"r3_RefundOrderNo" form:"r3_RefundOrderNo"`
	R4RefundAmount  string      `json:"r4_RefundAmount" form:"r4_RefundAmount"`
	RaStatus        string      `json:"ra_Status" form:"ra_Status"`
	RbCode          json.Number `json:"rb_Code" form:"rb_Code"`
	RcCodeMsg       string      `json:"rc_CodeMsg" form:"rc_CodeMsg"`
	Hmac            string      `json:"hmac" form:"hmac"`
}

func (r *RefundResponse) Success() bool {
	return r != nil && r.RaStatus == "100" && r.RbCode == "100"
}

type RefundNotifyResponse struct {
	R1MerchantNo         string      `json:"r1_MerchantNo" form:"r1_MerchantNo"`
	R2OrderNo            string      `json:"r2_OrderNo" form:"r2_OrderNo"`
	R3RefundOrderNo      string      `json:"r3_RefundOrderNo" form:"r3_RefundOrderNo"` //商户业务平台生成的退款订单号
	R4RefundAmount       json.Number `json:"r4_RefundAmount" form:"r4_RefundAmount"`
	R5RefundTrxNo        string      `json:"r5_RefundTrxNo" form:"r5_RefundTrxNo"` //汇聚系统生成的系统退款流水号
	R6RefundCompleteTime string      `json:"r6_RefundCompleteTime" form:"r6_RefundCompleteTime"`
	R7RefundWay          string      `json:"r7_RefundWay" form:"r7_RefundWay"`
	R8ReceiveAccountNo   string      `json:"r8_ReceiveAccountNo" form:"r8_ReceiveAccountNo"`
	RaStatus             string      `json:"ra_Status" form:"ra_Status"`
	RbCode               string      `json:"rb_Code" form:"rb_Code"`
	RcCodeMsg            string      `json:"rc_CodeMsg" form:"rc_CodeMsg"`
	RDMarketRefAmount    string      `json:"rd_MarketRefAmount" form:"rd_MarketRefAmount"`
	RefundDiscountAmount string      `json:"rf_RefundDiscountAmount" form:"rf_RefundDiscountAmount"`
	REFundsAccount       string      `json:"re_FundsAccount" form:"re_FundsAccount"`
	Common
}

func (r *RefundNotifyResponse) BuildVerifyString() string {
	var sb bytes.Buffer
	sb.WriteString(r.R0Version)
	sb.WriteString(r.R1MerchantNo)
	sb.WriteString(r.R2OrderNo)
	sb.WriteString(r.R3RefundOrderNo)
	sb.WriteString(r.R4RefundAmount.String())
	sb.WriteString(r.R5RefundTrxNo)
	sb.WriteString(r.R6RefundCompleteTime)
	sb.WriteString(r.R7RefundWay)
	sb.WriteString(r.R8ReceiveAccountNo)
	sb.WriteString(r.RaStatus)
	sb.WriteString(r.RbCode)
	sb.WriteString(r.RcCodeMsg)
	sb.WriteString(r.RDMarketRefAmount)
	sb.WriteString(r.REFundsAccount)
	sb.WriteString(r.RefundDiscountAmount)
	return sb.String()
}

type StringOrNumber string

func (sn *StringOrNumber) UnmarshalJSON(b []byte) error {
	var value FlexString
	if err := value.UnmarshalJSON(b); err != nil {
		return err
	}
	*sn = StringOrNumber(value)
	return nil
}

// ====== 新增：payment 顶层响应与结构化 Data ======
// 顶层响应（包含状态与 data 原文）
type PaymentTop struct {
	StatusCode int             `json:"statusCode" form:"statusCode"`
	Message    string          `json:"message" form:"message"`
	Data       json.RawMessage `json:"data" form:"data"`
}

// SinglePay 提交返回
type SinglePayData struct {
	StatusCode      int    `json:"statusCode" form:"statusCode"`
	Message         string `json:"message" form:"message"`
	ErrorCode       string `json:"errorCode,omitempty" form:"errorCode"`
	ErrorDesc       string `json:"errorDesc,omitempty" form:"errorDesc"`
	UserNo          string `json:"userNo" form:"userNo"`
	MerchantOrderNo string `json:"merchantOrderNo" form:"merchantOrderNo"`
	Hmac            string `json:"hmac" form:"hmac"`
}

// SinglePayQueryData 保留 105 号接口 status、paidAmount 和 fee 的数字或字符串原文。
type SinglePayQueryData struct {
	StatusCode           int        `json:"statusCode" form:"statusCode"`
	Message              string     `json:"message" form:"message"`
	Status               FlexString `json:"status,omitempty" form:"status"`
	ErrorCode            string     `json:"errorCode,omitempty" form:"errorCode"`
	ErrorDesc            string     `json:"errorDesc,omitempty" form:"errorDesc"`
	UserNo               string     `json:"userNo" form:"userNo"`
	MerchantOrderNo      string     `json:"merchantOrderNo" form:"merchantOrderNo"`
	PlatformSerialNo     string     `json:"platformSerialNo,omitempty" form:"platformSerialNo"`
	ReceiverAccountNoEnc string     `json:"receiverAccountNoEnc,omitempty" form:"receiverAccountNoEnc"`
	ReceiverNameEnc      string     `json:"receiverNameEnc,omitempty" form:"receiverNameEnc"`
	PaidAmount           FlexString `json:"paidAmount,omitempty" form:"paidAmount"`
	Fee                  FlexString `json:"fee,omitempty" form:"fee"`
	Hmac                 string     `json:"hmac" form:"hmac"`
}

// BatchPay 提交返回
type BatchPayData struct {
	StatusCode         int    `json:"statusCode" form:"statusCode"`
	Message            string `json:"message" form:"message"`
	Status             string `json:"status,omitempty" form:"status"`
	ErrorCode          string `json:"errorCode,omitempty" form:"errorCode"`
	ErrorDesc          string `json:"errorDesc,omitempty" form:"errorDesc"`
	UserNo             string `json:"userNo" form:"userNo"`
	MerchantBatchNo    string `json:"merchantBatchNo" form:"merchantBatchNo"`
	AcceptSuccessCount string `json:"acceptSuccessCount,omitempty" form:"acceptSuccessCount"`
	AcceptFailCount    string `json:"acceptFailCount,omitempty" form:"acceptFailCount"`
	RequestCount       string `json:"requestCount" form:"requestCount"`
	RequestAmount      string `json:"requestAmount" form:"requestAmount"`
	Hmac               string `json:"hmac" form:"hmac"`
}

// BatchPayQuery 批量查询返回
type BatchPayQueryData struct {
	StatusCode      int             `json:"statusCode" form:"statusCode"`
	Message         string          `json:"message" form:"message"`
	Status          string          `json:"status" form:"status"`
	ErrorCode       string          `json:"errorCode,omitempty" form:"errorCode"`
	ErrorDesc       string          `json:"errorDesc,omitempty" form:"errorDesc"`
	UserNo          string          `json:"userNo" form:"userNo"`
	MerchantBatchNo string          `json:"merchantBatchNo" form:"merchantBatchNo"`
	PlatformBatchNo string          `json:"platformBatchNo,omitempty" form:"platformBatchNo"`
	SuccessCount    string          `json:"successCount" form:"successCount"`
	SuccessAmount   string          `json:"successAmount" form:"successAmount"`
	FailCount       string          `json:"failCount" form:"failCount"`
	FailAmount      string          `json:"failAmount" form:"failAmount"`
	ProcessCount    string          `json:"processCount" form:"processCount"`
	ProcessAmount   string          `json:"processAmount" form:"processAmount"`
	RequestCount    string          `json:"requestCount" form:"requestCount"`
	RequestAmount   string          `json:"requestAmount" form:"requestAmount"`
	FeeSum          string          `json:"feeSum,omitempty" form:"feeSum"`
	BatchList       json.RawMessage `json:"batchList,omitempty" form:"batchList"`
	Hmac            string          `json:"hmac" form:"hmac"`
}

// AccountBalance 可取余额
type AccountBalanceData struct {
	StatusCode                int    `json:"statusCode" form:"statusCode"`
	Message                   string `json:"message" form:"message"`
	UserNo                    string `json:"userNo" form:"userNo"`
	UserName                  string `json:"userName,omitempty" form:"userName"`
	Currency                  string `json:"currency" form:"currency"`
	UseAbleSettAmount         string `json:"useAbleSettAmount,omitempty" form:"useAbleSettAmount"`
	AvailableSettAmountFrozen string `json:"availableSettAmountFrozen,omitempty" form:"availableSettAmountFrozen"`
	ErrorCode                 string `json:"errorCode,omitempty" form:"errorCode"`
	ErrorDesc                 string `json:"errorDesc,omitempty" form:"errorDesc"`
	Hmac                      string `json:"hmac" form:"hmac"`
}

// Advance 垫资查询
type AdvanceData struct {
	StatusCode           int    `json:"statusCode" form:"statusCode"`
	Message              string `json:"message" form:"message"`
	UserNo               string `json:"userNo" form:"userNo"`
	UserName             string `json:"userName" form:"userName"`
	Currency             string `json:"currency" form:"currency"`
	UseAbleAdvanceAmount string `json:"useAbleAdvanceAmount,omitempty" form:"useAbleAdvanceAmount"`
	CurrentAdvanceAmount string `json:"currentAdvanceAmount" form:"currentAdvanceAmount"`
	UsedAdvanceAmount    string `json:"usedAdvanceAmount" form:"usedAdvanceAmount"`
	AdvanceFrozenAmount  string `json:"advanceFrozenAmount" form:"advanceFrozenAmount"`
	Hmac                 string `json:"hmac" form:"hmac"`
}

type Notify struct {
	R1MerchantNo     string     `json:"r1_MerchantNo" form:"r1_MerchantNo"`
	R2OrderNo        string     `json:"r2_OrderNo" form:"r2_OrderNo"`
	R3Amount         JSONString `json:"r3_Amount" form:"r3_Amount"`
	R4Cur            string     `json:"r4_Cur" form:"r4_Cur"`
	R5Mp             string     `json:"r5_Mp" form:"r5_Mp"`
	R6_Status        JSONString `json:"r6_Status" form:"r6_Status"`
	R7TrxNo          string     `json:"r7_TrxNo" form:"r7_TrxNo"`
	R8BankOrderNo    string     `json:"r8_BankOrderNo" form:"r8_BankOrderNo"`
	R9BankTrxNo      string     `json:"r9_BankTrxNo" form:"r9_BankTrxNo"`
	RaPayTime        string     `json:"ra_PayTime" form:"ra_PayTime"`
	RbDealTime       string     `json:"rb_DealTime" form:"rb_DealTime"`
	RcBankCode       string     `json:"rc_BankCode" form:"rc_BankCode"`
	RdOpenId         string     `json:"rd_OpenId" form:"rd_OpenId"`
	ReDiscountAmount string     `json:"re_DiscountAmount" form:"re_DiscountAmount"`
	RhCardType       string     `json:"rh_cardType" form:"rh_cardType"`
	RjFee            string     `json:"rj_Fee" form:"rj_Fee"`
	RkFrpCode        string     `json:"rk_FrpCode" form:"rk_FrpCode"`
	RlContractId     string     `json:"rl_ContractId" form:"rl_ContractId"`
	RmSpecialInfo    string     `json:"rm_SpecialInfo" form:"rm_SpecialInfo"`
	RoSettleAmount   string     `json:"ro_SettleAmount" form:"ro_SettleAmount"`
	Common
}

// UpstreamTradeNo 返回银行/钱包返回的交易流水，不使用支付平台生成的 r8_BankOrderNo。
func (r *Notify) UpstreamTradeNo() string {
	if r == nil {
		return ""
	}
	return strings.TrimSpace(r.R9BankTrxNo)
}

func (r *Notify) BuildVerifyString() string {
	var sb bytes.Buffer
	sb.WriteString(r.R0Version)
	sb.WriteString(r.R1MerchantNo)
	sb.WriteString(r.R2OrderNo)
	sb.WriteString(string(r.R3Amount))
	sb.WriteString(r.R4Cur)
	sb.WriteString(r.R5Mp)
	sb.WriteString(string(r.R6_Status))
	sb.WriteString(r.R7TrxNo)
	sb.WriteString(r.R8BankOrderNo)
	sb.WriteString(r.R9BankTrxNo)
	sb.WriteString(r.RaPayTime)
	sb.WriteString(r.RbDealTime)
	sb.WriteString(r.RcBankCode)
	sb.WriteString(r.RdOpenId)
	sb.WriteString(r.ReDiscountAmount)
	sb.WriteString(r.RhCardType)
	sb.WriteString(r.RjFee)
	sb.WriteString(r.RkFrpCode)
	sb.WriteString(r.RlContractId)
	sb.WriteString(r.RmSpecialInfo)
	sb.WriteString(r.RoSettleAmount)
	return sb.String()
}

// LegacyPayoutNotify 是旧单笔代付的签名通知。到账前还须核对商户和原始付款资料。
type LegacyPayoutNotify struct {
	Status            JSONString `json:"status" form:"status"`
	ErrorCode         string     `json:"errorCode" form:"errorCode"`
	ErrorCodeDesc     string     `json:"errorCodeDesc" form:"errorCodeDesc"`
	UserNo            string     `json:"userNo" form:"userNo"`
	TradeMerchantNo   string     `json:"tradeMerchantNo" form:"tradeMerchantNo"`
	MerchantOrderNo   string     `json:"merchantOrderNo" form:"merchantOrderNo"`
	PlatformSerialNo  string     `json:"platformSerialNo" form:"platformSerialNo"`
	ReceiverAccountNo string     `json:"receiverAccountNoEnc" form:"receiverAccountNoEnc"`
	ReceiverName      string     `json:"receiverNameEnc" form:"receiverNameEnc"`
	PaidAmount        JSONString `json:"paidAmount" form:"paidAmount"`
	Fee               JSONString `json:"fee" form:"fee"`
	Common
}

func (r *LegacyPayoutNotify) BuildVerifyString() string {
	var sb bytes.Buffer
	sb.WriteString(string(r.Status))
	sb.WriteString(r.ErrorCode)
	sb.WriteString(r.ErrorCodeDesc)
	sb.WriteString(r.UserNo)
	sb.WriteString(r.TradeMerchantNo)
	sb.WriteString(r.MerchantOrderNo)
	sb.WriteString(r.PlatformSerialNo)
	sb.WriteString(r.ReceiverAccountNo)
	sb.WriteString(r.ReceiverName)
	sb.WriteString(string(r.PaidAmount))
	sb.WriteString(string(r.Fee))
	return sb.String()
}

type JSONString string

func (s *JSONString) UnmarshalJSON(b []byte) error {
	return (*FlexString)(s).UnmarshalJSON(b)
}
