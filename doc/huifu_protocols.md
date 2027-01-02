# 汇付支付协议矩阵

GoPay `huifu` 使用汇付官方 BSPay SDK 作为协议依赖，同时自己维护 HTTP 策略、响应大小、原始 `data` 验签和商户身份核对。

## 配置与协议边界

| 项目 | 规则 |
| --- | --- |
| 商户身份 | `ProductID`、`SysID`、汇付商户号 |
| 签名模式 | RSA，明确开通国密时使用 SM2 |
| 请求模型 | 官方 SDK 结构体加 `ExtendInfos` |
| 响应证据 | `Response.DataRaw` 保留原始 JSON，数字用 `json.Number` |
| 网络 | 每个客户端可注入独立 `http.Client` 和 context |
| Endpoint 边界 | 自定义网关必须通过 HTTPS/回环校验，路径不允许查询串、片段或路径穿越 |
| 回包身份 | 核对外层及签名内回显的 `sys_id` 和 `product_id`，交易身份使用 `huifu_id` |
| 不做的事 | 不写业务订单，不做自动重试，不把受理当成到账 |

## 当前能力矩阵

| 能力 | GoPay 方法 | 业务核对 |
| --- | --- | --- |
| [取现和银行卡代发](huifu_settlement.md) | `V2SettlementEncashment`、`V2SettlementSurrogate` | 固定产品路由、到账日期、收款资料和同步受理状态 |
| [出金查询与通知](huifu_settlement.md) | `V2SettlementQuery`、`VerifySettlementNotify`、`VerifySettlementFormNotify` | 原商户、日期、取现或代发流水、金额、账务和退汇状态 |
| 聚合下单 | `JSPay` | 商户、请求日期、请求流水、金额、支付产品 |
| 扫码查单 | `ScanpayQuery` | 原请求日期、请求流水、汇付流水、状态 |
| 扫码退款 | `ScanpayRefund` | 原订单、退款流水、退款金额和商户 |
| 退款查询 | `ScanpayRefundQuery` | 原退款请求与最终状态 |
| 关闭订单 | `ScanpayClose` | 仅未完成原订单 |
| 网银查单 | `OnlinePaymentQuery` | 原请求和产品 |
| [线上交易退款](huifu_online_refund.md) | `OnlinePaymentRefund`、`OnlinePaymentRefundQuery`、`V2OnlinePaymentRefundQueryDetail`、`CheckOnlineRefund` | 分开保存原支付与退款申请，按签名内日期、金额、订单和平台流水核对 |
| 托管快捷 | `QuickpayFrontpay` | 页面调起结果不是到账证据 |
| 代扣支付 | `WithholdPay` | 已绑定用户、绑卡标识、金额、风控扩展和原请求流水 |
| [卡基快捷](huifu_quickpay.md) | `V3QuickpaySmsSend`、`VerifyQuickpaySMS`、`V3QuickpayPay`、`V2QuickpayQueryDetail` | 绑定短信回执、用户、卡标识和原金额，区分支付与充值 |
| 一键绑卡和代扣关系 | `OnekeyCardbind`、`WithholdApply`、`WithholdPageGet`、`WithholdQuery`、`BindCardinfoQuery`、`BankQuery`、`QuickbuckleApply`、`QuickbuckleConfirm` | 原商户、用户、请求流水、页面或短信关系 |
| 解约和绑卡查询 | `QuickbuckleUnbind`、`QuickbuckleQuery` | 原协议号和商户 |
| 回调 | `VerifyCallback`、`VerifyFormCallback` | `resp_data` 原文、签名、签名内业务码、`huifu_id` |

```mermaid
sequenceDiagram
    participant B as 业务
    participant H as GoPay huifu
    participant P as 汇付平台
    B->>H: 请求日期、请求流水、金额和产品
    H->>H: BuildRequest 合并扩展字段并签名
    H->>P: HTTP 请求
    P-->>H: 原始响应 data 和签名
    H->>H: VerifyResponse 保留 data 原文并验签
    H-->>B: 已认证响应证据
```

## 余额查询

下表依据斗拱接口说明的账户及取现结算入口。签名算法、`sys_id`、`product_id` 和回显的商户号由客户端绑定。

