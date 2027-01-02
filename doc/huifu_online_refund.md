# 汇付线上交易退款

从斗拱接口说明进入「支付产品」下的「线上支付」。本页以普通快捷支付退款为例。扫码订单使用各自的扫码退款接口。银行大额转账有单独的账户信息要求，不适用这里的普通退款校验。

| 资料 | 版本与路径 | GoPay |
| --- | --- | --- |
| [线上交易退款](https://paas.huifu.com/docs/api#/api_xsjytk?id=kj)，2026-04-14 | `/v2/trade/onlinepayment/refund` | `ValidateOnlinePaymentRefund`、`OnlinePaymentRefund` |
| [线上交易退款查询](https://paas.huifu.com/docs/api#/api_xsjytkcx?id=kj)，2025-04-25 | `/v2/trade/onlinepayment/refund/query` | `OnlinePaymentRefundQuery`、`V2OnlinePaymentRefundQueryDetail` |
| 退款文档中的异步返回参数 | `resp_data` 原文签名 | `VerifyCallback` 或 `VerifyFormCallback` 后调用 `CheckOnlineRefund` |

## 区分两组流水

`OnlineOrder` 表示一笔交易。分别建立支付与退款两份记录。金额以元表示，保留两位小数。用 `payment.ValidateRefund(refund)` 核对商户、时间顺序、请求号和单次金额上限。多次部分退款必须在业务侧核对已有成功金额和在途金额。

| 位置 | `req_date`、`req_seq_id` | `org_req_date`、`org_req_seq_id`、`org_hf_seq_id` |
| --- | --- | --- |
| 退款申请 | 本次退款 | 原支付 |
| 退款查单 | 不传 | 原退款申请 |
| 退款通知 | 本次退款 | 原支付，能回显的项均须匹配 |

BSPay 的 `OnlinePaymentRefundRequest` 通过 `ExtendInfos` 传入原交易定位字段。提供原支付请求号时一并提供原请求日期，若只使用原平台流水则可省略日期。普通退款需携带真实的 `TerminalDeviceData` 和 `RiskCheckData`，两个字段都使用 JSON 字符串。调用接口之前保留本次退款记录，不把密钥、银行卡或原始设备信息写入日志。

```mermaid
sequenceDiagram
    participant A as 接入方
    participant G as GoPay
    participant H as 汇付
    A->>A: 校验剩余可退金额并保存独立退款号
    A->>G: 原支付凭证和退款申请
    G->>H: V2 线上交易退款
    H-->>G: 同步回执
    G-->>A: 验签并核对本次退款请求
    alt 收到通知
        H-->>A: 原始退款通知
        A->>G: 验签并核对两份凭证
        G-->>A: 已匹配的退款结果
    else 未收到通知或结果不确定
        A->>G: 本次退款日期和请求号
        G->>H: V2 线上交易退款查询
        H-->>G: 原退款状态和金额
        G-->>A: 核对本地金额与已知流水
    end
    A->>A: 按原退款号幂等更新
```

`V2OnlinePaymentRefundQueryDetail` 不向平台发送本地预期金额。响应中 `ord_amt` 是本次退款金额，`trans_stat` 的 S、P、F 分别表示成功、处理中、失败。查询成功码只说明查询完成。签名无效、定位字段缺失、金额不符或状态未知时，保持未确认并继续查原申请。涉及补贴或分账时须另行核对明细。

`CheckOnlineRefund` 要求签名内交易类型为 `TRANS_REFUND`，并核对原支付金额 `org_ord_amt`、本次退款金额 `ord_amt` 和双方流水。累计退款总额 `total_ref_amt` 不能替代其中任一金额。原支付定位字段在协议中可省略，缺少独立核对依据时应主动查询。

[签名与错单测试](../huifu/online_refund_test.go) · [汇付协议矩阵](huifu_protocols.md)
