# 汇付支付

`huifu` 包封装汇付天下 BSPay JSON envelope 协议。GoPay 自己负责 HTTP 传输、响应大小限制、原始 `data` 验签和回调处理。官方 `bspay-go-sdk v1.0.36` 提供产品常量和生成请求类型。客户端在初始化时解析密钥，RSA 使用 Go 标准库，SM2 使用与该版本相同的 `gmsm` 库。签验和传输不调用官方 SDK 的全局日志及 `http.DefaultClient`。

## 初始化

```go
client, err := huifu.NewClient(huifu.Config{
    IsProd:                true,
    ProductID:             productID,
    SysID:                 systemID,
    HuifuID:               huifuID,
    RsaMerchantPrivateKey: merchantPrivateKey,
    RsaHuifuPublicKey:     huifuPublicKey,
    HTTPClient: &http.Client{
        Timeout: 30 * time.Second,
    },
})
if err != nil {
    return err
}
```

`BaseURL` 可以覆盖默认生产或联调地址。生产环境应使用 HTTPS。RSA 是默认模式。商户明确开通国密协议时，设置 `SignType` 为 `huifu.SignTypeSM2`，并提供 `Sm2MerchantPrivateKey` 和 `Sm2HuifuPublicKey`。SM2 接收 BSPay 的 Base64 PKCS#8 未加密私钥和 Base64 PKIX 公钥，请求头携带 `signType: SM2`。密钥格式错误时 `NewClient` 直接返回错误。

RSA 支持单个 PEM、DER 或 Base64 DER，商户私钥可为 PKCS#1 或 PKCS#8，平台公钥可为 PKIX、PKCS#1 或已确认来源的固定证书。读取证书公钥不等于验证信任链。离线回归用独立的临时商户密钥和平台密钥与汇付官方 SDK 双向验证。

`SysID` 是签约系统号，渠道商场景下它与交易商户号可能不同。`HuifuID` 可显式绑定一个交易商户。配置后，请求和签名内回显的 `huifu_id` 必须与它一致。未配置时，通用交易请求会按本次 `huifu_id` 核对回显，通知默认按 `SysID` 核对。渠道商接收通知时，从本地已保存的商户配置选择客户端，不能用通知自报的商户号设置预期值。

自定义 `BaseURL` 只允许 HTTPS、无用户信息、无查询串和无片段的网关地址，测试可以使用回环 HTTP。请求路径必须是不含查询串和路径穿越的固定 API 路径。响应如果回传 `sys_id` 或 `product_id`，GoPay 会绑定当前客户端身份，跨商户或跨产品的签名回包会被拒绝。

`SetHttpClient` 和 `WithHttpClient` 可以为不同产品设置独立网络策略。请求遵循调用方的 context 和更短的超时，超时上限为 60 秒。每次只发一次，不跟随重定向，成功响应体最大 4 MiB。非 200 响应仅返回 `*huifu.HTTPError` 的状态码，网络和读取错误不会附带地址或报文。可用 `errors.Is` 判断 `context.Canceled` 和 `context.DeadlineExceeded`。

## 分开构造请求和校验响应