| 资料 | 路径 | 请求与结果 |
| --- | --- | --- |
| [账户余额信息查询](https://paas.huifu.com/docs/api#/jyjs/api_jyjs_yuexxcx)，2025-08-12 | `/v2/trade/acctpayment/balance/query` | 必填 `huifu_id`、`req_date`。可按 `acct_date` 查账务日期，可指定 `req_seq_id` 核对回显 |
| [DM 取现额度](https://paas.huifu.com/docs/api#/jyjs/qx/api_DMqxedcx)，2024-12-24 | `/v2/trade/settlement/enchashment/dmamt/query` | 必填 `huifu_id`，可选 `acct_id`。仅基本户和现金户支持，`dm_amt` 是剩余额度，单位元 |

`V2AccountBalanceQuery` 首先验证平台对 `data` 的签名，再按大小写精确读取 `acctInfo_list` 字符串，解码内部数组。每项必须匹配 `huifu_id`、账户号 `acct_id` 和账户类型，不能混入重复账户。账户类型为 01 基本户、02 现金户、03 延时户、04 钱包户、05 充值户、09 营销户。状态 N 正常、C 关闭、F 冻结、D 销户。无状态时不推断为正常。

| 时点 | 总额 | 可用 | 冻结 |
| --- | --- | --- | --- |
| 当天 | `balance_amt` | `avl_bal` | `frz_bal` |
| 昨日日终 | `last_balance_amt` | `last_avl_bal` | `last_frz_bal` |

平台表将昨日三项列为必填，当前成功示例只展示当天一组。SDK 接受至少一组完整的金额，按整数分核对每组总额等于可用加冻结。金额原文为两位小数元字符串。`control_bal` 已包含在冻结金额中，不能重复叠加。未回显 `acct_date` 时结果不补造该日期。时间归属必须结合保存的请求和对账记录确认。

[签名回包、内层列表与金额一致性测试](../huifu/balance_test.go)

## 聚合交易版本

下表依据汇付的 `dg-payment-skills` 离线资料中聚合下单、支付查询、退款、退款查询、关单及关单查询各自的字段表整理。旧方法采用 Go SDK v1.0.36 的生成结构。选用签约产品的固定版本，遇到未知结果时沿用该版本查单，不自动改路径重试。

| GoPay 方法 | POST 路径 | 请求和回显的区分 |
| --- | --- | --- |
| `JSPay` | `/v2/trade/payment/jspay` | 旧版正扫，保留 `JSPayRequest` |
| `ScanpayQuery` | `/v3/trade/payment/scanpay/query` | 使用 `org_req_date` 和 `org_req_seq_id` 等原支付定位字段 |
| `ScanpayRefund` | `/v3/trade/payment/scanpay/refund` | 官方结构用扩展字段传原流水 |
| `ScanpayRefundQuery` | `/v3/trade/payment/scanpay/refundquery` | 按原退款流水查询 |
| `V4TradePaymentCreate` | `/v4/trade/payment/create` | `req_seq_id`、`huifu_id`、`goods_desc`、`trade_type`、`trans_amt`，建议显式记录北京时间 `req_date` |
| `V4ScanpayQuery` | `/v4/trade/payment/scanpay/query` | `req_seq_id`、`hf_seq_id`、`out_ord_id` 三选一。按支付请求号查时本入口要求 `req_date` |
| `V4ScanpayRefund` | `/v4/trade/payment/scanpay/refund` | 新退款号和日期，`ord_amt` 为本次退款元金额。原支付日期及 `org_req_seq_id`、`org_hf_seq_id`、`org_party_order_id` 之一 |
| `V4ScanpayRefundQuery` | `/v4/trade/payment/scanpay/refundquery` | `org_req_seq_id`、`org_hf_seq_id`、`mer_ord_id` 三选一，定位退款。按汇付退款全局流水查可省略 `org_req_date` |
| `V2ScanpayClose` | `/v2/trade/payment/scanpay/close` | 新请求日期、流水，原支付日期及原请求号或汇付流水。另保留 `ScanpayClose` 结构体入口 |
| `V2ScanpayCloseQuery` | `/v2/trade/payment/scanpay/closequery` | 按原支付定位，`trans_stat` 是关单状态，`org_trans_stat` 是原交易状态 |

```mermaid
sequenceDiagram
    participant M as 商户
    participant G as GoPay
    participant H as 汇付
    M->>G: 下单 PAY 和支付金额
    G->>H: V4 create
    H-->>G: 已签名的受理结果
    G-->>M: 保存 PAY 日期和调起参数
    M->>G: 按 req_seq_id 等于 PAY 查询
    G->>H: V4 scanpay/query
    H-->>G: 支付状态和 trans_amt
    G-->>M: 核对原支付后再决定是否退款
    M->>G: 退款 REF 和原支付 PAY
    G->>H: V4 refund，金额使用 ord_amt
    H-->>G: 受理或业务错误
    G-->>M: 保留 REF 和退款日期
    M->>G: 按 org_req_seq_id 等于 REF 查询
    G->>H: V4 refundquery
    H-->>G: 退款状态和 ord_amt
    G-->>M: 保留 actual_ref_amt 等独立字段
```

### 下单渠道字段

`method_expand` 只放当次交易的渠道参数。它和 `terminal_device_data`、`acct_split_bunch` 等对象都可以传 `gopay.BodyMap` 或一份原始 JSON 对象字符串。补贴明细 `combinedpay_data` 使用数组。版本化方法会将结构化扩展编码为一层字符串，拒绝空对象、重复键和重复包裹的支付类型。请求不传响应侧的 `tx_metadata`。

| 支付方式 | 最小渠道校验 |
| --- | --- |
| `T_JSAPI`、`T_MINIAPP` | 绑定当前应用的 `sub_openid`，应用匹配关系由接入方核实 |
| `A_JSAPI` | `buyer_id` 和 `buyer_logon_id` 二选一 |
| `U_JSAPI` | `qr_code`、`user_id` 和真实 `customer_ip` |
| `T_MICROPAY`、`A_MICROPAY`、`U_MICROPAY` | 实时采集的 `auth_code`，微信为 18 位数字 |
| `T_APP`、`A_NATIVE`、`U_NATIVE` | 根据商户产品权限填可选参数 |

以上六个版本化方法及 `ValidateTradeRequest` 只做已知协议校验。字段合法不能证明用户授权、设备报备、分账权限或商户已开通对应版本。交易查询的 `I`、`P` 分别为初始和处理中，`S`、`F` 表示该项交易成功或失败。受理码 `00000100` 不能用作到账证明。部分接口可能不回显服务订单号、终端订单号或退款申请原单字段，缺少证据时用已保存的请求流水、日期、商户和金额继续查证。

## 原始 JSON 验签

汇付的[开发指南](https://paas.huifu.com/open/doc/guide/#/api_v2jqyq)对 V2 同步返回要求按参数名排序，异步返回无须排序。[BSPay Go SDK v1.0.36](https://github.com/huifurepo/bspay-go-sdk/blob/v1.0.36/BsPaySdk/http.go)采用原始 `data` 字节。[官方 PHP 工具](https://github.com/huifurepo/bspay-php-sdk/blob/master/BsPaySdk/core/BsPayTools.php)另有 `verifySign_sort`。按产品联调证据固定选择一种模式。

| `Config.ResponseSignMode` | 同步验签原文 | 使用边界 |
| --- | --- | --- |
| 空或 `ResponseSignRaw` | `data` 原始 JSON，保留与 Go SDK 兼容的 HTML 转义处理 | 默认，保留旧客户端行为 |
| `ResponseSignSorted` | `data` 第一层按 ASCII 字典序排列并紧凑编码。数值保留尾零，嵌套 JSON 字符串不重排 | 仅限要求此规则的同步接口 |

`NewClient` 和 `NewVerifier` 共用同一配置。两种模式都不自动回退。`Response.DataRaw` 保留平台原始数据。`VerifyCallback` 和 `VerifyFormCallback` 始终校验原始 `resp_data`，不使用同步排序。`VerifyDataSignature` 是独立原文入口。同一份签名样本在两种模式之间的差异见[RSA 和 SM2 测试](../huifu/sign_test.go)。

回调和同步响应中的 `data` 可能包含金额尾零、嵌套 JSON 和扩展字段。验签前不能把 `data` 解析到 `map[string]any` 后重新序列化。调用 `VerifyDataSignature` 或 `VerifyCallback` 时直接传原始响应字节，业务再核对原订单和金额。

```mermaid
flowchart TD
    A[收到响应或回调] --> B[限制原始 body 大小]
    B --> C[取出原始 resp_data]
    C --> D[按平台字段验签]
    D -->|失败| X[拒绝，不读取金融字段]
    D -->|通过| E[保留 json.Number 和原始数据]
    E --> F[核对签名内商户和已保存的原请求]
    F --> G[业务幂等并按原单查证]
```

## 金额和状态

汇付不同产品的金额字段可能是元字符串或扩展字段。SDK 保留原始字面量，业务层统一按当前支付契约转换一次。同步受理码、支付状态、退款状态和结算状态要分开处理。

- 下单成功表示拿到支付参数
- 关单成功表示平台接受关单操作
- 退款受理成功表示退款请求被接受
- 回调或查单终态才可以更新资金状态
- 网络超时必须使用原请求号查单

## 官方依赖问题审查

官方 [`bspay-go-sdk`](https://github.com/huifurepo/bspay-go-sdk) 的开放 Issue 涉及 logger 暴露、923 状态错误和 pkg.go.dev 文档。GoPay 因此不使用它的默认全局日志和 HTTP 行为作为业务边界。官方 SDK 升级时必须重新运行 `huifu` 的签名、响应体、身份和回调 fixture。
