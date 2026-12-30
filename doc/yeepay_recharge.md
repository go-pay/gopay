# 易宝商户账户充值

按易宝开放平台的服务商解决方案，从 API 列表进入账户服务。当前入口采用[充值下单，多种支付方式](https://open.yeepay.com/docs/products/fwssfk/api/post__rest__v1.0__account__recharge)的 2026-07-23 版和[充值查询](https://open.yeepay.com/docs/products/fwssfk/api/get__rest__v1.0__account__recharge__query)的 2025-09-02 版。用户向商户支付普通订单时使用[统一收银台或聚合支付](yeepay.md)，充值用于将资金存入商户在易宝的账户。

## 下单

`RechargeRequest.Validate()` 和 `BuildRechargeRequest` 都不会发送请求。独立发送时保留原始 JSON、签名请求头和目标路径，关闭重定向与自动重试。HTTP 200 的原始响应交给 `VerifyRechargeResponse`。通常直接调用 `Recharge` 即可，两条路径选一条。

~~~go
req := yeepay.RechargeRequest{
    RequestNo: requestNo,
    Amount: "1.20",
    PayType: yeepay.RechargeB2B,
    AccountType: "FUND_ACCOUNT",
    FeeType: "OUTER",
    NotifyURL: "https://merchant.invalid/recharge",
    Extra: map[string]string{
        "bankCode": bankCode,
        "redirectUrl": "https://merchant.invalid/return",
    },
}
if err := req.Validate(); err != nil {
    return err
}
// 保存请求号、商户和申请金额。只有取得授权后才下单一次。
result, err := client.Recharge(ctx, req)
if err != nil {
    return err
}
// 受控保存 result.OrderNo 和 result.PayURL，等待银行操作并查询原单。
~~~

请求为 JSON，`amount` 使用十进制元数值。SDK 接受正数元字符串，最多两位小数。`merchantNo` 和 `parentMerchantNo` 由客户端注入，标准商户未另配发起方时两者相同。`requestNo` 最多 32 位。`accountType` 默认为资金账户 `FUND_ACCOUNT`，另支持手续费账户 `FEE_ACCOUNT` 和营销账户 `MARKET_ACCOUNT`。`feeType` 默认为外扣 `OUTER`，内扣按协议拼为 `INTER`。`notifyUrl` 可选，未配置时主动查单。付款资料、凭证、汇款备注码和收银台地址只交给授权方。

| 支付方式 | JSON 扩展对象 | `Extra` 中的键 |
| --- | --- | --- |
| `BANK_TRANSFER` | 不传 | 按返回的 `remitComment` 办理银行汇款，户名和金额须与原申请一致 |
| `B2B`、`B2C` | `requestExtParams4NetPay` | `bankCode` 和 HTTPS `redirectUrl` 必填。`payUrl` 是收银台入口，页面回跳仅用于交互 |
| `BANK_PAY`，银行 `BOL` | `requestExtParams4BankPay` | `bankCode`、`bankPayCertificate`、`userRequestIP` 必填。`bankUsage` 可取 `TRANSFER`、`REFUND`、`WITHDRAW` |
| `BANK_PAY`，其他已列银行 | `requestExtParams4BankPay` | `bankCode` 和 `bankAccountNo`。本版列出 XIB、FJHTB、WHZBB、XWB、HXBXB、SUNINGBANK、WHLHB、WEBANK |
| `QUICK_PUBLIC` | `quickPublicRequestDTO` | 对象必填，`bankCode` 可选 BOL、XIB、XWB、HXBXB、SUNINGBANK、WHLHB，`bankCardNo` 在表中列为推荐字段 |

对公快捷和银行扣款需提前向易宝开通。`Extra` 只写上表中的子字段，SDK 添加外层对象名。通用 JSON 序列化会忽略 `Extra`，调用方应在自己的受控存储中保留必要凭据。

## 查证与通知

~~~go
original := yeepay.RechargeOrder{
    RequestNo: requestNo, OrderNo: platformNo, Amount: "1.20",
    PayType: yeepay.RechargeB2B, AccountType: "FUND_ACCOUNT",
}
detail, err := client.QueryRechargeDetail(ctx, original)
if err != nil {
    return err
}
// 核对 detail.Status，分别处理 OrderAmount、CreditAmount、Fee。
~~~

商户请求号和易宝充值号至少有一个。两个都有时优先发送商户请求号，两个都在本地核对。同步回包和查询均核验平台签名、商户、请求号、平台单号和 `orderAmount`。SDK 要求有足够证据才返回结果，原表将部分回显列为可选，真实应答缺失时先按原编号核查。查询会核对 `payType`，`accountType` 只有在查询应答回显时才可核对。申请金额、入账金额和手续费各自保留原始精度，不能相互补值。

| 来源 | 接受的状态 | 如何使用 |
| --- | --- | --- |
| 下单 | `INIT`、`PAY_SUCCESS`、`FAIL`、`SUCCESS` | `PAY_SUCCESS` 仅完成支付，后续查证入账。同步结果不触发业务记账 |
| 查单 | `INIT`、`ACCOUNTING`、`ACCOUNTING_EXCEPTION`、`SUCCESS`、`FAIL`、`CANCELED` | 分别表示待支付、入账中、入账异常、充值成功、失败、取消 |
| 结果通知 | `SUCCESS`、`FAIL`、`ACCOUNTING_EXCEPTION` | 调用 `VerifyRechargeNotify(ctx, rawForm, original)`。原始字段是 `amount`，核对账户类型与支付方式 |

通知表列出的充值方式为 `BANK_TRANSFER`、`B2B`、`B2C` 和 `BANK_TRANSFER_AUTO`。最后一种是银行汇款 2.0，不能从本页下单。其他方式未取得通知字段依据时通过查单确认。通知与查询均须使用同一笔已保存的原始充值记录。

~~~mermaid
sequenceDiagram
    participant C as 接入方
    participant G as GoPay
    participant Y as 易宝
    participant B as 操作人或银行
    C->>G: 已授权的充值请求
    G->>Y: POST account/recharge
    Y-->>G: 签名回执
    G-->>C: 平台订单号和充值指引
    opt 汇款或网银
        C-->>B: 提供受控的汇款备注码或收银台地址
        B->>Y: 按原指令完成付款
    end
    opt 有通知地址
        Y-->>C: 原始充值结果表单
        C->>G: 验签并核对原金额及账户
    end
    C->>G: 查原充值订单
    G->>Y: GET account/recharge/query
    Y-->>G: 订单金额、入账金额及独立状态
    G-->>C: 经过核对的原始结果
    Note over C,Y: 超时或入账异常时保留原编号，不自动重发
~~~

## 版本差异

- 查询页的字段示例使用 `UA000000`，成功码表明确列出 `UA00000`。本实现按成功码表判断，不把相近字符串都判成成功。
- [旧网银下单](https://open.yeepay.com/docs/products/fwssfk/api/post__rest__v1.0__account__recharge__onlinebank__order)和[旧汇款下单](https://open.yeepay.com/docs/products/fwssfk/api/post__rest__v1.0__account__recharge__order)使用表单。网银旧表注明成功时 `returnCode` 可为 null。当前 JSON 下单不会自动回退到这些接口，也不接受空成功码。

[JSON 签名测试](../yeepay/request_json_test.go) · [五种充值方式与独立通知测试](../yeepay/recharge_test.go) · [易宝协议矩阵](yeepay_protocols.md)
