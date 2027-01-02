# 易宝支付协议矩阵

本文整理 GoPay `yeepay` Provider 当前使用的 YOP 协议和收银台配套协议。金额使用元字符串，保留原始字面量。收银台链接、预支付串和令牌只能用于调起，不能作为付款成功凭证。

## 聚合预下单的渠道条件

按[易宝聚合支付统一下单](https://open.yeepay.com/docs/products/fwssfk/api/post__rest__v1.0__aggpay__pre-pay)与[交易下单](https://open.yeepay.com/docs/products/fwssfk/api/post__rest__v1.0__trade__order)的字段表整理。`AggregatePrepay` 使用本次商户订单号、商品、金额、通知地址、`channel`、`payWay` 与真实用户 IP。已有支付令牌时不要混用新订单参数。

| 渠道 | 支付方式 | 附加条件 |
| --- | --- | --- |
| `WECHAT` | `USER_SCAN`、`WECHAT_OFFIACCOUNT`、`MINI_PROGRAM`、`SDK_PAY` | 公众号和小程序要有 `userId`。小程序和 SDK 支付必填 `appId`。已配置公众号应用的商户也要填写相符的 `appId` |
| `ALIPAY` | `USER_SCAN`、`MINI_PROGRAM`、`ALIPAY_LIFE`、`H5_PAY` | 小程序和生活号要有支付宝 `userId`。场景为 `OFFLINE`、`LARGE` 或 `REGISTRATION` |
| `UNIONPAY` | `USER_SCAN`、`JS_PAY`、`SDK_PAY`、`H5_PAY`、`UNCONSCIOUS_PAY`、`DIRECT_PAY` | 场景可省略。非云梯计划的 JS 支付在 `userId` 和 `userAuthCode` 中二选一，云梯计划的 `appUpIdentifier` 为 `MicroMessenger`。无感支付要有 `agreementId` |
| `DCEP` | `USER_SCAN` | 必须提供银行编码 `bankCode` |
| `JD_BT` | 按签约方式填写 | 场景可省略，订单金额至少 10.00 元。该页没有列出完整方式枚举，不推断具体产品开通情况 |
| `HUAWEI` | `SDK_PAY` | `scene=DIRECT` 与移动应用标识 |
| `TIKTOK_DIRECT` | `SDK_PAY`、`H5_PAY` | 实物 `ENTITY` 或虚拟 `VIRTUAL` |
| `TIKTOK` | `MINI_PROGRAM`、`JSAPI`、`H5_PAY` | `scene=OFFLINE`，提交 `channelSpecifiedInfo`。小程序和 JSAPI 还需 `appId` 与 `userId` |

微信及抖音用户的 OpenID 使用 `userId` 上送。为兼容本版本以前的输入，这两个渠道接受 `openId` 作为别名，不能同时填写。微信间连 B2B 活动指定 `promotionType=WECHAT_B2B`、`scene=REGISTRATION` 和渠道指定信息。主扫预下单不能混入商家扫码的 `authCode`。

实时分账 `fundProcessType=REAL_TIME_DIVIDE` 要求非空 JSON 数组 `divideDetail`。每一项至少提供 `ledgerNo` 和十进制元字符串 `amount`。SDK 按整数分复算合计，不能超过订单金额。平台实际可分金额还受实收手续费影响。单笔交易下单的金额字段限定 12 字符及两位小数。见[渠道条件、标识转换和分账预检测试](../yeepay/aggregate_test.go)。

## 账户查询

易宝开放平台的服务商解决方案在“账户服务”提供前两种查询，在“记账簿服务”提供第三种。每个方法只发起一次已签名的 GET。所有商户号来自初始化时的客户端配置。

| 入口及资料版本 | 查询参数 | 回包证据 |
| --- | --- | --- |
| [资金账户余额](https://open.yeepay.com/docs/products/fwssfk/api/get__rest__v1.0__account__balance__query)，2025-08-12 | `merchantNo` | `UA00000`、商编、`balance`、`accountStatus` |
| [全部账户余额](https://open.yeepay.com/docs/products/fwssfk/api/get__rest__v1.0__account__accountinfos__query)，2025-08-11 | `merchantNo` | `UA00000`、商编、可选的发起方与总额、`accountInfoList`。核对每项的类型、金额及回显状态 |
| [查询记账簿](https://open.yeepay.com/docs/products/fwssfk/api/get__rest__v1.0__account__account-manage__account__query)，2025-11-11 | `merchantNo`、`parentMerchantNo`、`ypAccountBookNo` | `AM00000`、商编、易宝记账簿号、可用余额 `balance` 和冻结金额 `freezeBalance` |

`AVAILABLE`、`FROZEN`、`FROZEN_CREDIT`、`FROZEN_DEBIT` 分别为可用、冻结、冻结止收、冻结止付。全部账户查询另有 `CANCELLATION` 销户状态。列表出现未知账户、重复类型、错误金额或身份不匹配时，结构化查询返回错误，避免以部分结果代表全部账户。余额为当前快照，付款、退款或充值仍应使用对应的原单查询。

## 资料与路径

| 能力 | 官方路径 | GoPay 方法 | 结果判断 |
| --- | --- | --- | --- |
| [商户账户充值](yeepay_recharge.md) | POST `/rest/v1.0/account/recharge` | `Recharge`、`BuildRechargeRequest`、`VerifyRechargeResponse` | JSON 请求，支付成功后仍要确认入账 |
| 充值查单 | GET `/rest/v1.0/account/recharge/query` | `QueryRechargeDetail` | 按原交易号核对充值金额、支付方式与状态，保留入账金额和费用 |
| 充值通知 | 原始 YOP 表单 | `VerifyRechargeNotify` | 充值使用 `amount`，`ACCOUNTING_EXCEPTION` 表示入账异常 |
| 收银台统一下单 | `/rest/v1.0/cashier/unified/order` | `CashierOrder` | `00000`、唯一收款单和收银台链接 |
| 聚合预支付 | `/rest/v1.0/aggpay/pre-pay` | `AggregatePrepay` | `00000`、唯一收款单和调起参数 |
| YJZF 直连下单 | `/rest/v1.0/trade/order` | `TradeOrder` | `OPR00000`，绑定原单、金额、唯一收款单和 token |
| 订单查询 | `/rest/v1.0/trade/order/query` | `QueryOrderVerified`、`QueryOrderDetail` | 平台签名、商户、原单、订单金额、状态 |
| 申请退款 | `/rest/v1.0/trade/refund` | `Refund` | `OPR00000` 只代表受理，仍需查询 |
| 退款查询 | `/rest/v1.0/trade/refund/query` | `QueryRefund`、`QueryRefundDetail` | 平台签名、原单、退款请求号、金额、状态 |
| 交易关单 | `/rest/v1.0/trade/order/close` | `CloseTrade`、`CloseCombinedTrade` | 成功码 `OPR00000`，两个定位字段均不超过 32 位，合单只关闭主单 |
| 聚合关单 | `/rest/v1.0/aggpay/close-order` | `CloseAggregate`、`CloseAggregateByUniqueOrderNo` | 成功码 `00000`，两个定位字段限 64 位，二选一 |
| 企业付款 | `/rest/v1.0/account/pay/order` | `CreatePayout` | `UA00000` 与原请求号，只记录受理 |
| 企业付款查询 | `/rest/v1.0/account/pay/system/query` | `QueryPayoutVerifiedContext` | 原请求号、商户和付款状态 |
| 银行卡 BIN | `/rest/v1.0/frontcashier/getcardbin` | `QueryCardBIN` | 只返回银行和卡种，不返回完整卡号 |
| YJZF 首次用卡 | `/rest/v1.0/frontcashier/yjzf/firstpayrequest` | `FirstPay` | `CAS00000` 和 `recordId` |
| YJZF 绑卡支付 | `/rest/v1.0/frontcashier/yjzf/bindpayrequest` | `BindPay` | `CAS00000` 和 `recordId` |
| YJZF 发短信 | `/rest/v1.0/frontcashier/yjzf/sendsms` | `SendSMS` | `CAS00000`，回显 `recordId` 时必须一致 |
| YJZF 确认支付 | `/rest/v1.0/frontcashier/yjzf/paymentconfirm` | `ConfirmPayment` | `CAS00000`，最终状态仍需查询 |

## YOP v3 签名

YOP 请求签名绑定以下内容。

| 内容 | 规则 |
| --- | --- |
| 认证串 | `yop-auth-v3/<appKey>/<timestamp>/1800` |
| 方法 | HTTP 方法原文 |
| 路径 | 规范化 API 路径 |
| Query | 已编码、按完整 `key=value` 排序的参数串 |
| POST body | 已编码表单串的 SHA-256 |
| 签名头 | `x-yop-appkey`、`x-yop-content-sha256`、`x-yop-request-id` |
| 算法 | RSA2048 SHA-256 |

参数值由调用方传原始字符串。调用方不能先做 URL 编码。YOP 的 `%`、中文、空格和键名前缀排序由 SDK 统一处理。重复大小写参数、错误商户和无效 UTF-8 在签名之前拒绝。

```mermaid
sequenceDiagram
    participant B as GoPay 调用方
    participant S as Signer
    participant Y as YOP
    B->>B: 保留原始参数字面量
    B->>S: method、path、规范化 query、body SHA256
    S-->>B: RSA2048 SHA256 签名
    B->>Y: Authorization 与三个 YOP 请求头
    Y-->>B: response envelope 与 X-Yop-Sign
    B->>S: 原始响应字节验签
    B->>B: 核对 merchantNo、parentMerchantNo、原单、退款号和金额
```

响应体限制为 1 MiB，重定向不会转发签名请求。响应平台签名缺失、重复或错误时不能读取 `result` 作为财务证据。

## 同步应答与终态证据

| 依据 | 同步成功时 SDK 需要的凭证 | 后续核对 |
| --- | --- | --- |
| [收银台统一下单](https://open.yeepay.com/docs/products/fwssfk/api/post__rest__v1.0__cashier__unified__order) | `code=00000`、`uniqueOrderNo`、HTTPS `cashierUrl` | 同步表只另列 `message`。保存平台单号，通过查单或支付通知核对商户、订单、平台单号和原金额 |
| [聚合支付统一下单](https://open.yeepay.com/docs/products/fwssfk/api/post__rest__v1.0__aggpay__pre-pay) | `code=00000`、`uniqueOrderNo`、`prePayTn` | 响应表列有 `orderId`、`bankOrderId`，未列 `orderAmount`。原订单号如有回显必须匹配 |
| 企业付款下单，2025-09-02 版 | `returnCode=UA00000` 与原 `requestNo` | 受理响应可有 `orderNo`、`status`。通过[付款查询](https://open.yeepay.com/docs/products/fwssfk/api/get__rest__v1.0__account__pay__system__query)核对商户、请求号、金额、状态、冲退标识 |
| 退款申请 | `code=OPR00000` 与原 `refundRequestId` | 查询核对原支付、退款流水、申请金额与最终状态 |

所有应答都要求平台签名。缺省字段不从本地补入，显式返回的金额必须有效且匹配。调起凭证和受理回执均不能直接用于入账。[最小报文与错配测试](../yeepay/ack_test.go)分别覆盖文档中的应答形态。

## 收银台和聚合支付

### 收银台

收银台下单至少固定以下字段。

- `parentMerchantNo`
- `merchantNo`
- `orderId`
- `orderAmount`
- `goodsName`
- `notifyUrl`

可选字段包含 `memo`、`fundProcessType`、`returnUrl`、`csNotifyUrl`、`limitPayType`、`payerInfo` 和 `expiredTime`。SDK 校验长度、HTTPS 回调地址和 JSON 付款信息。订单到期时间由调用方冻结，重试不能重新计算新的截止时间。

收银台主扫二维码是页面配套协议。SDK 只接受同源的 `cash.yeepay.com/cashier/uc` 入口，读取同源 302 的 `/newpc/request/<token>`，再调用主扫接口。它不访问跨站 Location，不把 `deviceToken` 或原始收银台 token 当成主扫 token，也不把平台原文放入错误。

### 聚合预支付

聚合预支付在收银字段上增加 `channel`、`payWay`、`scene` 和 `userIp`。返回的 `prePayTn` 按产品可能是二维码链接、调起参数或其他支付串。业务必须按已开通的产品解释该字段，SDK 不猜测产品含义。

## 订单查询和退款

### 订单查询

`QueryOrderDetail` 在验签后把这些字段分开保存。

| 字段 | 意义 |
| --- | --- |
| `orderAmount` | 原订单金额 |
| `payAmount` | 用户支付金额 |
| `realPayAmount` | 用户实际支付金额 |
| `totalRefundAmount` | 累计退款金额，可能包含处理中退款 |
| `uniqueOrderNo` | 易宝收款唯一流水 |
| `channelTrxId` | 渠道交易流水 |
| `bankOrderId` | 银行订单号 |
| `status` | `PROCESSING`、`SUCCESS`、`TIME_OUT`、`FAIL`、`CLOSE` |

查询不能用 `payAmount` 代替原订单金额。结构化查询会核对原订单金额、商户和订单号，并拒绝未知状态。

### 退款

`RefundRequest` 保存原支付订单号、原平台唯一流水、退款请求号和申请金额。退款请求号必须独立且唯一。`OPR00000` 代表请求受理，不能代表已到账。

`QueryRefundDetail` 会核对以下内容。

- 原支付订单号
- 原平台唯一流水，如原快照中有值
- 退款请求号
- 申请退款金额
- 平台返回的退款唯一流水
- `refundAmount` 与 `realRefundAmount` 的区别
- `PROCESSING`、`SUCCESS`、`FAILED`、`CANCEL`、`SUSPEND` 状态

```mermaid
flowchart TD
    A[持久化退款意图和退款请求号] --> B[调用 Refund 一次]
    B -->|OPR00000| C[保存受理证据]
    B -->|超时或未知| D[禁止生成新退款号]
    C --> E[等待通知或 QueryRefundDetail]
    D --> E
    E --> F{状态}
    F -->|SUCCESS| G[核对 refundAmount 和原单后入账退款]
    F -->|PROCESSING| H[保留处理中并继续查原号]
    F -->|FAILED/CANCEL/SUSPEND| I[按失败状态对账或人工处理]
```

## 企业付款

企业付款接口需要提交 `requestNo`、`orderAmount`、到账类型、收款账户、收款户名、账户类型和银行编码。平台返回 `UA00000` 只表示受理。最终状态从查询或通知读取。

付款结果需要特别保留 `isReversed`。银行可能先报告到账，后续又发生冲退。冲退状态优先级高于先前的成功状态，不能继续把该笔付款视为到账。

`QueryPayoutDetail(ctx, requestNo, amount)` 只发送商户编号和原请求号。SDK 在本地比对原始 `orderAmount`，分别保留 `receiveAmount`（银行到账）、`debitAmount`（商户扣账）、`fee`、`bankOrderNo`、`reverseTime`。金额单位均为元。终态需要平台付款单号，中间态保留原请求号继续查询。详见[付款测试](../yeepay/payout_test.go)。

`ValidatePayoutParams` 可在签名前校验付款参数。到账类型支持 `REAL_TIME`、`TWO_HOUR`、`NEXT_DAY`。账户类型支持 `DEBIT_CARD`、`CREDIT_CARD`、`QUASI_CREDIT_CARD`、`PASSBOOK`、`UNIT_SETTLE_CARD` 和 `PUBLIC_CARD`。总行编码和支行编码至少提供一个。敏感收款信息仅用于该次核对，禁止把整个结果写入日志。

```mermaid
stateDiagram-v2
    [*] --> REQUEST_RECEIVE
    REQUEST_RECEIVE --> REQUEST_ACCEPT
    REQUEST_ACCEPT --> REMITING
    REMITING --> SUCCESS
    REMITING --> FAIL
    REQUEST_ACCEPT --> CANCELED
    CANCELED --> [*]
    SUCCESS --> REVERSED: isReversed=true
    REVERSED --> [*]
    FAIL --> [*]
```

## YJZF 一键支付

YJZF 是独立的收卡和确认协议，不和收银台、聚合支付混用。

1. `FirstPay` 或 `BindPay` 提交本次步骤所需的 token、版本、用户身份和卡资料
2. 返回 `recordId` 和新的 token 后保存步骤快照
3. `SendSMS` 使用原 `recordId` 和 token
4. 按 `verifyCodeType` 决定是否提交验证码
5. `ConfirmPayment` 只提交原 `recordId`、token、版本和验证码
6. 最终状态使用原订单查询确认

YJZF 结果码 `CAS00000` 只表示该次步骤被接受。SDK 会拒绝回显的 `recordId` 与原步骤不一致。

## 通知

通知先解开 YOP 数字信封，再验证明文 JSON 的商户身份和对应类型字段。

| 通知 | 必须核对 |
| --- | --- |
| 支付通知 | 商户、父商户、订单号、唯一流水、订单金额和支付状态 |
| 退款通知 | 商户、父商户、原订单、退款请求号、退款唯一流水、退款金额和状态 |
| 企业付款通知 | 商户、请求号、付款订单号、金额、状态和 `isReversed` |

- [收银台统一下单](https://open.yeepay.com/docs/products/fwssfk/api/post__rest__v1.0__cashier__unified__order)和[聚合支付统一下单](https://open.yeepay.com/docs/products/fwssfk/api/post__rest__v1.0__aggpay__pre-pay)的通知表只接受 `SUCCESS`、`FAIL`、`TIME_OUT`。订单号和易宝收款单号必填。分别保留订单金额 `orderAmount`、支付金额 `payAmount` 与可选的用户实际支付金额 `realPayAmount`，手续费或优惠可以使三者不同。
- [申请退款](https://open.yeepay.com/docs/products/fwssfk/api/post__rest__v1.0__trade__refund)的结果通知只接受 `SUCCESS`、`FAILED`、`CANCEL`。原订单号、平台支付流水、退款请求号、平台退款流水和金额均须存在。[查询退款](https://open.yeepay.com/docs/products/fwssfk/api/get__rest__v1.0__trade__refund__query)另有 `PROCESSING`、`SUSPEND`，只能作为查询状态处理。
- 用 `RefundAmount` 核对本次申请金额。`CashRefundFee`、`RealRefundAmount`、`ReturnMerchantFee`、`SettleRefundAmount` 各自表示扣除优惠后的实退金额、含退费的实际退款金额、退还商户的手续费和应结算退款额。不要用任意一个字段回填另一个缺失的金额。

通知成功的文本应答不能替代入账前的业务幂等和金额核对。


## 关单产品选择

- [交易关闭订单](https://open.yeepay.com/docs/products/fwssfk/api/post__rest__v1.0__trade__order__close) 处理未支付订单。非合单传 `merchantNo`，合单不能上送该字段，关闭主单时使用发起方商编。商户收款请求号超过 32 位时，请使用签名查单已核实且符合长度的易宝单号。平台对微信、支付宝、云闪付交易建议在下单 5 分钟后关单，SDK 不负责等待。
- [聚合关单](https://open.yeepay.com/docs/products/fwssfk/api/post__rest__v1.0__aggpay__close-order) 限微信、支付宝，排除微信直连 B2B、银联和数字人民币。商户请求号与易宝订单号选择其一。仅返回 `code` 与 `message` 时缺少订单回显。
- [查询订单](https://open.yeepay.com/docs/products/fwssfk/api/get__rest__v1.0__trade__order__query) 使用原商户订单号。交易状态 `CLOSE` 表示已关闭。关单返回的成功码单独不能证明原单终态。收到超时、回显不符或不完整响应时，请先按原单查询，SDK 不自动重发。

```mermaid
flowchart TD
    A[从已保存的原订单选择产品] --> B{下单接口}
    B -->|交易或收银台| C[交易关单 OPR00000]
    B -->|合单主单| D[交易关单且省略 merchantNo]
    B -->|聚合支付| E[核实支持的渠道并使用聚合关单 00000]
    C --> F[验签并核对已回显的订单字段]
    D --> F
    E --> F
    F --> G[使用原商户订单号查证状态]
    G --> H{状态为 CLOSE}
    H -->|是| I[确认关闭]
    H -->|其他| J[按实际查询结果处理]
```
