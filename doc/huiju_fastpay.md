# 汇聚快捷支付

本页整理《汇聚支付快捷协议支付 API 文档 V1.6》（2026-11-05）、《快捷直接支付 API 接口文档 V1.2》（2025-07）及《快捷人脸核身对接指引》。签约、付款、退款、通知各有自己的订单号、状态和签名范围。网银使用[独立协议](huiju_netbank.md)。

## 版本沿革

| 资料版本 | 变化 | 接入注意事项 |
| --- | --- | --- |
| 协议支付 V1.3 | 退款及查询增加资金账户 | 记录实际采用的 `funds_account` |
| 协议支付 V1.4 | 签约短信、无短支付、有短支付短信增加核身业务号 | `face_trx_no` 需来自本次已核实且未使用的核身记录 |
| 协议支付 V1.5 | 增加 RSA2 | 按商户签约类型选择 2 或 3 |
| 协议支付 V1.6 | 签约短信中金额改为可选 | 留空时不传 `order_amount`，有值时只作为校验金额 |
| 直接支付 V1.2 | 支持分期和退款资金账户 | 已取得的直接支付表固定签名类型 2。核身业务号另见对接指引 |
| 查单报文 1.1 | 快捷支付查单返回 `order_amount` | 按原商户订单号、原交易时间和金额核对，平台单号可用时也核对 |

## 网关、签名和敏感字段

网关为 `https://api.joinpay.com`。发送 UTF-8 JSON，`data` 是一份 JSON 字符串。外层字段按 ASCII 顺序拼为原值 `key=value` 对，使用 `&` 连接，排除 `sign` 和 `sec_key`。直接对收到的原始 `data` 字符串验签，不能解析重排后再生成签名原文。签名类型 2 对应协议规定的 RSA 兼容算法，类型 3 对应 RSA2。请使用已签约算法，不自动切换。

签验层使用每次请求独立生成的会话密钥加密指定字段，密文参与签名，平台公钥加密后的会话密钥放在 `sec_key`。涉及姓名、证件、卡号、手机号、签约号、有效期和安全码时使用专用请求对象，避免将明文直接放入 `DoRequest` 的业务字段。短信验证码只用于本次指令，不打印、不写入命令行历史或测试样本。

## 方法和字段

| 能力 | 路径 · 版本 | method | GoPay |
| --- | --- | --- | --- |
| 签约短信 | `/fastpay` · 1.0 | `fastPay.agreement.signSms` | `AgreementSignSms` |
| 确认签约 | `/fastpay` · 1.0 | `fastPay.agreement.smsSign` | `AgreementSmsSign`、`AgreementSmsSignFor` |
| 银行网关签约 | `/fastpay` · 1.0 | `fastPay.agreement.gwSign` | `AgreementGwSign` |
| 签约或解约查询 | `/fastpay` · 1.0 | `fastPay.agreement.qrySign` | `AgreementQuerySign`、`QueryAgreementDetail` |
| 无短支付 | `/fastpay` · 1.0 | `fastPay.agreement.pay` | `AgreementPay` |
| 支付短信 | `/fastpay` · 1.0 | `fastPay.agreement.paySms` | `AgreementPaySms` |
| 确认扣款 | `/fastpay` · 1.0 | `fastPay.agreement.smsPay` | `AgreementSmsPay` |
| 解约 | `/fastpay` · 1.0 | `fastPay.agreement.unSign` | `AgreementUnSign` |
| 直接支付短信 | `/fastpay` · 1.0 | `fastPay.direct.paySms` | `DirectPaySms` |
| 直接支付确认 | `/fastpay` · 1.0 | `fastPay.direct.smsPay` | `DirectSmsPay` |
| 查单 | `/query` · 1.1 | `fastPay.query` | `Query`、`QueryFastpayDetail` |
| 退款 | `/refund` · 1.0 | `fastPay.refund` | `Refund`、`SubmitFastpayRefund` |
| 退款查询 | `/refund` · 1.0 | `refund.query` | `QueryFastpayRefund`、`QueryFastpayRefundDetail` |

### 签约与解约

```mermaid
sequenceDiagram
    participant U as 持卡人
    participant B as 接入方
    participant H as 汇聚
    alt 协议签约短信
        B->>H: signSms 身份和卡要素
        H-->>B: 签约短信受理结果
        U->>B: 主动输入验证码
        B->>H: smsSign 原签约号和验证码
        H-->>B: 签约结果和 sign_no
    else 银行网关签约
        B->>H: gwSign 身份和银行参数
        H-->>B: REDIRECT 地址或 POST 参数
        B-->>U: 拉起银行签约
        H-->>B: 已签名签约通知
    end
    B->>H: qrySign 按签约请求号查询
    H-->>B: op_type 01 和业务状态
    opt 用户发起解约
        B->>H: unSign 独立解约请求号
        B->>H: qrySign 按解约请求号查询
        H-->>B: op_type 02 和业务状态
    end
```

