# 汇聚支付协议矩阵

先按原订单的签约产品、请求路径和报文版本选择方法，再核对该接口自己的必填字段、签名原文和返回状态。商户号、密钥、真实账户和未脱敏回调不进入文档或测试仓库。

[客户端和调用示例](huiju.md) · [聚合支付](#聚合支付) · [旧协议](#旧-action-兼容协议) · [快捷支付](huiju_fastpay.md) · [人脸核身](huiju_face.md) · [网银](huiju_netbank.md) · [委托付款](huiju_remit.md) · [密钥](#密钥配置和资料处理边界) · [命令行](cli.md)

## 资料和产品入口

从[汇聚首页](https://www.joinpay.com/)进入产品中心的[产品大全](https://www.joinpay.com/pages/product.html)，分别查看[聚合支付](https://www.joinpay.com/pages/aggregatePay.html)、[网银支付](https://www.joinpay.com/pages/netSilverPay.html)和[委托付款](https://www.joinpay.com/pages/alternativePay.html)。官网用于确认产品和接入模式，字段及版本以对应接口资料为准。

| 资料 | 重点章节 | 代码或说明 |
| --- | --- | --- |
| 汇聚支付聚合支付 API 接口文档 V2.6.12 | 第 4.1–4.7 节，收款、退款、资金解冻和发货管理 | [收款](../huiju/aggregate.go)、[退款](../huiju/refund.go)、[资金](../huiju/funds.go) |
| 聚合支付（关单）API 接口文档 V1.2 | 第 2、3、4 节，旧关单字段与附录产品码 | [LegacyClose](../huiju/legacy_close.go) |
| 汇聚支付快捷协议支付 API 文档 V1.6 | 第 4、7 节，签约、支付、解约、查单和退款 | [协议支付与 V1.3 变更](huiju_fastpay.md) |
| 快捷直接支付 API 接口文档 V1.2 | 第 4 节，直接支付短信和确认 | [直接支付](../huiju/fastpay_direct.go) |
| 网银产品 API 接口文档 V1.15 | 第 4、7 节，网银表单与结果 | [网银独立协议](huiju_netbank.md) |
| 快捷人脸核身对接指引 | 签约前核身、支付短信触发核身、App 和小程序入口 | [两条交互时序](huiju_face.md) |
| 汇聚支付人脸核身接口 V1.0.2 | 第 4 节，申请、跳转、通知和查询 | [核身客户端](../huiju/fastpay_face.go) |
| 委托付款 API 接口 V2.0.1 | 第 4、5、7 节，单笔、批量、签名、状态 | [委托付款协议](huiju_remit.md) |
| 配置及获取密钥、RSA 工具压缩包 | 后台产品区域、商户公钥上传及平台公钥获取 | [密钥配置](#密钥配置和资料处理边界) |

## 网关与协议

| 接口族 | 网关和路径 | 报文 | 签验边界 |
| --- | --- | --- | --- |
| 聚合 | `trade.joinpay.com/tradeRt/*` | POST 表单，响应为 JSON | MD5 或约定 RSA，按各接口的签名位置取值 |
| 旧聚合 | `www.joinpay.com/trade/*.action` | POST 表单 | 独立固定字段序列，不能复用新版响应表 |
| 协议、直接支付 | `api.joinpay.com/fastpay`、`/query`、`/refund` | JSON，外层 `data` 为字符串 | 按产品选择签名类型，卡要素和协议号分别密封 |
| 网银 | `api.joinpay.com/netpay`、`/query`、`/refund` | 预下单返回浏览器表单，查单退款为 JSON | 网银资料 V1.15 固定类型 2 |
| 人脸核身 | `api.joinpay.com/user` | JSON，报文 1.0 | 姓名和证件编号密封，后台回调另验签 |
| 委托付款 | `api.joinpay.com/remit` | JSON，报文 2.0 | 类型 2 或 3，批量付款逐笔加密账户与姓名 |

```mermaid
flowchart TD
    A[从原订单读出产品和版本] --> B{协议族}
    B -->|聚合或旧协议| C[JoinClient]
    B -->|快捷 网银 核身 委托付款| D[FastpayClient]
    C --> E[按操作固定字段顺序]
    D --> F[加密敏感字段并签名 JSON 报文]
    E --> G[只发送一次]
    F --> G
    G --> H{验签和原单核对}
    H -->|失败或超时| I[保留未确认状态并查原单]
    H -->|通过| J[按各产品状态判断受理或终态]
```

## 聚合支付

### 当前入口

| 能力 | 路径 | 请求版本 | SDK 方法 | 终态依据 |
| --- | --- | --- | --- | --- |
| 统一下单 | `/tradeRt/uniPay` | `2.6` | `AggregatePrepay` | 签名、商户、原单、金额、币种、产品和响应码 |
| 订单查询 | `/tradeRt/queryOrder` | `2.6` | `AggregateQuery` | 签名、商户、原单、金额和订单状态 |
| 退款申请 | `/tradeRt/refund` | `2.3` 或 `2.4` | `SubmitRefundV23`、`SubmitRefund` | 签名、原单、退款号、金额、状态和响应码 |
| 单笔退款查询 | `/tradeRt/queryRefund` | `2.3` 或 `2.4` | `AggregateRefundQueryV23`、`AggregateRefundQuery` | 签名、退款号、退款金额、状态和响应码 |
| 订单退款明细 | `/tradeRt/queryRefundInfo` | `2.3` 或商户约定格式 | `QueryRefundInfo`、`QueryRefundInfoWithoutVersion` | 签名、原单、汇总金额和原始退款列表 |
| 关单 | `/tradeRt/closeOrder` | `1.0` | `AggregateClose` | 签名、原单、产品和 `ra_Code` |
| 资金管控查询 | `/tradeRt/queryFundsControlOrder` | `1.0` | `QueryFunds` | 签名、原单、资金状态 |

### 金额规则

聚合协议的金额单位是元，字符串保留两位小数。GoPay 不使用浮点数参与签名或金额核对。

```mermaid
sequenceDiagram
    participant B as 业务
    participant G as GoPay
    participant K as 签验层
    participant J as 汇聚
    B->>G: 原订单、金额、产品和商户范围
    G->>K: 请求签名
    K-->>G: hmac 或 RSA 签名
    G->>J: form 请求
    J-->>G: JSON 响应
    G->>K: 验证响应签名
    G->>G: 核对商户、订单、金额、产品和状态
    G-->>B: 只返回已认证证据
```

### 签名顺序

聚合请求和响应都排除 `hmac`，按各自协议的签名位置拼接原始字段值。MD5 模式追加约定的商户密钥，RSA 模式按约定的非对称签名配置处理。旧 `.action` 也有各自的固定序列。快捷协议使用外层 `key=value`，不要混用。

详见[请求字段](../huiju/aggregate.go)、[查单签验](../huiju/query_verified.go)和[退款版本测试](../huiju/refund_test.go)。

| 接口 | 请求签名字段 | 主要响应签名字段 |
| --- | --- | --- |
| `uniPay` | `p0_`、`p1_`、`p2_`、`p3_`、`p4_`、`p5_`、`p6_`、`p7_`、`p8_`、`p9_`、所用的 `q1_` 至 `qn_` 字段 | `r0_Version` 至 `rd_Pic`，按 [14 个签名位置](../huiju/union_app.go) |
| `queryOrder` | `p0_Version`、`p1_MerchantNo`、`p2_OrderNo` | `r0_Version`、`r1_MerchantNo`、`r2_OrderNo`、`r3_Amount`、`r4_ProductName`、`r5_TrxNo`、`r6_BankTrxNo`、`r7_Fee`、`r8_FrpCode`、`ra_Status`、`rb_Code`、`rc_CodeMsg` 及剩余文档字段 |
| `refund` | `p0_Version` 至 `p6_NotifyUrl`、`pa_FundsAccount` | `r0_Version`、`r1_MerchantNo`、`r2_OrderNo`、`r3_RefundOrderNo`、`r4_RefundAmount`、`r5_RefundTrxNo`、`ra_Status`、`rb_Code`、`rc_CodeMsg`、`re_FundsAccount` |
| `queryRefund` 2.3 | `p0_Version`、`p1_MerchantNo`、`p2_RefundOrderNo` | 13 个字段，最后是 `re_FundsAccount` |
| `queryRefund` 2.4 | `p0_Version`、`p1_MerchantNo`、`p2_RefundOrderNo` | 14 个字段，末尾增加 `rf_RefundDiscountAmount` |

## 下单产品条件

按 V2.6.12 第 20–31、73–76 个 PDF 页面整理。当前 `tradeRt/uniPay` 请求的 `p0_Version` 固定为 `2.6`。商户号最多 15 字符，原单号由字母、数字和下划线组成，最长 50 位。`p3_Amount` 为正数元字符串，两位小数。币种 `p4_Cur=1`，`p5_ProductName`、`qa_TradeMerchantNo` 必填。`p6_ProductDesc` 最长 300 字符，`p7_Mp` 最长 100 字符，`p9_NotifyUrl` 使用 HTTPS。

| 产品或条件 | 需要检查的字段 |
| --- | --- |
| `WEIXIN_GZH`、`WEIXIN_XCX` | `q5_OpenId` 与 `q7_AppId` 均必填 |
| `WEIXIN_APP`、`WEIXIN_APPMAX`、`WEIXIN_H5MAX`、`UNIONPAY_WXMP` | `q7_AppId` 必填，最长 50 字符。MAX 产品使用已报备的小程序应用标识 |
| 微信、支付宝、京东、QQ、银联付款码 | `q6_AuthCode` 为最多 80 位数字。微信与支付宝还需 `q8_TerminalNo` 和 `ql_TerminalIp` |
| `ALIPAY_FWC` | `qb_buyerId` 为 2088 开头的 16 位数字 |
| `ALIPAY_H5` | `q9_TransactionModel` 可选 `MODEL1`、`MODEL2`、`MODEL3`，对应 HTML、直接跳转和 URL |
| 主扫产品 | `q4_IsShowPic` 为空或 1，只在 `_NATIVE` 产品申请二维码图片 |
| `UNIONPAY_H5`、`UNIONPAY_WXMP` | 支持 `p8_ReturnUrl`，云微小程序也可使用小程序页面路径。`qm_ContractId` 只用于云微小程序 |
| 花呗分期 | `qh_HbFqNum` 为正整数，`qi_FqSellerPercen` 如提供只能是 0。具体期数取决于商户签约 |

`qk_DisablePayModel` 使用产品表中的单个代码。微信和非聚分期银联支持 `no_credit`，支付宝支持 `balance`、`moneyFund`、`debitCardExpress`、`creditCard`、`pcredit`、`pcreditpayInstallment`、`credit_group`。兼容产品码 `WEIXIN_APP3`、`WEIXIN_H5_PLUS` 保持原值，不重写成新版产品。原 `.action` 关单仍按独立附录选码。

### 原始 JSON 扩展

`qj_DJPlan` 是最多 500 字符的点金计划。主标题最长 10 字符，两条副标题各 19 字符，备注 22 字符。`hyperlink_location` 需指向实际给出的主标题、副标题或备注，并同时提供 `hyperlink`。

`qn_SpecialInfo` 按本次请求选择字段，SDK 只检查原始数据的解析视图，签名和发送仍用传入的字符串。

| 字段 | 场景 |
| --- | --- |
| `trade_component_order_id` | 支付宝服务窗交易组件 |
| `front_url`、`supp_bank_name`、`limit_num` | `UNIONPAY_JFQCOM` 或 `UNIONPAY_JFQMCH` 聚分期。银行和期数分别使用逗号分隔 |
| `user_ip`、`logo_url` | 用户 IP。LOGO 适用于微信 APPMAX、H5MAX |
| `order_push_identity` | 微信或支付宝。仅传已获授权的 `name`、`cert_type=IDCARD` 和 `cert_no`，不记录证件资料 |
| `unionpay_Ebankcode` | 银联 App 或统一收银台直通银行代码，字段大小写按原协议 |
| `scene_info`、`discount_code` | 云微小程序，03 小程序或 04 公众号，优惠码按活动提供 |
| `is_invoice` 等开票字段 | 见[开票字段表、金额和折扣行](huiju_invoice.md) |

[产品条件和签名原文测试](../huiju/aggregate_validate_test.go) · [开票校验测试](../huiju/aggregate_invoice_test.go)

## 退款版本矩阵

| 操作 | 2.3 | 2.4 |
| --- | --- | --- |
| 申请 | `SubmitRefundV23`，要求通知地址 | `SubmitRefund` 或 `AggregateRefund` |
| 同步响应 | `r0_Version=2.3`，10 个响应签名位置 | 当前文档请求为 2.4，同步表仍出现 2.3，兼容接受 2.3/2.4 |
| 单笔查询 | `AggregateRefundQueryV23`，13 个位置 | `AggregateRefundQuery`，14 个位置 |
| 退款通知 | `VerifyRefundNotifyV23`，12 个位置 | `VerifyRefundNotify`，15 个位置 |

受理成功不等于退款到账。`ra_Status=100` 且 `rb_Code=100` 才是平台报告成功。`ra_Status=102` 仍需查单，`ra_Status=101` 需要保留失败码。网络超时、缺签或身份错配不能自动补发同一退款。

## 订单维度退款明细

`QueryRefundInfo` 发送 `p0_Version=2.3`、`p1_MerchantNo` 和 `p2_OrderNo`。仅在签约格式与官方无版本示例一致时使用 `QueryRefundInfoWithoutVersion`，只传商户号和原支付订单号。两个入口都不回退到另一种格式。详细来源见[退款查询示例](huiju.md#按原支付单查询所有退款)。返回的 `r7_RefundInfo` 是一个 JSON 数组字符串。官方 Java 示例给出了四个汇总金额和数组字段，但没有给出数组行的稳定字段表。

GoPay 的处理边界是以下几步。

1. 先验签外层响应原始字段
2. 核对商户号和原支付订单号
3. 核对原订单金额和剩余可退金额
4. 保留 `r7_RefundInfo` 原始字符串
5. 再用有界、有序 JSON 数组解析器读取明细
6. 不替明细行猜测业务字段含义

```mermaid
flowchart TD
    A[QueryRefundInfo] --> B[验签外层响应]
    B -->|失败| X[拒绝并保留待核对]
    B -->|通过| C[核对商户和原支付单号]
    C --> D[核对原订单金额与剩余可退金额]
    D --> E[保留 r7_RefundInfo 原字符串]
    E --> F[有界解析 JSON 数组]
    F --> G[按原顺序返回 BodyMap 列表]
    G --> H[单笔退款仍按退款号查询终态]
```

## 发货管理与通知

| 入口 | 签名位置 | 核对项 |
| --- | --- | --- |
| `VerifyPaymentNotify` | 2.6 通知表 21 个位置 | 版本、商户、支付单、人民币金额、支付状态、支付流水和实际返回的产品字段 |
| `VerifyRefundNotifyV23`、`VerifyRefundNotify` | 12 或 15 个位置 | 独立退款号、原支付单、退款金额、流水和终态 |
| `QueryFundsDetail` | 发货资金查询 1.0，14 个响应位置 | 仅请求原支付单号，核对订单金额、平台流水、资金状态和成功码 |
| `VerifyUnfreezeNotifyDetail` | 解冻通知 9 个位置 | 原单、支付流水、订单金额、手续费、冻结金额、可选退款额、解冻金额与时间 |
| `VerifyPlatformRefundNotifyDetail` | 平台退款通知 1.0，8 个位置 | 原单、平台退款单、两笔金额、退款时间和发货资金状态 |

`QueryFunds` 支持查看可选字段不完整的已签名响应。接入方若需要原单证据应选 `QueryFundsDetail`。解冻通知没有 `r0_Version`。平台退款的 `r7_OrderStatus` 以及资金查询的 `ra_Status` 均为 100 已解冻、101 已冻结。普通退款的 `ra_Status` 使用不同含义。

```mermaid
sequenceDiagram
    participant A as 接入方
    participant G as GoPay
    participant H as 汇聚
    A->>G: 原支付商户单号及期望金额
    G->>H: queryFundsControlOrder
    H-->>G: 已签名资金信息
    G-->>A: 资金状态及原支付流水
    alt 解冻通知
        H->>A: 原始查询串
        A->>G: VerifyUnfreezeNotifyDetail
        G-->>A: 核对解冻金额和时间
    else 平台退款通知
        H->>A: 原始通知
        A->>G: VerifyPlatformRefundNotifyDetail
        G-->>A: 原单和退款金额及发货资金状态
    end
    A-->>H: 可靠接收后应答 success
```

GET 通知传原始查询串，不带问号。POST 表单传原始正文。SDK 只解码一次，不混合 URL 和表单参数。通知在验签和幂等接收完成后按协议回写小写 `success`。代码与完整样本见[通知](../huiju/notify.go)、[发货资金](../huiju/funds.go)及[回归测试](../huiju/funds_test.go)。

## 旧代付协议

104 单笔代付、105 单笔代付查询、106 批量代付、107 批量查单及 108 余额查询的签名和返回码见[旧代付与账户查询](huiju_legacy_payout.md)。这些接口与 `/remit` 不共用版本或应答格式。

## 旧 `.action` 兼容协议

使用已保存的原商户配置和对应的旧协议接口。除旧关单可注入签验服务外，以下接口仍要求本地商户密钥。

| 方法 | 路径 | 请求签名 | 响应处理 |
| --- | --- | --- | --- |
| `UniPayApi` | `/trade/uniPayApi.action` | 固定字段顺序 | HMAC、商户、订单、金额、币种、产品 |
| `Refund` | `/trade/refund.action` | 旧聚合字段顺序 | HMAC、商户、原单、退款号、金额 |
| `QueryOrder` | `/trade/queryOrder.action` | 旧聚合字段顺序 | HMAC、商户、原单 |
| `QueryRefund` | `/trade/queryRefund.action` | 旧退款查询顺序 | HMAC、商户、退款号 |
| `OnlinePay` | `/gateway/gateway_init.action` | 旧网银签名 | 只返回页面，不代表付款成功 |

## 关单

| 版本 | 请求 | 受理和后续查证 |
| --- | --- | --- |
| 新版 `AggregateClose` | `/tradeRt/closeOrder`，`p0_Version=1.0`、商户、原支付订单号、原产品 | 核对签名、版本、商户、原单、可选产品回显及 `ra_Code=100` |
| 旧版 `LegacyClose` | `/trade/closeOrder.action`，无版本字段，可传 `p4_TrxNo` | 只回显商户，`ra_Status` 与 `rb_Code` 均须为 100，随后按原协议查单 |

旧关单 V1.2 的请求签名顺序为 `p1_MerchantNo`、`p2_OrderNo`、`p3_FrpCode`、`p4_TrxNo`。响应按 `r1_MerchantNo`、`ra_Status`、`rb_Code`、`rc_CodeMsg` 校验。商户号最多 15 位，原单和流水最多 50 位。签名算法由商户与平台的配置决定。使用外部 `AggregateSecurity` 时操作名为 `legacyClose`，不得套用新版响应字段。

| V1.2 渠道 | 可用的原支付产品码 |
| --- | --- |
| 微信 | `WEIXIN_NATIVE`、`WEIXIN_CARD`、`WEIXIN_APP`、`WEIXIN_APP2`、`WEIXIN_H5`、`WEIXIN_GZH`、`WEIXIN_XCX` |
| 支付宝 | `ALIPAY_NATIVE`、`ALIPAY_CARD`、`ALIPAY_APP`、`ALIPAY_H5`、`ALIPAY_FWC`、`ALIPAY_SYT` |

V1.2 的响应码表将 `10083003` 同时用于已关闭和交易成功的情形。该码不能确定订单最终状态，应回到原交易查证。旧关单不自动切换新版，后者也不降级到旧版。详见[新版测试](../huiju/aggregate_close_test.go)和[旧版测试](../huiju/legacy_close_test.go)。

```mermaid
flowchart TD
    A[核实原单未支付且支持关单] --> B{原下单协议}
    B -->|tradeRt| C[AggregateClose]
    B -->|旧聚合| D[LegacyClose]
    C --> E[验签并核对原单]
    D --> F[验签并核对商户和两个成功码]
    E --> G[按原协议查单]
    F --> G
    G --> H[以已签名的实际订单状态为准]
```

## 接入方保留的资料

1. 在调用前保存商户、产品、订单号、退款号、金额、接口版本和幂等记录。
2. 使用 `WithContext` 或带 context 的方法设置取消范围。未知结果只查原单，不生成新号码重复付款或退款。
3. 验证原始通知，逐项核对已保存的原单和资金信息，再由接入方处理幂等、记账或对账。SDK 不持有业务数据库。
4. 对退款明细、快捷凭据、调起地址、收款账户和上游原始错误单独控制访问。普通日志不得直接记录完整报文。

## 密钥配置和资料处理边界

《配置及获取密钥》要求在商户后台完成短信验证，使用经确认的工具生成 2048 位 RSA 密钥并按 PKCS#8 保存私钥，上传商户公钥，再获取汇聚平台公钥。快捷、委托付款和聚合支付使用的后台密钥管理区域可能不同，接入时必须按产品协议选择对应区域。

`secret_key_tools_RSA_win(1).zip` 仅作人工准备密钥时的外部工具资料。本仓库不执行其中的 GUI 工具，不保存生成的私钥，不读取真实商户密钥，不把平台公钥或商户证书放入测试 fixture。测试只使用进程内生成的临时 RSA 密钥，并在测试结束后丢弃。

```mermaid
flowchart TD
    A[商户后台短信验证] --> B[本地生成 PKCS8 RSA 2048 密钥]
    B --> C[上传商户公钥]
    C --> D[获取汇聚平台公钥]
    D --> E{产品}
    E --> F[聚合签验配置]
    E --> G[快捷或委托付款新密钥配置]
    F --> H[只注入运行时密钥存储]
    G --> H
    H --> I[日志和仓库禁止出现明文密钥]
```
