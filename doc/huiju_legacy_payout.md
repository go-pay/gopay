# 汇聚旧代付和余额查询

依据汇聚旧代付接口 104 至 109 的请求、应答、签名表和附录。选择商户原先签约的产品。旧协议网关为 `https://www.joinpay.com/payment/pay/`，使用 JSON 与商户 API 密钥。新版[委托付款 V2.0.1](huiju_remit.md)的 `/remit` 使用不同字段、签验和通知机制，不自动切换。

| 接口 | 路径末段 | GoPay 方法 |
| --- | --- | --- |
| 104 单笔代付 | `singlePay` | `SinglePay`、`VerifyLegacyPayoutNotifyDetail` |
| 105 单笔代付查询 | `singlePayQuery` | `SinglePayQuery`、`QueryLegacyPayoutDetail` |
| 106 批量代付 | `batchPay` | `BatchPay` |
| 107 批量查询 | `batchPayQuery` | `BatchPayQuery` |
| 108 可取和收款余额 | `accountBalanceQuery`、`advanceAccountBalanceResultQuery` | [两种余额的结构化入口](huiju.md#账户余额查询) |

## 单笔代付

原商户指令要保存 12 至 25 位字母数字订单号、可选报备商户、原始收款账户与姓名字段及两位小数元金额。平台流水一旦核实，也应保存后传给后续查证入口。收款资料使用该笔旧协议中的原始值，不按新协议生成 AES 密文，也不写入日志。

~~~go
original := huiju.LegacyPayoutOrder{
    MerchantOrderNo: orderNo, TradeMerchantNo: tradeMerchant,
    PlatformSerialNo: serial, PaidAmount: "1.20",
    ReceiverAccountNoEnc: account, ReceiverNameEnc: holder,
}
result, err := client.QueryLegacyPayoutDetail(ctx, original)
if err != nil {
    return err
}
// result.Status 是单笔付款状态。受理成功或未查到均不能作为重新付款依据。
~~~

- 请求按固定字段位置拼接。查单只将 `userNo`、`merchantOrderNo` 和签名传给平台。同步受理码 2001、2002、2003 分别为受理成功、失败、未知。未知时按原编号查询。
- 105 应答依次使用 `statusCode`、`message`、`status`、`errorCode`、`errorDesc`、`userNo`、`tradeMerchantNo`、`merchantOrderNo`、`platformSerialNo`、`receiverAccountNoEnc`、`receiverNameEnc`、`paidAmount` 和 `fee`。数字型金额用原字面量，字符串中的尾零同样保留。
- 104 异步通知没有前两项，错误描述字段是 `errorCodeDesc`。原始 JSON 交给 `VerifyLegacyPayoutNotifyDetail`，成功完成验签和幂等接收后，按 `LegacyPayoutNotifySuccess` 应答 JSON。不可返回新版的小写 `success`。
- `VerifyLegacyPayoutNotify` 是旧版基础验签入口。按完整原始指令核对时使用带 `Detail` 的方法，返回对象不包含银行账号、收款人和平台错误描述。

| 状态 | 用法 |
| --- | --- |
| 201、202、203、210、211、212、213 | 查询中的创建、待复核、处理中、冻结、解冻、取消或扣款中 |
| 204、205、208 | 失败、成功、已取消。只有这些状态可作为终态通知 |
| 214 | 查询未找到原单。出现平台流水、金额或收款资料时必须排查矛盾 |

~~~mermaid
sequenceDiagram
    participant B as 商户
    participant G as GoPay
    participant J as 汇聚
    B->>G: 已保存的原代付指令
    G->>J: 105 仅提交商户和订单定位信息
    J-->>G: 同步受理码和交易明细
    G->>G: 按 105 字段验签并核对原收款人和金额
    G-->>B: 返回已核对的明细或未确认错误
    opt 104 终态通知
        J-->>B: 原始 JSON
        B->>G: 调用独立通知验签和原单核对
        G-->>B: 已验证的终态
        B->>B: 按原单幂等接收
        B-->>J: 按 104 约定返回 JSON
    end
~~~

[请求与响应字段对照测试](../huiju/payout_test.go) · [105 状态和 104 通知回归](../huiju/payout_detail_test.go) · [协议矩阵](huiju_protocols.md)
