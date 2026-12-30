# 汇聚网银支付

依据《网银产品 API 接口文档》V1.15（2025-07）。本文使用 `FastpayClient` 的网银方法。旧网银的 `gateway_init.action` 另见[兼容协议](huiju_protocols.md#旧-action-兼容协议)。此处与快捷协议支付分别核对版本。

## 路径和版本

| 能力 | 方法名 | 地址 | 报文版本 | GoPay |
| --- | --- | --- | --- | --- |
| 预下单 | `netPay.prePay` | `/netpay` | 1.0 | `ValidateNetbankPrePay`、`NetbankPrePayParams` |
| 支付查询 | `netPay.query` | `/query` | 1.1 | `NetbankQuery`、`QueryNetbankDetail` |
| 退款申请 | `netPay.refund` | `/refund` | 1.0 | `SubmitNetbankRefund` |
| 退款查询 | `refund.query` | `/refund` | 1.0 | `QueryNetbankRefundDetail` |
| 支付通知 | 后台异步回调 | 商户 `callback_url` | 以签约接口为准 | `VerifyNetbankPaymentNotify` |
| 退款通知 | 后台异步回调 | 退款 `callback_url` | 以签约接口为准 | `VerifyNetbankRefundNotify` |

固定网关为 `https://api.joinpay.com`，网银 V1.15 的签名类型为 `2`。SDK 不自动切换签名类型或回退版本。旧实现使用查询报文 1.0，确实需要旧报文时显式选择 `NetbankQueryV10`。

## 预下单与回跳

```mermaid
sequenceDiagram
    participant A as 接入方
    participant S as GoPay
    participant B as 用户浏览器
    participant H as 汇聚
    A->>S: NetbankPrePayParams
    S-->>A: 固定网关和签名参数
    A-->>B: 交付一次表单
    B->>H: POST /netpay
    H-->>B: 跳转至银行页面
    B->>B: 用户完成银行侧操作
    H-->>B: 跳转 page_url
    H->>A: callback_url 签名通知
    A->>S: 验证后台通知并匹配原单
    A->>S: QueryNetbankDetail
    S->>H: POST /query
    H-->>S: 已签名的支付状态
    S-->>A: 核对时间、产品、订单与金额
```

- 订单号 `mch_order_no` 最多 32 位，允许字母、数字和下划线。保存原始 `mch_req_time`，格式为 `yyyy-MM-dd HH:mm:ss`。
- 订单金额 `order_amount` 是正数元字符串，固定两位小数，整数最多十位。商品描述最多 60 字符。可选透传参数最多 50 字符。
- `pay_way_code` 使用签约的银行码，例如 `ICBC_NET_B2C`。返回的 `product_type` 表示个人网银 `NET_B2C` 或企业网银 `NET_B2B`。银行码与产品类型分开保存。
- `callback_url` 与 `page_url` 为两个不同地址，最多 256 字符。SDK 要求 HTTPS。按文档第 15 页避免保留字符，例如换行、等号、百分号、加号、井号和连接符 `&`。地址宜使用固定路径。
- `GatewayURL` 和 `Params` 是浏览器表单材料。前端应安全地设置表单字段，避免把字符串直接插入 HTML。银行页面能打开或 `page_url` 回跳均不足以证明已支付。

## 查单和退款

第 14 页预下单商户订单号上限为 32 位，第 20 页查询表的同名字段标注 15 位。当前 1.1 入口对超过 15 位的原单要求同时提供已经核实的 `JpOrderNo`，只上送平台号和原请求时间，继续在本地比对完整商户单号。没有平台号时请先从可信原始记录取得，不截断原号。

```go
req := huiju.NetbankQueryReq{
    OrderNo: orderNo, OrgReqTime: originalTime, JpOrderNo: platformNo,
}
payment, err := client.QueryNetbankDetail(ctx, req, "1.00", huiju.NetbankB2C)
if err != nil {
    return err
}
if payment.Status == "P1000" {
    // 接入方在完成原单核对后幂等处理。
}
```

支付查询与通知使用 `P1000` 成功、`P2000` 失败、`P3000` 处理中、`P4000` 取消、`P5000` 风控阻断、`P6000` 关闭。处理中只作为查询结果。成功需银行流水、银行编码和支付完成时间。调用通知接口后还需使用 `Matches` 核对原订单号、平台流水和金额。

退款申请传独立退款号、退款金额、原支付订单号、原支付时间和退款通知地址。可选退款资金账户为 `SETTLED`、`ADVANCE`。申请号最多 30 位，退款查单号最多 32 位。退款状态 `102` 表示已创建，`100` 表示成功，`101` 表示失败。退款通知表未列 `refund_way`，查询表列有该字段。不要把快捷退款通知直接交给网银退款解析器。

收到有效通知并完成可靠接收后才回写小写 `success`。测试覆盖 [表单、查单与退款](../huiju/fastpay_netbank_result_test.go)。产品开通、实际银行码和真实渠道跳转仍需签约环境验证。
