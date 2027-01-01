# 汇聚委托付款 V2.0.1

本页依据《委托付款 API 接口 V2.0.1》第 4、5、7 节。与旧 `www.joinpay.com/payment/pay/*` 协议分别维护。官网[委托付款产品介绍](https://www.joinpay.com/pages/alternativePay.html)说明了后台与 API、单笔与批量的使用场景，网页宣传的上限为每批 3000 笔。已取得的 V2.0.1 接口字段表和错误码 `300002012` 规定每批 200 笔，此处限定为 1–200 笔。

## 请求与签验

| 操作 | method | GoPay 入口 |
| --- | --- | --- |
| 单笔申请 | `pay.singlePay` | `ValidateRemit`、`SubmitRemit` |
| 单笔查询 | `pay.singlePayQuery` | `QueryRemit` |
| 单笔通知 | 原单后台通知 | `VerifyRemitNotify` |
| 批量申请 | `pay.batchPay` | `ValidateBatchRemit`、`TotalAmount`、`SubmitBatchRemit` |
| 独立批量签验 | `pay.batchPay` | `BuildBatchRemitRequest`、`VerifyBatchRemitAcknowledgement` |
| 批量查询 | `pay.batchPayQuery` | `QueryBatchRemit`、`QueryBatchRemitDetail` |
| 批量通知 | 原批次后台通知 | `VerifyBatchRemitNotify`、`VerifyBatchRemitNotifyDetail` |

`pay.singlePay`、`pay.singlePayQuery`、`pay.batchPay` 和 `pay.batchPayQuery` 都通过 `https://api.joinpay.com/remit`，`version` 固定为 `2.0`。公共报文除 `sign` 与 `sec_key` 外按字段名的 ASCII 顺序参与签名。`data` 是 JSON 字符串，批量报文的 `details` 是 JSON 数组。

敏感字段 `receiver_account_no` 和 `receiver_name` 使用同一批次会话 AES 密钥加密，AES 密钥再用汇聚平台 RSA 公钥加密到 `sec_key`。批量提交可用内置签验能力或实现了 `BatchRemitSigner` 的密钥服务。仅支持顶层字段的签验服务不能处理批量申请。按原指令逐笔核对使用 `BatchRemitVerifier`，校验后不返回收款人明文。

## 产品与字段

| 产品 | `product_code` | 资金来源 |
| --- | --- | --- |
| P | `BANK_PAY_ORDINARY_ORDER` | 结算账户，协议时间为工作日 8:30–17:30 |
| Z | `BANK_PAY_DAILY_ORDER` | 结算账户，全天，SDK 默认值 |
| R | `BANK_PAY_MAT_ENDOWMENT_ORDER` | 收款账户，全天 |
| 组合付 | `BANK_PAY_COMPOSE_ORDER` | `first_product_code` 必须指定 Z 或 R，余额不足时按约定使用另一账户 |

其余产品不传优先产品。开通情况、可用余额、复核权限和实际服务时间由汇聚控制。

| 字段 | 单笔或批内明细要求 |
| --- | --- |
| `merchant_batch_no` | 只在批量外层使用。商户生成的唯一批次号，最多 30 位字母、数字或下划线 |
| `merchant_order_no` | 商户订单号最长 30 位，单笔可含下划线。批内仅限字母和数字，各笔必须唯一 |
| `trade_merchant_no` | 可选报备商户号，最多 15 字符，按原指令比对回显 |
| `receiver_account_no`、`receiver_name` | 收款账户和户名，逐项加密，不写入通用 JSON 输出 |
| `receiver_account_type` | 201 对私，204 对公。对公必须有 `receiver_bank_channel_no`，最多 15 字符 |
| `paid_amount` | 正数元字符串，最多十位整数，固定两位小数 |
| `is_checked` | 201 需商户复核，202 不复核。单笔 SDK 与批量 CLI 的提交都要求复核 |
| `paid_desc`、`paid_use` | 附言最多 30 字符，用途采用附录 7.6 中的 201–211 |
| `callback_url` | 可选的异步通知地址，最多 140 字符。按接入配置填写 HTTPS 地址 |

## 单笔状态

提交应答先验签并核对 `resp_code=SUCCESS`、`biz_code=JS000000`。同步 `status=201` 表示已受理，`204` 表示受理失败。单笔查单只向平台发送原商户订单号。查单和通知需在本地传入原指令，核对报备商户、金额、平台流水、收款人和账户。

单笔结果和已验签的 `RemitError` 提供 `ResponseSHA256`，用于关联留存的原始回执。它不含收款资料，也不能证明款项到账。`RemitError.HasData` 表示错误应答内存在交易数据。按请求类型、响应码、业务码和原单证据决定是否需要查证，不能仅凭摘要或空数据判断未受理。两个辅助字段均不参与 JSON 输出。

| 查单状态 | 含义 |
| --- | --- |
| 201、202、203 | 已创建、待商户复核、处理中 |
| 210、211、212、213 | 冻结中、解冻中、取消中、扣款中。按原号查证 |
| 204、205、208 | 交易失败、成功、已取消，均为终态 |
| 214 | V2.0.1 §7.7 第 39 页明确为未受理，仅适用于验签且原单匹配的单笔查询。不能同时存在已付款凭据，也不能套用到旧 104/105 代付 |

当返回错误码 `300002011`、`300002015` 或 `300003017` 等无法直接确认交易的情形时，SDK 不把它转换为可再次提交的结果。

## 批量提交与核对

```mermaid
sequenceDiagram
    participant C as 接入方
    participant G as GoPay
    participant K as 签验服务
    participant H as 汇聚
    C->>G: 已保存的批次号和原始明细
    G->>G: 核对订单唯一性与金额合计
    G->>K: SealBatchRemit
    K-->>G: 签名及逐笔加密后的报文
    G->>G: 复核商户、金额、复核标记和密文字段
    G->>H: pay.batchPay
    H-->>G: 受理回执
    G-->>C: SubmitStatus 和已受理汇总
    C->>G: 按原指令查询
    G->>H: pay.batchPayQuery 仅批次号
    H-->>G: 汇总和加密明细
    G->>K: 校验签名并比对原收款人
    K-->>G: 核对结论
    G-->>C: 逐笔结果和汇总
```

提交回执只读取 `SubmitStatus`，查询和异步通知只读取 `Status`。两者不互相回填。提交成功时请求和受理的笔数、金额都必须与原申请相符，明确受理失败时受理笔数和金额均为零。

| `batch_status` | 解释 | 可核对的数据 |
| --- | --- | --- |
| 201、202 | 已创建或正在处理 | 含处理中的明细与汇总，只能继续查询 |
| 203 | 批次处理完成 | 仍需逐笔判断，可能有失败、取消或部分受理 |
| 204 | 平台未受理该批次 | 仅限查单，V2.0.1 §7.8 第 39 页。不能同时存在平台批次号、已受理明细或付款金额 |

`QueryBatchRemit` 和 `VerifyBatchRemitNotify` 只绑定商户与原批次，返回已核对的汇总和加密明细。优先使用带 `Detail` 的两个入口，按原商户订单号匹配每一条已受理记录。平台返回顺序可以不同，明细不能重复、串户、被替换或把未受理的行计为已成功。若出现部分受理，缺少的订单仍需逐笔查证。

- 请求笔数和受理笔数都有上限，受理笔数必须等于明细条数。原始金额和各组汇总按整数分比较。
- 成功、失败和处理中各组的笔数和金额都要与逐笔明细相符，合计等于受理汇总。已受理明细中 205 为成功，204 和 208 计入失败或取消，214 为不存在，不能与已生成平台流水的明细同时出现。
- 商户订单号与平台交易流水分别唯一。若返回 `fee_sum`，必须等于各笔 `fee` 的合计。
- 查询表包含 `process_count` 和 `process_amount`。终态通知不带这两项，只接受批次 203 且每条明细都有完成时间。签名正确也不能省略这些核对。

## 未知结果与通知

```mermaid
flowchart TD
    A[保存原申请与批次明细] --> B[提交一次]
    B --> C{受理情况}
    C -->|明确失败| D[记录拒绝并核查]
    C -->|未知或超时| E[按原号查证]
    C -->|已受理| F[按约定完成复核]
    F --> E
    E --> G{批内每笔已明确}
    G -->|否| H[保留待核对记录]
    G -->|是| I[逐笔核对成功或失败和费用]
    H --> E
```

只有在已验证通知且完成幂等接收后，才按协议回写小写 `success`。不要变更批次号重新付款。CLI 输出只含汇总，`partial` 需检查单笔结果。

[付款示例](huiju.md#委托付款-v201) · [CLI 命令](cli.md#汇聚批量委托付款) · [单笔测试](../huiju/remit_result_test.go) · [批量核对测试](../huiju/batch_remit_verify_test.go) · [批量签验隔离](../huiju/batch_remit_sign_test.go)
