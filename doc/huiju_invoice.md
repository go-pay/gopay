# 汇聚聚合支付的开票参数

依据《汇聚支付聚合支付 API 接口文档 V2.6.12》第 27–31 个 PDF 页面。`ValidateAggregateInvoice(raw, orderAmount)` 只检查启用开票时 `qn_SpecialInfo` 内的协议字段与金额。它不提交支付，不开具发票，也不决定商户的税务资格。正式使用时按实际商品和平台配置提供税收分类编码等资料。

## 输入结构

| 参数 | 类型及规则 |
| --- | --- |
| `is_invoice` | JSON 布尔值。预检已启用开票的订单时为 `true` |
| `invoice_apply_id` | 独立的商户开票单号，最多 32 位字母、数字、下划线或连字符 |
| `invoice_notify_url`、`auto_change_invoice` | 可选的开票结果通知地址和自动换开票标志，使用 HTTPS 和布尔值 |
| `buyer_information` | 购买方对象，类型 `INDIVIDUAL` 或 `ORGANIZATION`，名称必填，单位还需要 `taxpayer_id` |
| `invoice_information` | 开票信息对象。`invoice_industry` 区分通用行业和成品油，`invoice_bill_type` 取 `COMM_FAPIAO` 或 `VAT_FAPIAO`，`total_amount` 为元字符串 |
| `invoice_items` | 非空行数组。行金额为元字符串。数量、税率和政策代码为整数，`discount` 是布尔值 |

`VAT_FAPIAO` 使用单位抬头与纳税人识别号。行税率 `tax_rate` 按万分之一填写，枚举来自上述版本的接口表。可选优惠政策、出口政策和即征即退代码使用各自枚举。SDK 只检查字段格式和协议约束。

## 金额核对

- 不传 `quantity` 时按 1 计算。先将行金额转为整数分，再乘以正整数数量，检查乘积与累加溢出。
- 折扣行紧跟商品行，金额为负数，绝对值和行合计不能超过对应商品。两行的商品名称、税收编码、税率和优惠政策一致，折扣行不填规格与单位。
- 含折扣的行合计必须等于开票信息的总额，并且不能大于交易金额。
- 成品油产品每张最多八行，编码使用 `10701010` 前缀。按表核对站点、交易时间、枪号和单位。普通商品行使用 `TON` 或 `LITER`，附录列出的燃料油编码只接受 `TON`。

~~~mermaid
flowchart TD
    A[保留原始特殊支付参数] --> B[读取开票标记和单号]
    B --> C[核对抬头与开票类型]
    C --> D[按顺序逐行检查金额和数量]
    D --> E{折扣行}
    E -->|是| F[核对相邻商品和折扣上限]
    E -->|否| G[累加商品金额]
    F --> H[按整数分抵减]
    G --> I{还有下一行}
    H --> I
    I -->|有| D
    I -->|无| J{行合计等于票面总额且不超过订单}
    J -->|是| K[使用原始 JSON 继续下单校验]
    J -->|否| L[返回输入错误]
~~~

以下使用测试占位编码和虚构买方，只演示结构，不能直接用于交易。

~~~go
raw := `{
  "is_invoice": true,
  "invoice_apply_id": "INVOICE_DEMO_01",
  "buyer_information": {"type":"INDIVIDUAL","name":"DEMO"},
  "invoice_information": {
    "invoice_industry":"BASE_ABILITY","invoice_bill_type":"COMM_FAPIAO","total_amount":"0.95"
  },
  "invoice_items": [
    {"tax_code":"DEMO","goods_name":"商品","quantity":2,"total_amount":"0.50","tax_rate":1300,"discount":false},
    {"tax_code":"DEMO","goods_name":"商品","total_amount":"-0.05","tax_rate":1300,"discount":true}
  ]
}`
if err := huiju.ValidateAggregateInvoice(raw, "1.00"); err != nil {
    return err
}
bm.Set("qn_SpecialInfo", raw)
~~~

[开票边界测试](../huiju/aggregate_invoice_test.go) · [汇聚聚合支付](huiju.md)