- `mch_order_no` 最多 32 位字母、数字、下划线。短信确认复用原签约请求号。交易商户号 `mch_no_trade` 最多 15 位，若发短信时使用，确认时用 `AgreementSmsSignFor` 校验回显。
- 签约短信需要原始请求时间、持卡人姓名、证件类型和号码、银行卡号与预留手机。证件类型为文档附表 7.2 中的 1–12。信用卡有效期格式 `YY/MM`，与安全码成对提供。分期签约 `sign_way=3`，普通签约不传。
- 网关签约的姓名最多 20 字符，证件号最多 50 字符，借记卡类型 1，贷记卡类型 2。该版本仅列 `GRCB`、`CMBC`、`PINGANBANK`、`CGB`。必须传回跳地址，通知地址可选，最大长度均为 255。默认 `REDIRECT`，使用 `POST` 时返回 `post_params.url` 和 `post_params.epccGwMsg`。禁止直接渲染不可信 HTML。
- 查询时 `op_type=01` 为签约，`02` 为解约。状态 `status=01` 为已创建，`02` 成功，`03` 失败。网关签约通知通过 `VerifyAgreementNotifyDetail` 绑定原商户单号和平台流水。签约号单独保管，常规 JSON 输出不包含它。

## 扣款、查单和退款

```mermaid
flowchart TD
    A[从原交易记录选择产品] --> B{已签约}
    B -->|是| C{本次是否需要短信}
    C -->|否| D[协议无短支付]
    C -->|是| E[协议支付短信]
    B -->|直接支付| F[直接支付短信]
    E --> G{是否返回 JS100043}
    F --> G
    G -->|是| H[完成人脸核身并查证]
    H --> I[附核身流水继续对应短信流程]
    G -->|否且短信已受理| J[用户确认验证码]
    I --> J
    J --> K[按原产品确认扣款]
    K --> L[验签支付通知或查单]
    D --> L
    L --> M{原支付成功}
    M -->|是且需退款| N[生成独立退款号并申请退款]
    N --> O[按原退款请求号查证]
    M -->|待确认| P[沿用原请求号查证]
```

支付申请需要商户单号、金额、原交易时间、商品描述和异步通知地址。金额为元字符串，整数部分最多 10 位，固定两位小数。商品描述最多 60 字符，透传参数最多 50 字符。协议扣款和解约在 `sign_no` 和 `bank_card_no` 中选择一个。平台允许优先使用签约号，GoPay 对同时给出两项的歧义请求返回错误。分期支持 3、6、9、12、18、24、36 期，贴息方式为 0、1、2，卡种资格由渠道核实。

支付短信确认沿用原来的商户订单号、报备商户号和下单时间。调用 `VerifySMSReceipt(ctx, raw, expected)` 可单独复验申请短信时保存的原始同步响应。预期方法只接受 `fastPay.agreement.signSms`、`fastPay.agreement.paySms` 或 `fastPay.direct.paySms`。核对原申请号、汇聚流水、报备商户和支付金额。接口没有回显方法或原始时间时，签名无法单独证明这两个字段，接入方仍需保留可信的请求记录。

若短信申请明确返回 `JS100043`，按[核身对接指引](huiju_face.md)完成本次用户核身。短信申请成功、签约成功、扣款受理和最终付款是不同的结果。

```go
original := huiju.FastpayQueryReq{
    OrderNo: orderNo, OrgReqTime: orderTime, JpOrderNo: platformNo,
}
p, err := client.QueryFastpayDetail(ctx, original, "1.20")
if err != nil {
    return err
}
if p.Status == "P1000" {
    // 已验证支付结果，接入方继续核对本地订单和幂等状态。
}
```

协议 V1.6 表 4-35 的请求时间必须来自原单。仅按商户单号调用 `Query` 时，接口返回已验签的原始回执，保留格式合法的 `org_mch_req_time` 回显，不用该值覆盖原单时间。低层结果不代表付款成功。使用平台流水或同时提供两个定位键时仍核对时间。需要严格核对原时间、金额、订单号、成功时间与银行流水时使用 `QueryFastpayDetail`，CLI 也走这条路径。

| 场景 | 状态 | 证据 |
| --- | --- | --- |
| 同步受理 | `resp_code=SUCCESS` 且 `biz_code=JS000000` | 继续检查本接口的业务数据。失败或未知时不能按成功处理 |
| 快捷支付 | `P1000` 成功、`P2000` 失败、`P3000` 处理中、`P4000` 取消、`P5000` 风控阻断、`P6000` 关闭 | 查单核对原时间、商户单号或汇聚流水和金额。成功需支付时间及银行流水 |
| 快捷退款 | `100` 成功、`101` 失败、`102` 已创建 | 查单和通知使用原退款请求号、退款金额及已知的退款流水。终态需退款完成时间与方式 |
| 后台通知 | 支付 `order_status`、退款 `refund_status`、签约 `status` | 按预先选定的产品路由使用独立验签方法。不能接受多个状态字段并存的报文 |

`SubmitFastpayRefund` 的原支付金额只用于本地校验，退款金额必须为正且不大于原金额。保存本次退款请求号 `refund_order_no`、原商户单号 `org_mch_order_no` 和原下单时间 `org_mch_req_time`。退款申请号上限 30 位，查询表允许 32 位。退款资金账户可选 `SETTLED` 或 `ADVANCE`。退款查询不会重新发送原支付或收款资料。

V1.6 第 61 个 PDF 页面中，原交易时间的长度栏与示例格式不一致。接口使用完整的 `yyyy-MM-dd HH:mm:ss`。第 65–66 个页面的退款通知示例出现支付字段，解析依据退款字段表、状态附录及独立签名样本，不能据此把支付通知当作退款成功。

签约和支付通知可靠接收后返回小写 `success`，不追加引号或换行。两类通知的补发间隔为 15、60、120、300、600 秒。核身通知的投递间隔不同，见[核身说明](huiju_face.md)。

[请求校验测试](../huiju/fastpay_validate_test.go) · [签约回执测试](../huiju/fastpay_agreement_result_test.go) · [支付和退款查证测试](../huiju/fastpay_result_test.go)
