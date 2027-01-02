# 汇聚支付

`huiju` 包覆盖汇聚支付的聚合支付、退款、查单、关单、云闪付 App、快捷支付、网银、代付和人脸核身协议。各产品协议保留独立方法和客户端，业务可以按需要组合，网络策略也可以按产品隔离。

## 聚合支付

新接入优先使用当前 `tradeRt` 协议。

`ValidateAggregatePrepay(merchantNo, bm)` 使用与渠道请求相同的产品字段检查。使用[聚合下单字段表](huiju_protocols.md#下单产品条件)选择产品码、终端与扩展信息。开票时还可单独调用 [ValidateAggregateInvoice](huiju_invoice.md)。扩展 JSON 按输入原文参与签名。

```go
client, err := huiju.NewClient(merchantNo, apiKey, true)
if err != nil {
    return err
}

client.SetHTTPClient(&http.Client{Timeout: 30 * time.Second})

prepay, err := client.AggregatePrepay(ctx, huiju.BodyMap{
    "p2_OrderNo":     orderNo,
    "p3_Amount":      "0.01",
    "p4_Cur":         "1",
    "p5_ProductName": "测试商品",
    "p6_ProductDesc": "测试描述",
    "p9_NotifyUrl":   notifyURL,
    "q1_FrpCode":     huiju.TradeType_Unionpay_Cashier,
    "qa_TradeMerchantNo": registeredMerchantNo,
})
```

`AggregatePrepay` 使用 V2.6 `tradeRt/uniPay` 入口，返回值只有在平台 HMAC、商户号、订单号、金额、币种和交易类型都匹配时才会交给调用方。`AggregateQuery` 使用当前 `tradeRt/queryOrder` 入口，并强制验证查单响应签名。已有原单时使用 `AggregateQueryDetail(ctx, original)` 和 `VerifyPaymentNotifyDetail(ctx, raw, original)`。`AggregateOrder` 填入商户订单号、原支付金额及已知的 `TrxNo`、`FrpCode`。查询和通知使用各自的签名位置，原金额、交易产品与已保存的流水须分别匹配。

旧商户如果仍使用旧网关，可以继续使用 `UniPayApi`、`QueryOrder` 和 `Refund` 等兼容入口。新代码应明确选择当前 `tradeRt` 方法，避免在同一业务里混淆两套签名规则。

旧 `.action` 入口的签名和响应字段独立于 `tradeRt`。`UniPayApi` 使用文档规定的固定请求字段顺序，`Refund`、`QueryOrder` 和 `QueryRefund` 分别按各自响应字段顺序验签。SDK 只有在响应 HMAC、商户号、原订单号或退款订单号及金额核对通过后才返回金融结果。`OnlinePay` 返回的是网关启动页面，不能作为支付成功凭证。

`UniPayApi` 返回已验签、已核对原单的同步应答。传入 `p7_Mp` 时同时核对 `r5_Mp`。按聚合支付 V2.6.12 附录 7.1，`102` 和 `10083001` 由 `Processing()` 识别为处理中，保留原单查询。`Rejected()` 仅识别明确拒绝且没有平台流水或调起资料的请求。通用失败码 `101`、系统异常、未知码和证据冲突均需查证。不要将 `!Processing()` 或 `!Rejected()` 当成支付成功。

### 旧版支付宝 H5 商品文案

仅在 `UniPayApi` 调用 `/trade/uniPayApi.action` 且 `q1_FrpCode=ALIPAY_H5` 时，SDK 将商品名称 `p5_ProductName` 和描述 `p6_ProductDesc` 中的半角加号 `+` 转成全角 `＋`。例如，传入 `A+B`，网关显示 `A＋B`。这项兼容处理可以避免额外的表单解码把加号变成空格，汇聚文档未将它列为所有产品的通用限制。

调用方传入未做 URL 编码的 UTF-8 文本。SDK 保留原 `BodyMap`，检查名称和描述的 60、300 字符上限，在请求副本上执行替换。签名与表单编码共用同一份字段值。不要在发送前自行转义加号或改写已签名的请求。回传参数、回调地址、其他产品与 `tradeRt` 表单保持原值。查询和通知直接按收到的字段验签。

```mermaid
flowchart LR
    A[原始商品文案] --> B{旧版支付宝 H5 下单}
    B -->|是| C[仅替换商品名和描述中的半角加号]
    B -->|否| D[保留原值]
    C --> E[按协议顺序签名]
    D --> E
    E --> F[表单编码一次并发送]
    F --> G[按应答原值验签]
```

### 聚合请求分步签验

`BuildAggregatePrepayRequest(ctx, bm)` 返回已签名的表单 POST，不会联网。由独立网络服务发送时不跟随重定向、不记录表单、不自动重发。拿到 HTTP 200 后将原始响应和已保存的原下单参数传给 `VerifyAggregatePrepayResponse(ctx, raw, bm)`。这两个方法与一次调用 `AggregatePrepay` 的签名顺序、普通响应核对和云闪付 TN 校验一致。

### 支付宝 H5 直接跳转

`ALIPAY_H5` 的 `MODEL2` 要由前端向网关直接提交表单，没有普通 JSON 应答。调用 `ValidateAlipayH5Form` 离线预检，再用 `AlipayH5Form` 签发表单。`GatewayURL` 是商户配置的目标网关。`Params` 包含签名和原始表单字段，需要经受控页面按 UTF-8 表单编码提交一次。不要拼接 HTML、记录完整表单或将签名材料放入公共响应日志。

~~~mermaid
sequenceDiagram
    participant C as 接入服务
    participant G as GoPay
    participant U as 用户页面
    participant J as 汇聚
    C->>G: ALIPAY_H5 和 MODEL2 原始下单参数
    G-->>C: 签名表单，仅签发
    C-->>U: 按原订单提供一次性支付入口
    U->>J: 向固定地址提交表单
    J-->>U: 交互页面
    J-->>C: 后台支付结果通知
    C->>G: 验签并核对原订单
    C->>G: 按原单查询
    G-->>C: 已查证的支付状态
~~~

`MODEL1`（默认）和 `MODEL3` 仍使用 `AggregatePrepay`。前者返回的 HTML 属于不可信页面内容，后者返回 HTTPS 跳转地址。签发、调起、回跳均不能代替查单或已核对的支付通知。见[三种模式与分步签验测试](../huiju/aggregate_request_test.go)。

## 退款和关单

```go
refund, err := client.AggregateRefund(ctx, orderNo, refundOrderNo, "0.01", "用户申请退款")
refundQuery, err := client.AggregateRefundQuery(ctx, refundOrderNo)
err = client.AggregateClose(ctx, orderNo, huiju.TradeType_Unionpay_Cashier)
```

退款申请的受理结果和最终退款状态分开处理。`AggregateRefundQuery` 用签名查单结果作为最终状态证据。`AggregateClose` 只处理未付款订单，不能用于取消协议支付或退款成功订单。网络超时或受理结果不明确时，业务层应查原订单，不能盲目重发。

### 发货管理资金状态

`QueryFunds(ctx, orderNo)` 保留平台确实返回的字段。`QueryFundsDetail(ctx, orderNo, amount, trxNo)` 要求成功响应包含平台流水、原订单金额和资金状态，已有流水时同时比对。`VerifyUnfreezeNotifyDetail(ctx, raw, orderNo, amount, trxNo)` 验证原支付的解冻通知。平台主动退款通知使用 `VerifyPlatformRefundNotifyDetail(ctx, raw, expected)`，其中 `PlatformRefund` 同时包含原支付号、退款号及两笔金额。

发货管理的 `ra_Status` 或 `r7_OrderStatus` 只表示 `100` 已解冻、`101` 已冻结。普通退款另看退款的状态与返回码。测试见[发货资金字段](../huiju/funds_test.go)。

### 选择单笔退款版本

V2.6.12 第 48 页的申请应答表列出 100 和 101。已有 2.4 兼容样本还覆盖 `ra_Status=102` 与 `rb_Code=100`，只按处理中保留，不能据此确认退款到账。若响应码为 `110`，按系统正忙处理，查原退款号。

退款原始记录使用 `AggregateRefundOrder`。选择与原申请一致的 `Version`，金额为本次退款金额。已经取得汇聚退款流水时提供 `TrxNo`，使用指定资金账户时提供 `FundsAccount`。单笔查询不回显原支付号，`AggregateRefundQueryDetail` 结果中的 `OrderNo` 保持空值。`VerifyRefundNotifyDetail` 必须匹配原支付号。2.3 通知的签名表不包含资金账户，要求核对账户时应使用 2.3 单笔查询。

~~~go
record := huiju.AggregateRefundOrder{
    Version: "2.4", OrderNo: orderNo, RefundNo: refundNo,
    Amount: "0.10", TrxNo: refundTrxNo, FundsAccount: "SETTLED",
}
detail, err := client.AggregateRefundQueryDetail(ctx, record)
if err != nil {
    return err
}
// detail.Status 区分成功、失败和处理中。优惠金额和营销退款金额独立保留。
~~~

申请前可调用 `req.ValidateAmount(originalAmount, refundedAmount)` 复算已知的剩余可退金额，已退金额为空时只核对本次不大于原金额。并发订单仍需由接入方控制退款额度。系统连接超时、系统忙、订单已存在和退款记录不存在等返回码不能作为最终失败证据。参见[原记录查询和通知回归](../huiju/refund_detail_test.go)。

| 操作 | 2.3 | 2.4（默认） |
| --- | --- | --- |
| 提交 `/tradeRt/refund` | `SubmitRefundV23`，需 HTTPS 通知地址 | `SubmitRefund` 或 `AggregateRefund`，通知地址选填 |
| 同步应答 | `r0_Version=2.3`，10 个签名位置 | V2.6.12 表 4-8 标 2.3，同样接受 2.4，10 个位置 |
| 单笔查询 `/tradeRt/queryRefund` | `AggregateRefundQueryV23`，应答 2.3，13 个位置 | `AggregateRefundQuery`，应答 2.4，14 个位置 |
| 退款通知 | `VerifyRefundNotifyV23`，12 个位置 | `VerifyRefundNotify`，15 个位置 |

2.3 以开放平台退款接口 64 和查询接口 177 的历史字段表为依据。2.4 以《汇聚支付聚合支付 API 接口文档 V2.6.12》正文第 34–43 页为依据。请求、同步应答、异步通知各有自己的版本。请按原商户签约和原请求选择方法。遇到超时或版本不符，保留原退款号查证，SDK 不会自动切换版本重发。

* 两版申请都按 `p0_Version → p1_MerchantNo → p2_OrderNo → p3_RefundOrderNo → p4_RefundAmount → p5_RefundReason → p6_NotifyUrl → pa_FundsAccount` 拼值。退款号最多 30 个字符，金额以元为单位且保留两位小数。发货管理订单省略资金账户。
* 查询按 `p0_Version → p1_MerchantNo → p2_RefundOrderNo` 拼值。2.4 应答末尾增加 `rf_RefundDiscountAmount`。2.4 通知在 `rc_CodeMsg` 后增加 `rd_MarketRefAmount`、`re_FundsAccount`、`rf_RefundDiscountAmount`。验签保留金额尾零。
* 申请成功仅代表受理。单笔查询的 `rb_Code=100` 和 `ra_Status=100` 表示渠道报告成功，`102` 表示处理中。状态 `101` 需核对具体失败码。`110`、未查到记录或缺少有效凭证时继续查证。单笔查询不回传原支付单号，网关应按已保存的商户和退款号找到原支付记录，再核对金额、流水。
* [独立报文测试](../huiju/refund_test.go) 覆盖版本错配、重复字段、签名尾零、优惠金额、冲突状态与单次发送。

```mermaid
sequenceDiagram
    participant B as 业务
    participant G as 支付网关
    participant S as 签验服务
    participant J as 汇聚
    B->>G: 提供原商户、原单、退款号、冻结金额和协议版本
    G->>S: 请求签名
    S-->>G: 签名
    G->>J: 提交一次退款
    alt 收到同步应答
        J-->>G: 返回受理结果
        G->>S: 按同步应答字段验签
    else 网络中断或结果未知
        G-->>B: 保留原退款号待核对
    end
    opt 收到退款通知
        J->>G: 发送异步通知
        G->>S: 按通知版本验签
        G->>B: 核对原单并幂等保存
        B-->>G: 保存成功
        G-->>J: success
    end
    opt 需要查证
        G->>J: 按原退款号和原版本查询
        J-->>G: 返回单笔退款状态
        G->>S: 按查询应答字段验签
        G->>B: 提交已核对的查询结果
    end
```

### 按原支付单查询所有退款

`/tradeRt/queryRefundInfo` 用于对账。它和按退款号查询的 `/tradeRt/queryRefund` 有不同的入参和应答。选择与商户协议一致的入口，只发一次。

| 入口 | 请求字段（按签名顺序） | 依据 |
| --- | --- | --- |
| `QueryRefundInfo(ctx, orderNo)` | `p0_Version=2.3`、`p1_MerchantNo`、`p2_OrderNo` | [官方协议矩阵](https://github.com/Joinpay-Official/hj-payment-skills/blob/233220248e8d2d77ef74b7e8565d421c6c6d5c38/hj-payment-integration/shared-rules/protocol-version-matrix.md) |
| `QueryRefundInfoWithoutVersion(ctx, orderNo)` | `p1_MerchantNo`、`p2_OrderNo` | [官方 Go 示例](https://github.com/Joinpay-Official/hj-payment-skills/blob/233220248e8d2d77ef74b7e8565d421c6c6d5c38/hj-joinpay-aggregation-base/references/示例代码/Go/SDK工具类/joinpay_client.go) |

```go
info, err := client.QueryRefundInfo(ctx, orderNo)
if err != nil {
    return err
}
if info.Code != "100" {
    // 20090022 表示没有退款记录。保留返回码，不据此补发退款。
    return errors.New("未取得可核对的退款明细")
}
if !info.MatchesOrderAmount(originalYuan) {
    return errors.New("退款汇总与原支付金额不符")
}
// info.Records 保留原始顺序。单笔退款的最终状态另查退款号。
```

按[官方 Java 示例](https://github.com/Joinpay-Official/hj-payment-skills/blob/233220248e8d2d77ef74b7e8565d421c6c6d5c38/hj-joinpay-aggregation-base/references/示例代码/Java/5-退款信息查询/QueryRefundInfoExample.java)与[聚合签名规则](https://github.com/Joinpay-Official/hj-payment-skills/blob/233220248e8d2d77ef74b7e8565d421c6c6d5c38/hj-joinpay-pay-shared-base/protocol/signing-rules.md)整理，按 `r0_Version`（如有）、`r1_MerchantNo`、`r2_OrderNo`、`r3_OrderAmount`、`r4_MarketAmount`、`r5_RemainOrderAmount`、`r6_RemainMarketAmount`、`r7_RefundInfo`、`rb_Code`、`rc_CodeMsg` 的值拼接验签。原单金额与剩余可退本金分别核对，营销金与剩余营销金成对校验。未回传的版本、金额或状态不从本地补造。

**验证范围**　V2.6.12 没有本接口的完整明细表。以上是按公开资料实现的两个明确请求格式和严格应答格式，尚需用签约商户的脱敏平台样本或沙箱交叉验证。SDK 只接受字符串形式的 `r7_RefundInfo`，签名通过后才解析数组。明细以 `[]gopay.BodyMap` 保留，数字类型为 `json.Number`。不假定行字段含义，不把汇总当作某笔退款的成功证明。详见[签名、金额与原单测试](../huiju/refund_info_test.go)。

## 聚合通知

V2.6.12 的收款、退款、资金解冻、平台退款分别调用 VerifyPaymentNotify、VerifyRefundNotify、VerifyUnfreezeNotify、VerifyPlatformRefundNotify。传入原始 GET 查询串（不含问号）、POST 表单或 JSON 字节。不要在传入前做 URL 解码。只使用签名字段，另行比对原单和已冻结的金额、产品、状态。退款通知 2.4 的 rf_RefundDiscountAmount 也参与验签。QueryFunds 用于查询发货管理订单资金状态。

聚合签验可使用 NewAggregateClient 注入 AggregateSecurity。NewAggregateMD5 和 NewAggregateRSA 提供本地实现，按账号约定选择，不能自动切换。旧版 V1.2 的 `LegacyClose` 走 `.action`，支持按签约配置注入 `AggregateSecurity`。只接受附录列出的原支付产品，`ra_Status` 和 `rb_Code` 都是 `100` 时确认接口成功。签名响应只回显商户号，必须随后查原单。当前 [官方接入资料](https://github.com/Joinpay-Official/hj-payment-skills) 的 tradeRt/closeOrder 单独走 AggregateClose。SubmitRefund 允许按需提供通知地址和资金账户。非生产模式须显式配置测试地址，默认不会向生产地址发送。

旧聚合支付通知可以用 `ParseJoinNotifyResult` 解析，再用 `VerifyPayResultSign` 验签。平台异步通知处理成功后应返回小写 `success`。验签通过以后，业务层仍然需要核对商户号、订单号、金额、币种和本地幂等状态。

## 快捷支付

快捷支付家族使用独立的 JSON envelope、RSA 签名和 AES 敏感字段加密，与旧聚合支付的 MD5/HMAC 表单协议不同。

```go
fastpay, err := huiju.NewFastpayClient(
    merchantNo,
    merchantPrivateKey,
    platformPublicKey,
    "",
)
if err != nil {
    return err
}

sms, err := fastpay.DirectPaySms(huiju.DirectPaySmsReq{
    OrderNo:     orderNo,
    Amount:      "0.01",
    ReqTime:     requestTime,
    OrderDesc:   "测试商品",
    PayerName:   payerName,
    IDType:      "1",
    IDNo:        idNo,
    BankCardNo:  cardNo,
    MobileNo:    mobile,
    CallbackURL: notifyURL,
})
```

支持的快捷能力包括以下内容

* `DirectPaySms` 和 `DirectSmsPay`，直接支付的发短信与短信确认
* `AgreementSignSms`、`AgreementGwSign`、`AgreementPay`、`AgreementPaySms`、`AgreementSmsPay` 和 `AgreementUnSign`，协议签约、协议支付和解约
* `Query`、`Refund` 和 `QueryFastpayRefund`，保留快捷查询和退款的原始协议响应
* `QueryFastpayDetail(ctx, req, amount)` 按原请求号或汇聚流水、下单时间和原金额查证。两种单号同时提供时，两个回显都要相符
* `SubmitFastpayRefund(ctx, req, originalAmount)` 校验退款金额不超过原支付金额，`QueryFastpayRefundDetail(ctx, refundOrderNo, amount)` 只发送商户退款号。申请号最长 30 位，查询表允许 32 位。申请接口不发送原支付金额
* 验签后的 `FastpayPayment.Matches`、`FastpayRefund.Matches` 用于核对原单和金额。`P3000`、`102` 分别是支付处理中和退款已创建，不能作为终态通知使用
* `NetbankPrePayParams`、`QueryNetbankDetail`、`SubmitNetbankRefund` 和 `QueryNetbankRefundDetail`，见[网银支付 V1.15 协议](huiju_netbank.md)。默认查单使用 1.1，旧版使用 `NetbankQueryV10`
* `FaceApply`、`FaceQuery` 和 `VerifyFaceCallback`，人脸核身申请、查询和通知验签
* `VerifyNotify`，快捷支付响应或异步通知的统一验签入口

快捷协议的敏感字段只在方法内部用于 AES 加密，`sec_key` 使用平台 RSA 公钥加密。响应验签会使用收到的 JSON 字段值重建签名串，不会先把数据重新序列化成另一种字面形式。

## 代付

旧版 104–108 协议通过 SinglePay、SinglePayQuery、BatchPay、BatchPayQuery、AccountBalanceQuery、AdvanceQuery 调用。示例见 [payout_test.go](../huiju/payout_test.go)。金额以元表示，保留两位小数。代付请求号和批次号为 12 到 25 位字母数字，批量明细保持提交顺序。请求总金额、笔数、每条的报备号与原订单号均需按文档填写。不得把商户号或签名交给外部用户传入。

SDK 会验证响应签名和商户、订单或批次。返回的原始字节可能含未签扩展字段，仅以协议签名序列中的字段作为依据。读取业务状态前另行检查 statusCode、原金额、收款身份、状态及错误码。VerifyLegacyPayoutNotify 用于 104 单笔代付通知，该通知有独立的 JSON 应答。代付请求不能按网络超时自动重发。

## 快捷签验服务

按商户签约配置选择 2（RSA）或 3（RSA2，SHA-512）。`NewFastpayWithSecurity` 接收与商户及算法绑定的 `FastpaySecurity`。在独立签验进程中可用 `NewFastpayRSA` 创建本地实现。`SealFastpay` 负责加密敏感字段、封装会话密钥并签名，`OpenFields` 在按白名单解密前重新验签。网关进程无需持有 RSA 私钥或 AES 明文密钥。调用方仍应保护传入的持卡人资料和一次性验证码。

使用 `fastpay.WithContext(ctx)` 给签约、发短信、确认、支付、退款和查询分别设置期限。按路由调用 `VerifyPaymentNotify`、`VerifyRefundNotify`、`VerifyAgreementNotify`、`VerifyFaceCallback`。前两类结果分别看 order_status、refund_status，不能混用。先绑定商户、原单、产品、金额和状态，持久化后再返回对应的应答。`AcceptOK` 只判断同步受理码。详见 [合成报文测试](../huiju/fastpay_notify_test.go)。

[快捷协议与直接支付手册](huiju_fastpay.md)列出 V1.6、V1.2 的字段表、签约与解约状态、支付流程和退款证据。按原操作类型调用 `QueryAgreementDetail`，网关签约通知使用 `VerifyAgreementNotifyDetail`。

### 发起前校验

`ValidateAgreementSignSms`、`ValidateAgreementGwSign`、`ValidateAgreementPay`、`ValidateAgreementUnSign`、`ValidateDirectPaySms` 和 `ValidateSmsPay` 可离线使用。直接支付 V1.2 固定签名类型 2。快捷协议 V1.6 可按合同选择 2 或 3。

- 信用卡有效期 `YY/MM` 和安全码一起传入，安全码只在这次请求中使用。
- 分期数支持 3、6、9、12、18、24、36，配套的 `ip_mode` 为 0、1 或 2。是否开通、卡种和贴息资格以实际合同为准。
- 网关签约的银行简码按 V1.6 表格为 `GRCB`、`CMBC`、`PINGANBANK`、`CGB`，模式为 `REDIRECT` 或 `POST`。仅接收 HTTPS 地址。
- 协议扣款和解约只提供 `SignNo` 或 `BankCardNo` 之一。普通 JSON 序列化省略协议签约资料、签约号和卡要素。`DirectPaySmsReq`、`DirectSmsPayReq` 仍按原字段名反序列化，但普通序列化仅输出公开请求标识、时间和适用的金额，不是发送报文或可重放存档。
- struct 中可能保存本次调用需要的敏感值。不要用格式化打印、调试日志或崩溃报告记录完整对象。

## 旧单笔代付查证

旧 104/105 接口使用 `www.joinpay.com/payment/pay/`，见[旧代付协议](huiju_legacy_payout.md)。已保存的收款资料由 `LegacyPayoutOrder` 在本地核对。查单使用 `QueryLegacyPayoutDetail`，单笔后台通知使用 `VerifyLegacyPayoutNotifyDetail`。务必与新版 `/remit` 分开使用。

## 账户余额查询

旧代付协议 108 使用 `www.joinpay.com/payment/pay/` 和商户 API 密钥。通过 `NewClient(merchantNo, apiKey, true)` 初始化，下面两个方法各发一次 POST，自动带上当前商户的 `userNo` 和签名。

| 方法 | 路径末段 | 已验签的余额字段 |
| --- | --- | --- |
| `QueryAccountBalance(ctx)` | `accountBalanceQuery` | `UseAbleSettAmount` 为可取金额，`AvailableSettAmountFrozen` 为可结算冻结金额 |
| `QueryAdvanceBalance(ctx)` | `advanceAccountBalanceResultQuery` | `UseAbleAdvanceAmount` 为收款账户余额，`CurrentAdvanceAmount` 为当日未清算金额，`UsedAdvanceAmount` 为当日已用金额，`AdvanceFrozenAmount` 为当前冻结金额 |

响应先按 `statusCode`、`message`、`userNo`、`userName`、`currency`、上表中按顺序列出的各项金额、`errorCode`、`errorDesc` 验签。兼容 `data` 对象及 JSON 字符串，保留金额尾零。要求查询成功码 `2001`、原商户、人民币代码 `201` 和完整金额。缺项、非数字、不同产品的字段或明确错误均返回错误，不把未知余额补成零。原始报文接口 `AccountBalanceQuery` 和 `AdvanceQuery` 保留。

两个账户分别查询，取得时间可能不同。请勿把查询结果相加推断代付额度。测试见[余额协议回归](../huiju/balance_test.go)。

## 人脸核身 V1.0.2

签约前核身和支付短信触发核身的时序、申请字段、查询与通知状态差异见[人脸核身对接指引](huiju_face.md)。已保存核身流水时使用 `FaceQueryDetail`、`VerifyFaceCallbackDetail` 同时绑定原单和核身流水。

## 委托付款 V2.0.1

完整的[付款协议、状态和时序](huiju_remit.md)包含单笔、批量、外部签验和部分受理查证。

根据 PDF 第 12–13、18–19、37–38 页，`RemitRequest` 和 `BatchRemitRequest` 可通过 `ProductCode` 选择付款产品。`ValidateRemit` 与 `ValidateBatchRemit` 不发起网络请求。交易金额为元字符串，正数、整数部分最多十位、固定两位小数。单笔请求号和批次号允许下划线，批内订单号限字母和数字，最长均为 30 位。批量请求的普通 JSON 序列化会省略明文收款账户和姓名，保存原始指令时应由接入方在受控系统单独保管。

| 产品 | GoPay 常量 | 约束 |
| --- | --- | --- |
| P | `ProductCodeOrdinaryOrder` | 结算账户余额，工作日 8:30–17:30 |
| Z | `ProductCodeDailyOrder` | 默认值，结算账户余额，全天 |
| R | `ProductCodeMatEndowmentOrder` | 收款账户余额，全天 |
| 组合付 | `ProductCodeComposeOrder` | 必须用 `FirstProductCode` 指定 Z 或 R，余额不足时按协议切换 |

普通产品不传 `FirstProductCode`。单笔提交固定 `is_checked=201`，批量请求逐笔指定是否复核。产品可用时间及余额仍以签约账户为准。

此版走 `/remit`，报文版本为 `2.0`。用 `FastpayClient.SubmitRemit(ctx, instruction)` 提交一次，`201` 仅表示受理。`QueryRemit` 和 `VerifyRemitNotify` 均传入已冻结的同一份指令。查单请求仅发送 `merchant_order_no`。报备商户号在本地与查询和通知回显比对。提交 `204` 为受理失败，查询 `214` 为未受理且订单不存在。终态核对加密收款人、账户、金额、平台流水、手续费格式和完成时间，不把收款明文带回结果。通过 `WithTransport` 为此产品设置独立网络出口，不允许失败后换出口补发。调用示例见 [remit_test.go](../huiju/remit_test.go)。

批量委托付款使用 `SubmitBatchRemit`、`QueryBatchRemit` 和 `VerifyBatchRemitNotify`。`details` 最多 200 条，批量提交同步应答的 `201` 只表示批次已受理。SDK 会把原始请求的笔数和金额与受理应答绑定，并在查询或通知中核对受理汇总、成功/失败/处理中汇总和逐笔明细。批量收款账户和姓名必须逐笔加密。内置 RSA 客户端或 `NewFastpayRSA` 提供完整能力。自定义 `FastpaySecurity` 可分别实现 `BatchRemitSigner` 和 `BatchRemitVerifier`。只实现原有顶层字段签验接口时，不接受批量提交。通用 `DoRequestContext` 不处理批量提交，请使用专用入口。

需要拆分签验和网络层时，用 `BuildBatchRemitRequest(ctx, original)` 构造已加密并签名的请求。仅发送到签约的固定网关，禁止跟随重定向和自动重试。HTTP 200 后将原始正文交给 `VerifyBatchRemitAcknowledgement(ctx, raw, original)`。不要保存或输出商户私钥、明文会话密钥和收款明细。

```go
batch, err := fastpay.SubmitBatchRemit(ctx, huiju.BatchRemitRequest{
    MerchantBatchNo: batchNo,
    Details: []huiju.BatchRemitDetail{
        {
            MerchantOrderNo:     orderNo,
            ReceiverAccountNo:   accountNo,
            ReceiverName:        name,
            ReceiverAccountType: "201",
            PaidAmount:          "0.01",
            IsChecked:           "201",
            PaidDesc:            "货款",
            PaidUse:             "204",
        },
    },
})
if err != nil {
    return err
}
// batch.SubmitStatus 为 201 只代表受理。随后用 batch.MerchantBatchNo 查询终态。
_ = batch
```

资金核对优先使用 `QueryBatchRemitDetail(ctx, original)` 和 `VerifyBatchRemitNotifyDetail(ctx, raw, original)`。其中 `original` 是业务在发出前保存的完整 `BatchRemitRequest`。查询仅发送批次号，SDK 在验签后按商户订单号匹配已受理明细，逐笔核对报备商户号、金额、收款账户和姓名。明细可以重排，部分受理的缺项不能当作成功。批次不存在时没有可核对的收款人。

`QueryBatchRemit` 和 `VerifyBatchRemitNotify` 只接受批次号，无法核对原收款人。隔离密钥服务可实现可选接口 `BatchRemitVerifier`，服务内要重新校验原始报文，核对收款资料后只返回结果。未实现时明细入口会返回错误，不降级到仅查汇总。

提交只读取 `SubmitStatus`，旧代码若使用 `batch.Status` 判断提交成功，应改为读取 `batch.SubmitStatus`。查询和通知只读取 `Status`。同步应答须先通过外层 `resp_code=SUCCESS` 和 `biz_code=JS000000` 校验，再验证请求笔数和金额。

| 位置 | 状态值 | 可以据此判断的结果 |
| --- | --- | --- |
| 提交的 `status` | 201、204 | 受理成功或受理失败，失败时受理笔数和金额必须为零 |
| 查询的 `batch_status` | 201、202、203、204 | 已创建、处理中、处理完成、未受理且不存在。不存在不能同时有平台批次号、明细或已受理金额 |
| 通知的 `batch_status` | 203 | 全部明细已明确。不接受仅查询才有的 `process_count` 和 `process_amount` |
| 已受理明细的 `status` | 205、204、208 | 明细成功、失败、取消。处理中状态只能在查单中出现 |

明细的订单号和平台流水分别唯一。成功、失败和处理中的笔数及金额逐组核对，若给出 `fee_sum` 还需与各明细的手续费合计一致。金额按分计算，不使用浮点数。批次已完成不表示每笔都成功。

批量通知验签成功后，业务层仍需按 `MerchantBatchNo` 做幂等处理，并回写协议要求的小写 `success`。`batch_status=203` 表示批次处理完成，其中可以包含失败明细。网络超时、验签失败或字段不一致都保持未知，不生成新的批次号重试。
