# 汇付卡基快捷支付

从[斗拱接口说明](https://paas.huifu.com/docs/api#/)进入线上支付，再打开快捷支付（纯接口）。目录中的[旧申请](https://paas.huifu.com/docs/api#/kuaijie/api_kjzfsq?id=h5kj)已标记废弃，按页内推荐链接进入新版支付流程。使用已签约产品的版本，不因签名失败或超时自动切换接口。

| 资料 | POST 路径 | 操作 |
| --- | --- | --- |
| [快捷短信发送](https://paas.huifu.com/open/doc/api/#/kuaijie/api_kj_dxfs?id=kj)，2025-03-11 | `/v3/trade/onlinepayment/quickpay/smssend` | `ValidateQuickpaySmsSend`、`V3QuickpaySmsSend`，保存原始签名响应 |
| [快捷支付](https://paas.huifu.com/open/doc/api/#/kuaijie/api_kj_zf?id=kj)，2025-01-02 | `/v3/trade/onlinepayment/quickpay/pay` | `VerifyQuickpaySMS`、`V3QuickpayPay`，复用原申请日和流水 |
| [线上交易查询](https://paas.huifu.com/open/doc/api/#/api_xsjycx?id=kj)，2026-12-01 | `/v2/trade/onlinepayment/query` | `V2QuickpayQueryDetail`，支付和充值都使用 `pay_type=QUICK_PAY` 查单 |
| [短信预校验](https://paas.huifu.com/open/doc/api/#/kuaijie/api_kjdxyjy?id=kj)，2025-03-11 | `/v2/trade/onlinepayment/quickpay/smscheck` | 独立请求，含本次及原流水、日期与验证码。支付确认不自动调用该接口 |
| [快捷支付页面版](https://paas.huifu.com/docs/api#/kuaijie/api_kjym?id=h5kj)，2025-03-11 | `/v2/trade/onlinepayment/quickpay/frontpay` | `ValidateQuickpayFrontpay`、`QuickpayFrontpay`、`QuickpayFormURL`，使用托管页面交互，独立于卡基短信流程 |

## 页面快捷

按[业务种类字典](https://paas.huifu.com/open/doc/api/#/api_ywzlzd)的快捷支付表选择 `biz_tp`。实物商品租购为 `100001`，预付类账号充值为 `100003`。这项分类独立于订单类型 `order_type`。使用实际终端的地址和类型，按设备选择页面模式和受理渠道。

| 场景 | request_type | gw_chnnl_tp | device_type |
| --- | --- | --- | --- |
| 电脑浏览器 | P | 01 | 4 |
| 手机浏览器 | M | 02 | 1 |
| 手机应用打开 H5 | M | 03 | 1 |

`extend_pay_data`、`terminal_device_data`、`risk_check_data` 按 JSON 字符串参与签名。使用 HTTPS 通知地址，按需提供 `front_url` 和精确到秒的 `time_expire`（yyyyMMddHHmmss）。调用 `client.QuickpayFrontpay(ctx, req)` 成功后，使用 `resp.QuickpayFormURL(req)` 取得平台签名覆盖的 `form_url`。接口受理和用户回跳均不能确认到账。若没有可用页面，按原请求号查询，不重新发起。

[协议测试](../huifu/quickpay_frontpay_test.go) · [命令示例](cli.md)
| 代扣支付 | `/v2/trade/onlinepayment/withholdpay` | `WithholdPay`，使用已绑定的用户和卡令牌，独立于代扣绑卡申请 |

## 绑卡和代扣关系

GoPay 将绑卡、代扣绑卡、绑卡查询和解绑分成独立的请求方法。卡号、证件号、手机号和用户号只在调用方的受控请求对象中出现，SDK 不把它们放入错误文本、日志或 CLI 的结果摘要。

| 能力 | GoPay 方法 | POST 路径 |
| --- | --- | --- |
| 一键绑卡 | `OnekeyCardbind` | `/v2/quickbuckle/onekey/cardbind` |
| 代扣绑卡申请 | `WithholdApply` | `/v2/quickbuckle/withhold/apply` |
| 代扣绑卡页面 | `WithholdPageGet` | `/v2/quickbuckle/withhold/page/get` |
| 代扣绑卡查询 | `WithholdQuery` | `/v2/quickbuckle/withhold/query` |
| 一键绑卡信息查询 | `BindCardinfoQuery` | `/v2/quickbuckle/bind/cardInfo/query` |
| 可绑银行查询 | `BankQuery` | `/v2/quickbuckle/bank/query` |
| 用户绑卡查询 | `QuickbuckleQuery` | `/v2/quickbuckle/query` |
| 快捷解绑 | `QuickbuckleUnbind` | `/v2/quickbuckle/unbind` |
| 快捷绑卡申请 | `QuickbuckleApply` | `/v3/quickbuckle/apply` |
| 快捷绑卡确认 | `QuickbuckleConfirm` | `/v3/quickbuckle/confirm` |

所有入口都会在联网前校验商户号、日期、请求流水和该产品的最低字段集合。字段校验只代表报文可以签发，无法代表银行、用户授权或商户产品权限已经满足。

~~~mermaid
flowchart LR
    A[选择绑卡产品] --> B{是否需要页面或短信}
    B -->|页面| C[WithholdPageGet]
    B -->|短信| D[QuickbuckleApply]
    D --> E[用户提供验证码]
    E --> F[QuickbuckleConfirm]
    B -->|直接| G[OnekeyCardbind 或 WithholdApply]
    C --> H[保存原请求与平台流水]
    F --> H
    G --> H
    H --> I[QuickbuckleQuery 或 WithholdQuery]
    I --> J{确认绑定状态}
    J -->|需要解除| K[QuickbuckleUnbind]
    J -->|继续使用| L[保存 token_no 与用户绑定关系]
~~~

```go
response, err := client.QuickbuckleApply(ctx, huifu.QuickbuckleApplyRequest{
    ReqDate: "20261229", ReqSeqId: "BIND-001", HuifuId: "DEMO",
    OutCustId: "USER-001", CardNo: "6222000000000000", CardName: "测试用户",
    CertNo: "110101199001010000", CertValidityType: "1", CertBeginDate: "20200101",
    MobileNo: "13800000000",
})
```

上面的字段均为合成示例。生产调用必须使用受控的持卡人资料，并把申请回执与确认请求建立一对一关系。收到超时或受理状态时，先按原请求流水查询，不要重新发起绑卡申请。

## 申请短信

前提是商户已开通快捷产品，持卡人已完成绑卡且明确授权当前交易。用户客户号与绑卡标识分别来自原绑卡的用户身份和 `token_no`。以下仅为合成参数。

~~~go
bm := gopay.BodyMap{
    "req_date": "20261201", "req_seq_id": "PAY01",
    "huifu_id": "DEMO", "user_huifu_id": "DEMO_USER", "card_bind_id": "DEMO_TOKEN",
    "trans_amt": "1.20", "order_type": "P", "notify_url": "https://merchant.invalid/sms",
    "nucc_data": gopay.BodyMap{"goods_short_name": "图书"},
    "terminal_device_data": gopay.BodyMap{"device_type": "4", "device_ip": "192.0.2.1"},
    "risk_check_data": gopay.BodyMap{"ip_addr": "192.0.2.1"},
}
original, err := huifu.ValidateQuickpaySmsSend(bm)
if err != nil {
    return err
}
// 保存 original 的完整受保护记录。授权后再调用 V3QuickpaySmsSend。
~~~

`QuickpayOrder` 的 `UserHuifuID` 和 `CardBindID` 不参与默认 JSON 序列化。接入方需在受控存储中分别保存这些值，确保后续确认能恢复同一记录。原始回包、支付令牌、设备和风控资料均不进入公共日志。

- `req_date` 使用 `yyyyMMdd`，`req_seq_id` 最长 128。`trans_amt` 是正数元字符串，两位小数，最长 14。`order_type` 默认 P 表示支付，R 表示充值。短信申请的 `notify_url` 必填。
- 网联数据 `nucc_data.goods_short_name` 为最多 40 字符的商品简称。设备类型 `device_type` 为 1 手机、2 平板、3 手表或 4 电脑。`device_ip` 使用本次真实交易设备的 IP。
- 风控数据 `risk_check_data` 至少提供 IP、基站或成对的经纬度。真实接入时不要复用示例 IP。SDK 接收结构化对象和 JSON 字符串，校验后只编码一层。
- 文档列出验证码有效期 10 分钟，实际是否有效由平台判断。不能保存验证码、自动读取短信、自动确认或在未收到明确结果时重发。

## 确认与查证

~~~mermaid
sequenceDiagram
    participant U as 持卡人
    participant C as 接入方
    participant G as GoPay
    participant H as 汇付
    C->>G: 用户与卡标识、原金额、日期和请求号
    G->>H: V3 smssend
    H-->>G: 已签名的短信申请回执
    G-->>C: 原始响应与短信发送状态
    H-->>U: 发送银行短信
    U->>C: 核对交易并主动提供验证码
    C->>G: 原记录、原始回执、验证码
    G->>G: 复验平台签名和短信申请字段
    G->>H: V3 pay 复用日期与请求流水
    H-->>G: 同步支付受理结果
    H-->>C: 独立的交易结果通知
    C->>G: 以原交易日期和流水查证
    G->>H: V2 onlinepayment/query
    H-->>G: 已签名的支付或充值结果
    G-->>C: 原商户、产品、原单与金额一致的状态
~~~

`V3QuickpayPay(ctx, original, receipt.Raw, code, notifyURL)` 使用原平台回执重新验签。必须同时核对商户、日期、流水、用户、卡标识、金额和 `QUICK_PAY_APPLY`。同步短信状态为 P 时仍需持卡人本人提供六位验证码。部分回显在协议表中可选，缺少核对依据时 SDK 不会发出确认。原订单类型可能未在同步短信应答中回显，应从可信记录取得，不能只相信文件名。独立验签服务可使用 `NewVerifier` 后调用 `VerifyQuickpaySMS`。

支付确认只发送原 `req_date`、`req_seq_id`、`huifu_id`、`sms_code` 和可选的结果通知地址。同步确认示例只给出用户号，缺商户号时要求用户号匹配。查单只发 `huifu_id`、`org_req_date`、`org_req_seq_id` 与 `pay_type`，金额、已知支付流水和产品在本地比较。

| 场景 | 业务字段 | 处理方式 |
| --- | --- | --- |
| 短信同步 | `sms_send_stat=P/F` | 处理中或申请失败，不确认支付 |
| 短信通知 | `QUICK_PAY_APPLY`、`sms_send_stat=S/F` | `VerifyCallback` 或 `VerifyFormCallback` 后调用 `CheckQuickpaySMS`。S 表示短信申请成功 |
| 支付确认 | `QUICK_PAY`、`trans_stat=P/F` | 已受理或失败。短信申请的 `hf_seq_id` 与付款流水分开保存 |
| 支付通知 | `QUICK_PAY`、`order_type`、`trans_stat=S/F` | 验签后调用 `CheckQuickpay`，核对支付或充值以及已知平台支付流水。通道与账务状态矛盾时先查证 |
| 线上查询 | `org_req_date`、`org_req_seq_id`、`org_hf_seq_id`、`trans_amt` | 支付返回 `QUICK_PAY`，充值返回 `QUICK_RECHARGE`。S 成功、P 处理中、F 失败。成功时需平台流水 |

[申请与确认测试](../huifu/quickpay_test.go) · [通知与查询测试](../huifu/quickpay_result_test.go) · [汇付协议矩阵](huifu_protocols.md)