默认按 BSPay Go SDK 校验同步 `data` 原文。需要使用汇付 V2 指南的字段排序时，在初始化配置中显式指定 `ResponseSignMode: huifu.ResponseSignSorted`。该选项不改变通知原文。参见[验签模式与原文](huifu_protocols.md#原始-json-验签)。

`BuildRequest(ctx, path, request)` 返回带签名的 `*http.Request`，不发送网络请求。`VerifyResponse(raw)` 接收 HTTP 200 的完整原始 JSON。`VerifyResponseFor(request, raw)` 和 `Execute` 还会核对商户、请求日期、请求流水、原单字段、`trans_amt` 和 `ord_amt` 的同名回显。接口未返回某字段时，通用方法不会凭空补足证据。需要自有网络层时，请保留请求上下文、体积上限和禁止重试及重定向的策略。常规调用优先使用下方的产品方法或 `Execute`。

- 结构体、`gopay.BodyMap` 和 JSON 对象均经独立副本生成签名，单个请求上限 4 MiB。
- `ExtendInfos` 可以补充通知地址、产品参数等字段。重复键、大小写别名、覆盖已有字段和从扩展字段注入商户号、金额或签名会在发送前返回错误。
- 官方 V3 退款和 V2 关单结构只有 `OrgReqDate`，请在 `ExtendInfos` 里传 `org_req_seq_id` 或 `org_hf_seq_id`。不要混用多种原单定位键。
- 响应优先验证收到的原文。兼容 BSPay 的 HTML 转义时只还原 JSON 内实际转义的 `<`、`>`、`&`，保留字符串内的字面反斜杠。

## 聚合支付、查单和退款

```go
result, err := client.JSPay(ctx, huifu.JSPayRequest{
    ReqDate:   "20261228",
    ReqSeqId:  orderNo,
    HuifuId:   huifuID,
    GoodsDesc: "测试商品",
    TradeType: "ALIPAY",
    TransAmt:  "0.01",
    ExtendInfos: map[string]interface{}{
        "notify_url": notifyURL,
    },
})
```

同一套 API 提供以下独立入口

* `JSPay`，微信、支付宝等聚合支付下单
* `ScanpayQuery`，按原请求日期、请求流水号或汇付流水查单
* `ScanpayRefund` 和 `ScanpayRefundQuery`，退款申请和退款查询
* `ScanpayClose`，关闭尚未完成的扫码订单
* `OnlinePaymentQuery`，网银或快捷产品查单

`Response.DataRaw` 保存服务端返回的原始 `data` JSON。`Response.Data` 使用 `json.Number` 保留数字的字面量，例如 `1.230` 不会被转换为 `1.23`。业务推进前应检查 `Response.IsAccepted()`、订单状态、金额、原支付流水和商户号。

网络超时或受理状态不明确时，不能盲目重发支付、退款或关单。应使用原请求号查单，并由业务层决定后续状态。

## 用户开户与业务开通

`IndividualBasicData(ctx, IndividualBasicDataRequest)` 提交个人用户基本资料，`BusiOpen(ctx, BusiOpenRequest)` 为已有用户开通业务。两者使用不同的请求流水。开通时，`HuifuId` 指向已开户的用户，`UpperHuifuId` 指向上级渠道商或商户，系统号保留在外层 `sys_id`。配置了 `Config.HuifuID` 的客户端只允许操作该身份。

按[官方用户业务开通示例](https://github.com/huifurepo/bspay-go-sdk/blob/v1.0.36/ut/demo/V2UserBusiOpenRequestDemo/v2_user_busi_open_request_demo.go)传递选用产品的参数。结算卡信息通过 `ExtendInfos["card_info"]` 传入 JSON 字符串。不要把卡号、证件号平铺到请求顶层或写入日志。签约人、结算配置、电子回单等条件以签约产品为准。只在验签成功后读取 `Response.Data`，还需核对业务码和所申请业务的回执。

## V4 聚合交易

```go
bm := make(gopay.BodyMap)
bm.Set("huifu_id", huifuID).
    Set("req_date", orderDate).
    Set("req_seq_id", orderNo).
    Set("goods_desc", "测试商品").
    Set("trade_type", "A_NATIVE").
    Set("trans_amt", "0.01")

// 离线校验可在初始化密钥前完成。
if err := huifu.ValidateTradeRequest(huifu.V4TradePaymentCreatePath, bm); err != nil {
    return err
}
result, err := client.V4TradePaymentCreate(ctx, bm)
if err != nil {
    return err
}
// 保存结果，并在需要确认交易状态时使用原支付日期和流水查询。
query, err := client.V4ScanpayQuery(ctx, gopay.BodyMap{
    "huifu_id": huifuID, "req_date": orderDate, "req_seq_id": orderNo,
})
```

`ScanpayOrder` 保存 `HuifuID`、`ReqDate`、`ReqSeqID`、可选的 `HFSeqID` 和 `Amount`。调用 `V4ScanpayQueryDetail(ctx, original)` 或 `V4ScanpayRefundQueryDetail(ctx, original)` 只向平台发送商户、日期及原请求号，预期金额和平台流水用于本地比对。退款查询中的日期和流水均指本次退款。如果平台省略退款日期，只有与已保存的全局退款流水一致时才可通过明细校验。证据不完整时返回错误。需要查看原始业务响应时，可使用不带 `Detail` 的方法。

支付、退款和关单的请求号含义不同。具体路径、查询参数、渠道条件和时序图见[汇付交易版本矩阵](huifu_protocols.md#聚合交易版本)。旧的 `JSPay`、`ScanpayQuery` 和退款结构体方法保留原版本，不自动升级。

## 出金查证

`V2SettlementEncashment` 从指定账户取现到已绑定卡，`V2SettlementSurrogate` 代发至指定银行卡。两者都有独立的请求校验和签名构造方法，按[取现与银行卡代发手册](huifu_settlement.md)选择产品。

`V2SettlementQuery(ctx, original)` 核对银行卡代发或取现。`VerifySettlementNotify` 与 `VerifySettlementFormNotify` 分别处理 JSON 和表单，支持仅加载平台公钥的 `NewVerifier`。处理结果先看 `IsReversed()`，再看 `IsSuccess()`。原平台流水、商户绑定和退汇规则见[出金手册](huifu_settlement.md)。

## 子账户余额与 DM 额度

~~~go
balances, err := client.V2AccountBalanceQuery(ctx, huifu.BalanceRequest{
    HuifuID: merchant, ReqDate: requestDate, ReqSeqID: requestNo,
})
if err != nil {
    return err
}
// 逐行检查 balances.Accounts，Current 与 Last 可能只有一组。
~~~

使用 `client.V2DMAmountQuery(ctx, merchant, acctID)` 单独查询基本户或现金户的剩余 DM 取现额度。空账户号表示查默认基本户。两种结果不可相加，字段表与版本见[余额查询](huifu_protocols.md#余额查询)。

## 快捷支付和绑卡

[卡基快捷流程](huifu_quickpay.md)说明用户号、绑卡号、短信申请和确认的关系。优先使用 `V3QuickpaySmsSend`、`VerifyQuickpaySMS` 和 `V3QuickpayPay`，以原交易日期、请求流水、商户、用户、绑卡标识和金额核对签名回执。查单使用 `V2QuickpayQueryDetail`。

原 `QuickpayFrontpay` 走托管页，`QuickpaySmsSend`、`QuickpayPay` 是 BSPay 生成模型的直接调用。`WithholdPay` 使用已绑卡的用户和卡令牌发起代扣，独立于代扣绑卡申请。直接调用不自动核对上一步的凭据。`OnekeyCardbind`、`WithholdApply`、`WithholdPageGet`、`WithholdQuery`、`BindCardinfoQuery`、`BankQuery`、`QuickbuckleApply`、`QuickbuckleConfirm`、`QuickbuckleUnbind` 和 `QuickbuckleQuery` 分别支持一键绑卡、代扣绑卡页面、代扣查询、银行列表、快捷绑卡、解绑和用户绑卡查询。模型由 GoPay 导出，无需接入方直接调用汇付依赖库。按各产品协议处理卡要素的单独加密，切勿打印银行卡、绑卡凭证或验证码。

## 回调验签

交易 `notify_url` 的 JSON 正文用 `VerifyCallback`，表单正文用 `VerifyFormCallback`。表单入口只解码一次，限制为 1 MiB。请传入原始 POST 正文，不要合并 URL 参数。两种入口都验证 `resp_data` 的原文和签名内商户号。独立的事件 Webhook 使用另一套终端密钥与协议，不能混用。

```go
verifier, err := huifu.NewVerifier(huifu.Config{
    SysID: systemID, ProductID: productID, HuifuID: huifuID,
    RsaHuifuPublicKey: huifuPublicKey,
})
if err != nil {
    return err
}
notify, err := verifier.VerifyCallback(rawBody)
if err != nil {
    return err
}
if notify.IsPaySuccess() {
    // 业务层继续核对订单号、金额、原请求日期和本地幂等状态。
}
```

`NewVerifier` 只读取身份、签名类型和平台公钥，不需要商户私钥，不暴露构造请求和网络操作。RSA 和 SM2 均支持。已有完整客户端可直接调用同名验签方法。

先对验签返回的通知调用 `notify.CheckPayment(original)` 核对已保存的支付记录。`IsPaySuccess` 只判断签名内的业务响应码和 `trans_stat=S`。外层 `resp_code`（例如 `10000`）只作诊断。支付、退款和解冻通知应使用独立入口，并核对本地保存的订单信息。聚合支付通知在业务已可靠接收后按协议返回 `RECV_ORD_ID_` 拼接原请求流水号，SDK 不代发确认。

如果业务已经从外层回调中取出了原始 `resp_data` 和 `sign`，可以直接调用 `VerifyDataSignature`。不要把 `resp_data` 解析成 `map[string]any` 后重新序列化再验签。

## 状态边界

SDK 只负责汇付协议和证据校验。它不负责以下业务语义

* 订单、充值、退款或提现的数据库状态机
* 回调幂等、入账和资金账本
* 自动重试、查单调度和风控决策
* 商户密钥的持久化和部署权限

业务侧应保存原请求日期、请求流水号、汇付商户号、金额和产品类型，并以验签后的响应或回调作为状态证据。
