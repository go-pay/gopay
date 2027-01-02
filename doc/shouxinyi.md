# 首信易支付

正确名称是 **首信易支付**，Go 包名为 `shouxinyi`。这个 provider 封装首信易统一收单协议、订单查询、退款、分账模型、单笔代付和异步回调信封。

## 初始化

`utils.ParsePublicKeyFromCert` 支持单个 RSA X.509 证书的 DER、PEM 和 Base64 DER 格式。该方法提取证书公钥，调用方须核对平台证书来源、有效期和轮换计划。裸 RSA 公钥与多证书链不属于这个入口的输入。

```go
client, err := shouxinyi.NewClient(
    merchantID,
    partnerID,
    merchantPrivateKey,
    platformPublicKey,
    "", // 空值使用首信易官方 HTTPS 地址
)
if err != nil {
    return err
}
client.SetHTTPClient(&http.Client{Timeout: 30 * time.Second})
```

私钥和平台公钥以已经解析的 `*rsa.PrivateKey`、`*rsa.PublicKey` 传入。`baseURL` 可用于受控联调环境。生产环境应使用官方 HTTPS 地址，并保持证书校验开启。

`NewClient` 拒绝带查询串、片段、用户信息或路径穿越的网关地址。旧版 `SetBaseURL` 接收非法非空地址后会阻止发送，直到改为有效地址。`ExecuteRequestContext` 只接受固定 API 路径。成功响应在 hmac 验证后绑定商户号和原请求号，拒绝跨商户、跨请求或重复 JSON 字段。平台 `ERROR` 报文可以按协议缺少 hmac，`BusinessError.Verified` 标记是否验签，未验签错误仅供诊断。

需要拆分请求与响应时可分别调用 `BuildRequest(ctx, path, req)` 与 `VerifyResponse(body, encryptKey, requestID, dst)`。前者不发送网络请求，重用同一请求对象时会忽略旧签名，原对象保持不变。后者必须传入本地保存的请求号和响应中唯一的 `encryptKey` 值。仅成功时替换目标对象，遇到错误时不得读取先前的结果作为本次凭证。

商户号和服务商号会进入 HTTP header，初始化和每次请求都会拒绝空白、控制字符、无效 UTF-8 和过长身份值。

## 统一收单、查单和退款

```go
pay := &shouxinyi.PayOrder{
    MerchantId:    merchantID,
    PartnerId:     partnerID,
    RequestId:     orderID,
    OrderAmount:   "1", // 单位为分
    OrderCurrency: "CNY",
    NotifyUrl:     notifyURL,
    CallbackUrl:   returnURL,
    ClientIp:      clientIP,
    ProductDetails: []shouxinyi.ProductDetail{
        {Name: "商品", Quantity: 1, Amount: "1"},
    },
}
if err := shouxinyi.ValidatePay(*pay); err != nil {
    return err
}
response, err := client.Pay(ctx, pay)
if err != nil {
    return err
}
```

统一收单使用整数分，`ProductDetail.Amount` 是单件价格。需要精确校验商品合计时另调 `pay.CheckProductAmount()`，函数会在乘法前检查剩余额度。优惠等场景的金额关系由接入方确认。`payer` 即使为空也会保留，非收银台模式填写签约的 `PaymentModeCode`。传付款码时还要传 `ReportTerminalNo`，客户端 IP 应来自支付用户实际网络。下单超时单位为分钟，允许 1 到 1440。

- `Pay` 返回 `SUCCESS` 表示受理，`REDIRECT` 表示需要调起支付。页面回跳不能确认到账。
- `QueryOrder(ctx, orderID)` 按商户支付请求号查单，`QueryOrderDetail(ctx, orderID, amountFen)` 再核对订单金额。只有查询允许 `INIT`，支付终态为 `SUCCESS`、`FAILED`、`CANCEL`。
- `CancelOrder(ctx, orderID)` 仅请求取消未完成的订单。接口调用成功后仍应核对支付订单的终态。
- 支付完成与计费完成可能各收到一次通知。保留同一交易流水的手续费和可分账信息，不能重复入账。

