# 易宝支付（YOP）

本包按 YOP v3 RSA2048 协议签名，使用易宝 Go SDK v1.4.49 的网关和默认公钥常量。请求参数、鉴权头和返回值对照[官方 SDK](https://github.com/yop-platform/yop-go-sdk)及[开放平台](https://open.yeepay.com/api)维护。没有进程级日志钩子。

## 密钥和网络

本地模式使用 `NewClient(appKey, merchantNo, parentMerchantNo, privateKey, platformKey, gateway)`，商户私钥支持 PKCS#1 或 PKCS#8，公钥支持 PKIX 或 PKCS#1，均可用 PEM 或 Base64 DER。空父商编沿用商户号，空网关使用官方生产地址，空平台公钥使用官方 SDK 固定的公钥。证书轮换时应显式设置平台公钥并构造新客户端。

密钥服务模式使用 `NewClientWithSecurity(Config{...}, security)`。密钥服务实现 `Security`，在受控进程内调用 `NewRSA`。它负责签名、平台验签、解密并验签通知。固定公钥模式只信任该公钥。按序列号轮换时，在受信服务校验序列号及商户范围。

`BuildRequest` 构造已签请求且不发送，`VerifyResponse` 核实完整同步信封。分步使用时仍需按原单验证产品码及身份。`SetHttpClient` 仅在并发使用前配置，`WithHttpClient` 创建实例副本。禁止重定向，响应和回调上限 1 MiB。每个调用最多发起一次 SDK 请求。

按产品区分调起、受理和终态。收银台返回链接和易宝收款单号，聚合预支付返回支付参数和易宝收款单号。两者同步响应都可能没有金额。企业付款按原请求号、退款申请按退款请求号核对受理回执。报文回显的商户、原单或金额与请求冲突时拒绝。对账另查原单和金额，详见[应答字段表](yeepay_protocols.md#同步应答与终态证据)。

## 收款参数预检

根据实际产品分别调用 `ValidateTradeOrder`、`ValidateCashierOrder` 或 `ValidateAggregatePrepay`。微信和抖音用户的 OpenID 通过 `Extra["userId"]` 上送。渠道、场景、分账和银行参数见[聚合产品字段表](yeepay_protocols.md#聚合预下单的渠道条件)。

## JSON 请求

`BuildJSONRequest(ctx, route, body)` 用原始 JSON 对象的字节计算 `x-yop-content-sha256`，只生成签名 HTTP 请求。由独立网络服务发送时保留 body、请求头和目标路径，禁止重定向和重试。仅 HTTP 200 才把响应头与原始字节交给 `VerifyResponse`。`PostJSONContext` 可一次完成发送和验签。

JSON 接口不能套用 `BuildRequest` 的表单参数排序和二次转义。入参中的商编必须与客户端一致，拒绝重复键、空对象和大于 1 MiB 的正文。通用方法不替代产品方法的金额、业务码及状态核对。签名原文和传输测试见[JSON 回归](../yeepay/request_json_test.go)。

## 商户账户和记账簿

`QueryAccountBalance(ctx)` 查询当前商户的资金账户。`QueryAccountBalances(ctx)` 按回传顺序保留多类账户的余额和状态。`QueryAccountBookBalance(ctx, ypAccountBookNo)` 查询当前商户所属的指定易宝记账簿，返回 `Balance` 和 `FreezeBalance`。金额用 `json.Number` 保留原始精度，不能把各类账户相加推算可用额度。

平台没有回传账户状态时保持空值。只查询余额不会触发收款、充值或付款。记账簿结果不返回证件或绑卡列表。旧 `AccountPreparationContext` 方法保留，记账簿请求补齐必填的业务主体商编。参见[账户协议](yeepay_protocols.md#账户查询)和[余额测试](../yeepay/balance_test.go)。

## 商户账户充值

`Recharge` 为商户账户充值。银行汇款需要保留汇款备注码，网银需交互完成付款。`QueryRechargeDetail` 使用保存的原充值订单，`VerifyRechargeNotify` 校验独立的充值通知。五种方式的参数、状态和完整调用示例见[商户充值](yeepay_recharge.md)。

## 查单和通知

~~~go
result, err := client.QueryOrderVerifiedContext(ctx, orderID)
if err != nil {
    return err
}
var row yeepay.PaymentNotification
if err = json.Unmarshal(result, &row); err != nil {
    return err
}
~~~

`QueryOrderVerifiedContext` 校验平台签名、网关状态、商户、原单、OPR00000 和非空状态。企业付款查询按 `requestNo` 与 UA00000 核实。父商编有回显时必须相符。支付、退款、代付的成功码不同。商户还要逐项核对保存的原始金额、币种、平台流水、支付产品及最终状态。代付必须优先检查 `isReversed`。

将原始 POST 表单字节分别交给 `VerifyPaymentNotify`、`VerifyRefundNotify`、`VerifyPayoutNotify`。它们区分通知类型，核对应用与签名内的商户，拒绝重复字段。只在原单核对、持久化与幂等处理完成后回复 HTTP 200 和大写 `SUCCESS`。不得记录表单原文或明文。`DecryptNotify` 只处理单个 response 值，不包含外层应用核验。

## 通用请求

`PostFormContext` 和 `GetQueryContext` 接受固定 API 路径与原始字符串参数，不替调用方选择或填入产品业务参数。网关签名必需，渠道未提供有效签名时返回错误，不可作为自动入账凭据。已签名的渠道拒绝可以用 `errors.As` 识别 `*BusinessError`，详情仅限受控诊断。通用接口不推断没有业务码的产品终态。

## 固定产品入口

| 调用 | 传入的关键字段 | 证据 |
|---|---|---|
| `CashierOrder`、`AggregatePrepay`、`TradeOrder` | `Order` 中的原始单号、十进制元金额、商品名、HTTPS 通知地址 | 收银台链接、预支付串或直连令牌只用于调起 |
| `FirstPay`、`BindPay`、`SendSMS`、`ConfirmPayment` | 一键支付的 token、version、原 recordId 及步骤所需字段 | 只按商户开通场景调用，支付终态另查 |
| `CloseTrade`、`CloseCombinedTrade`、`CloseAggregate`、`CloseAggregateByUniqueOrderNo` | [按下单产品选择关单接口](yeepay_protocols.md#关单产品选择) | 交易关单 32 位，聚合关单 64 位。使用已核实的订单标识，不截断原单 |
| `Refund`、`QueryRefund` | 商户原收款号和退款请求号，退款申请含金额 | `OPR00000` 表示受理，`PROCESSING` 仍需查单 |
| `CreatePayoutContext`、`QueryPayoutVerifiedContext` | 保存唯一请求号、金额、收款人和银行标识 | `UA00000` 只表示受理或查询成功 |
| `CreateIndividualPayoutContext`、`CreateDFDFPayoutContext`、`QueryDFDFPayoutContext` | 个体产品使用 supplierId，代付代发按原 batchNo、orderId、product 查询 | 必须校验具体明细的收款人及状态 |
| `AccountPreparationContext`、`QueryCardBIN` | 账户、记账簿、个体申请及进度、银行卡识别 | BIN 返回结果不含卡号 |

`Extra` 可传产品扩展参数，不能重写核心字段。聚合预下单还要传入真实报备的 channel、payWay、scene、userIp。调用示例见 [trade_test.go](../yeepay/trade_test.go)。不要在 CI 中用真实账户调用。

## 收银台主扫链接

`FetchCashierQRCodeURLContext(ctx, httpClient, yeepay.CashierSiteBaseURL, cashierURL, payType)` 是收银台页面的可选辅助能力。仅使用受信任的 `cash.yeepay.com/cashier/uc` 入口和 `ALIPAY` 或 `WECHAT`。单元测试可显式指定回环地址。SDK 只读取同源 302 的目标路径，不会请求跳转页面，第二步禁用跳转，两步共享最长三秒的期限。网关故障或产品未开通时不补发支付请求。返回的链接只用于调起，支付状态仍需通知或原单查询确认。见[换码测试](../yeepay/cashier_security_test.go)。

## YOP 版本与编码

固定依赖 `yop-go-sdk v1.4.49`，请求使用 `yop-auth-v3`，产品路径中的 `v1.0` 独立于鉴权版本。签名使用官方 `utils.GetCanonicalQueryString` 对编码后的完整键值对排序。GET 将规范串写入签名的查询部分，POST 对规范表单串取 SHA-256。实际传输遵循 [YOP 的 GET 编码修复](https://github.com/yop-platform/yop-go-sdk/pull/12)。调用方只传原始值，不能预先对百分号或中文转义。重复大小写参数、错误商户及无效 UTF-8 在请求签名前拒绝。见[编码与响应关闭回归](../yeepay/interop_test.go)。

## 下单与一键支付

| 操作 | 请求字段 | 调起凭证 |
| --- | --- | --- |
| 收银台统一下单 | `parentMerchantNo`、`merchantNo`、`orderId`、`orderAmount`、`goodsName`、`notifyUrl` | `00000`、`uniqueOrderNo`、HTTPS `cashierUrl` |
| 聚合预支付 | 在收款字段上添加 `channel`、`payWay`、`scene`、`userIp` | `00000`、`uniqueOrderNo`、`prePayTn`。按支付产品检查调起格式 |
| 直连统一下单 | 收款字段，通知地址由产品选择 | `OPR00000`、原订单号、原金额、`uniqueOrderNo`、`token` |
| 首次用卡 | `token`、`version`、`userIp`、`userNo`、`userType`、`cardNo`、`owner`、`idNo`、`phoneNo` | `CAS00000`、`recordId` |
| 绑卡支付 | `token`、`version`、`userIp`、`userNo`、`userType`、`bindId` | `CAS00000`、`recordId` |
| 发短信、确认 | 原 `token`、`version`、`recordId`。短信确认还需 `verifyCode` | `CAS00000`，如回显 `recordId` 则必须一致 |

[收银台统一下单](https://open.yeepay.com/docs/products/fwssfk/api/post__rest__v1.0__cashier__unified__order)允许经 `Extra` 传入 `memo`（85 字符）、`limitPayType`（256 字符）、`payerInfo`（JSON 对象，1024 字符）、`fundProcessType`、`returnUrl`、`csNotifyUrl` 和 `expiredTime`。按原交易固定到期时间，格式为 `yyyy-MM-dd HH:mm:ss`，商户需保证符合最长 30 天等约定。直连按 YJZF 1.0 支持的产品组合测试，确认方式以本次应答为准。对应[模拟报文](../yeepay/order_test.go)。

```mermaid
flowchart TD
    A[固定商户、订单、金额和截止时间] --> B{收款产品}
    B -->|收银台| C[返回收银台链接]
    B -->|聚合| D[返回预支付参数]
    B -->|直连| E[核对订单与金额，保存令牌]
    E --> F{是否已绑卡}
    F -->|否| G[首次用卡]
    F -->|是| H[使用绑卡标识]
    G --> I[读取本次确认要求]
    H --> I
    I -->|短信| J[发短信后提交验证码]
    I -->|无需短信| K[按产品要求确认]
    I -->|未知| L[保留原请求，查询核对]
    J --> L
    K --> L
    C --> L
    D --> L
    L --> M[验签并核对商户、原单和金额]
```

## 按原单核对金额

| 调用 | 必须来自原请求的字段 | 返回值与判定 |
| --- | --- | --- |
| [QueryOrderDetail](https://open.yeepay.com/docs/products/fwssfk/api/get__rest__v1.0__trade__order__query) | `orderId`、原订单金额（元） | 商户和原单一致，`orderAmount` 等于原金额，保留 `payAmount`、`realPayAmount`、`totalRefundAmount`、`currency`、`currencyCode`、`uniqueOrderNo`、`channelTrxId`、`bankOrderId` 的区别 |
| [Refund](https://open.yeepay.com/docs/products/fwssfk/api/post__rest__v1.0__trade__refund) | 原 `merchantNo`、`parentMerchantNo`，`orderId` 或 `uniqueOrderNo`，独立 `refundRequestId`，`refundAmount` 为两位小数元串 | 最长 12 位含小数点。原因最多 256 字节，通知 URL 最多 200。回显金额必须相等，`OPR00000` 仅代表受理 |
| [QueryRefundDetail](https://open.yeepay.com/docs/products/fwssfk/api/get__rest__v1.0__trade__refund__query) | `RefundRequest` 中的原单、退款号、申请金额和已知的平台支付流水 | GET 仅上送 `merchantNo`、`orderId`、`refundRequestId`。成功需平台支付与退款流水。核对 `refundAmount`，另读含退费的 `realRefundAmount` |

收款状态分别为待支付 `PROCESSING`、成功 `SUCCESS`、过期 `TIME_OUT`、失败 `FAIL`、关闭 `CLOSE`。累计已退可能包括正在处理的退款，不能据此确认某次退款完成。退款状态另有 `FAILED`、`CANCEL` 和 `SUSPEND`，中断需要核实后续操作。两种结构化查询都会拒绝未知状态，原始签名查询接口可供受控诊断。未携带平台签名的商户响应在这里不作为已验签结果。见[金额与原单回归](../yeepay/query_test.go)。


### 原单定位与可退金额

[易宝申请退款](https://open.yeepay.com/docs/products/fwssfk/api/post__rest__v1.0__trade__refund)要求在三种原单定位键中选择一个。`Refund` 优先发送 `OrderID`，其次是 `UniqueOrderNo`，最后是 `BankOrderID`。银行订单号存在重复风险，优先使用前两项。其他已知定位键只在平台回显时核对。不会因请求失败切换定位键重发。

使用 `request.ValidateAmount(originalAmount, refundedAmount)` 预检本次退款与已知累计退款是否超过原订单金额。金额单位元，内部按整数分比较。已退金额传空时仅比较本次申请与原金额。并发退款额度控制及幂等仍由接入方负责。保留原商户订单号以便后续查单。查询的 `SUSPEND` 表示中断，不能自动视为退款成功或重新申请。