`ExecuteRequest` 会完成以下步骤

1. 按首信易字段排序规则生成请求签名
2. 生成随机 AES 密钥并用平台公钥加密
3. 使用 AES-ECB/PKCS7 加密请求 JSON
4. 发送 `encryptKey`、商户号、服务商号和加密 body
5. 解密平台响应、验签响应数据并分类业务错误

### 原路退款

```go
refund := &shouxinyi.RefundOrder{
    RequestId: refundID,
    OrderId:   paymentSerialNumber,
    Amount:    "1",
    NotifyUrl: refundNotifyURL,
}
if err := shouxinyi.ValidateRefund(*refund); err != nil {
    return err
}
receipt, err := client.Refund(ctx, refund)
if err != nil {
    return err
}
// 需要确认退款结果时，用已保存的退款请求号和退款金额查询。
detail, err := client.QueryRefundDetail(ctx, refundID, refund.Amount)
```

退款的 `OrderId` 对应原支付的 `serialNumber`，最长 32 位。`RequestId` 是新的退款请求号。退款受理的 `SUCCESS` 不能作为到账凭据。查询用 `QueryRefund` 或 `QueryRefundDetail`，支持 `INIT`、`SUCCESS`、`FAILED`。详见[退款单号和状态](shouxinyi_protocols.md#退款单号和状态)。

归集时使用 `IsCollect="1"` 和 `RefundCollectDetail`。`SPLIT_ACC` 必须提供唯一的 `SubSplitRequestId`，`PLAT_ACC` 和 `WAIT_ACC` 不传该字段。补贴退款使用 `RefundSubsidy="1"` 和可选的 `SubsidyMoney`、`RefundSubsidyDetail`。以上金额均为整数分。

## 账户余额

从客户端调用三个彼此独立的方法，金额均保留原始整数。查询时间按商户约定时区提供。

~~~go
current, err := client.QueryBalance(ctx, shouxinyi.BalanceRequest{
    RequestId: queryID, Currency: "CNY", AccountType: "fundAccount", DateTime: requestTime,
})
if err != nil {
    return err
}
// current.AccountList[0] 分别提供 Balance、AvailableBalance、TransitFund。
~~~

`QueryAccountSnapshot` 查询指定账户日终余额，`QueryTransferBalance` 查询可代付余额。独立发送实时余额请求时使用 `BuildBalanceRequest` 和 `VerifyBalanceResponse`，只在 HTTP 200 后验签原始应答。字段与示例差异见[三类余额查询](shouxinyi_protocols.md#余额查询)。

## 商户账户提现

商户提现到已绑定的结算卡。任意收款人的付款使用[单笔代付](#单笔代付)。下单前保存请求号与金额，近场支付按协议传经营位置。

~~~go
req := shouxinyi.WithdrawOrder{
    RequestId: requestID, WithdrawAmount: "100",
    NotifyUrl: "https://merchant.invalid/withdraw",
}
if err := shouxinyi.ValidateWithdraw(req); err != nil {
    return err
}
// 确认授权后提交一次。
ack, err := client.Withdraw(ctx, &req)
if err != nil {
    return err
}
original := shouxinyi.WithdrawRecord{
    RequestId: requestID, OrderId: ack.OrderId, WithdrawAmount: "100",
}
// 后续按原请求号查询。超时没有取得 ack 时，OrderId 可留空。
result, err := client.QueryWithdrawDetail(ctx, original)
if err != nil {
    return err
}
// 使用 result.WithdrawStatus 区分 SUCCESS、FAIL、INIT 和 REMITING。
~~~

`VerifyWithdrawCallback(body, encryptKey, original)` 只接受终态通知。若原记录中提供了收款人姓名、账号、账户类型或银行编码，SDK 逐项比对，不返回姓名与账号。更多内容见[提现字段、手续费和状态](shouxinyi_protocols.md#商户提现)。

## 单笔代付

```go
result, err := client.SingleTransfer(&shouxinyi.TransferOrder{
    RequestId: orderID,
    Amount:    "100",
    Currency:  "CNY",
    NotifyUrl: notifyURL,
    Payee: shouxinyi.TransferPayee{
        Name:        payeeName,
        BankCardNum: bankCardNo,
    },
})
```

`TransferStatusSuccess` 在提交同步响应中只表示请求已受理。到账状态应以终态异步通知或 `SingleTransferQuery` 为准。SDK 会复制并补充商户身份，不改变调用方传入的 `TransferOrder` 对象。

需要设置调用方 deadline 或取消请求时使用 `SingleTransferContext` 和 `SingleTransferQueryContext`。无 context 的旧方法保留为 background context 包装。

通过 `ValidateTransfer` 离线检查单笔代付。金额必须是 1–18 位正整数分，币种 `CNY`，收款人、收款账户、HTTPS 异步通知地址必填。对公账户另填银行名称。调用 `QueryTransferDetail(ctx, requestID, amount)` 可按原指令核对金额，查询报文只带商户、服务商和请求号。查询允许 `INIT` 和 `REMITING`，终态通知只允许 `SUCCESS`、`FAILED`、`CANCEL`。成功必须有平台流水。详见[离线测试](../shouxinyi/transfer_test.go)。

## 回调验签

首信易回调包含两部分

* HTTP 头 `encryptKey`，使用商户 RSA 私钥解出 AES 密钥
* JSON body 的 `data`，使用 AES-ECB/PKCS7 解出明文 JSON，明文中的 `hmac` 再按首信易规则验签

支付回调用 `VerifyCallback`，代付回调用 `VerifyTransferCallback`。退款回调用 `VerifyRefundCallback(body, encryptKey, refundID, amountFen)`，从已保存的退款记录读取 `refundID` 和 `amountFen`。

如果退款请求号只在密文内，先在独立退款路由上调用 `ParseRefundCallback(body, encryptKey)`。它校验信封、签名、商户和退款终态字段。用返回的 `RequestId` 查找本地原退款，核对原产品、商户、金额、原支付流水和退款流水。退款与代付通知可能使用相同字段，不能只凭通知形状确认退款。缺少必要关联时用 `QueryRefundDetail` 复核。不要把通知自身的金额当作本地预期金额传回验签接口。

```go
payment, err := client.VerifyCallback(rawBody, request.Header.Get("encryptKey"))
if err != nil {
    return err
}
if payment.Status == "SUCCESS" {
    // 业务层继续核对订单号、金额、商户身份和幂等状态。
}

transfer, err := client.VerifyTransferCallback(rawBody, request.Header.Get("encryptKey"))
```

验签成功不会自动入账或更新订单。业务层仍然要核对本地原单、金额、币种、requestId 和当前状态。

## 银行退票

首信易代付和提现都有独立的退票通知。按平台配置的专用地址分流，先从可信记录取得原请求号、平台流水和应退票的分金额。

~~~go
result, err := client.VerifyTransferReturnCallback(body, encryptKey, requestID, serialNumber, amount)
if err != nil {
    return err
}
// result.Status 为 SUCCESS 表示银行退票已确认。按退票处理，不能再记为付款成功。
~~~

提现退票使用 `VerifyWithdrawReturnCallback(body, encryptKey, requestID, orderID, amount)`。这两个入口不会发起付款或退款，独立字段和时序见[退票通知](shouxinyi_protocols.md#银行退票通知)。

## 状态边界

SDK 只负责首信易协议层。它不负责以下业务语义

* 订单、充值、退款或提现的数据库状态机
* 回调幂等、入账和资金账本
* 自动重试、查单调度和风控决策
* 商户密钥的持久化和部署权限

网络结果不明确时，业务层应查询原订单或代付单，不能盲目重新发送可能已经受理的资金请求。
