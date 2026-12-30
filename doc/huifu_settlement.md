# 汇付取现与银行卡代发

斗拱的[取现](https://paas.huifu.com/docs/api#/jyjs/qx/api_qx)与[银行卡代发](https://paas.huifu.com/docs/api#/daifa/api_daifa_yhkdf)使用 2026-07-09 版，二者共用 2026-07-20 版的[出金交易查询](https://paas.huifu.com/docs/api#/jyjs/qx/api_cjjycx)。从接口说明进入取现结算或银行卡代发，按原产品固定请求地址。配置系统商户号 `SysID`、产品号 `ProductID`，渠道模式另配实际交易商户号 `HuifuID`。

## 绑定卡取现

`V2SettlementEncashment(ctx, req)` 调用 `POST /v2/trade/settlement/encashment`。取现使用事先绑定的卡序列号，不传银行卡号。独立发送时可调用 `BuildEncashmentRequest`，收到 HTTP 200 后用 `VerifySettlementAcknowledgement(raw, req.Original())` 核对原始签名回执。

~~~go
req := huifu.EncashmentRequest{
    HuifuID: merchant, ReqDate: requestDate, ReqSeqID: requestNo,
    CashAmount: "1.20", TokenNo: token, IntoAcctDateType: "T1",
    NotifyURL: "https://merchant.invalid/withdraw",
}
if err := req.Validate(); err != nil {
    return err
}
// 先保存 req.Original()，获得授权后只提交一次。
ack, err := client.V2SettlementEncashment(ctx, req)
if err != nil {
    return err
}
original := req.Original()
original.HFSeqID = ack.HFSeqID
~~~

`token_no` 最长 20 字符。`acct_id` 只选基本户或现金户，留空使用默认基本户。`into_acct_date_type` 可选 D0 当日、T1 次工作日、D1 次自然日、DM 当日但不含当天交易资金。`enchashment_channel` 按平台拼写，可选 00 汇付或 10 中信 e 账通，仅后者可传 `fee_type` 选择 1 总部或 2 自身承担。备注最长 100 字符，通知地址使用不超过 128 字节的 HTTPS URL。

受理应答的 `trans_stat` 和后续查询的 `trans_status` 必须分别处理。平台示例可能省略商户和金额，SDK 要求原日期和请求号同时匹配，并保留实际回传的平台流水。申请成功不能直接触发到账动作。参见[取现和回执测试](../huifu/encashment_test.go)。

## 银行卡代发

`V2SettlementSurrogate(ctx, req)` 发送 `POST /v2/trade/settlement/surrogate`。`SurrogateRequest.Validate` 不联网。`BuildSurrogateRequest` 只组装密文及签名，不提交。收到独立发送的 HTTP 200 应答后调用 `VerifySettlementAcknowledgement(raw, req.Original())`。代发同步应答需要 `hf_seq_id`，后续查单时保存并核对该流水。

| 字段 | 要求 |
| --- | --- |
| `req_date`、`req_seq_id`、`huifu_id`、`cash_amt` | 请求日、原交易请求号、交易商户、正数元金额，两位小数 |
| `purpose_desc`、`bank_account_name` | 用途最长 255 字符，收款账户名最长 60 字符。按协议以原文参与请求，禁止记录 HTTP 正文 |
| `bank_card_no_crypt`、`certificate_no_crypt` | 账户及证件号分别用已确认的斗拱 RSA 公钥加密后编码，两个字段均必填 |
| `card_acct_type=P` | 对私，`certificate_type` 必填，可选 01、03、09、15、16、17 |
| `card_acct_type=E` | 对公，`bank_code` 必填。省份和地区成对提供，或单独提供 `correspondent_code` 联行号 |
| `into_acct_date_type` | T0 当日、T1 次工作日、D1 次自然日。取现使用的 D0 和 DM 不适用于代发 |

敏感字段加密按[汇付官方 SDK 的 RSA 公钥加密方法](https://github.com/huifurepo/bspay-php-sdk/blob/master/BsPaySdk/core/BsPayTools.php)采用 PKCS#1 v1.5 和标准 Base64。配置 `RsaEncryptPublicKey` 时优先使用独立字段加密公钥。RSA 签名默认复用已配置的汇付平台公钥。采用 SM2 签名时必须明确配置 RSA 字段加密公钥。密钥格式和密文长度都必须符合协议。签名并不会隐藏户名和用途，网关或代理不能记录请求正文。

~~~mermaid
sequenceDiagram
    participant C as 接入方
    participant G as GoPay
    participant H as 汇付
    C->>G: 已确认的商户、金额和收款资料
    G->>G: 校验账户类型和银行路由
    G->>G: 分别加密账号和证件号，按 data 签名
    G->>H: 单笔银行卡代发
    H-->>G: 已签名的受理应答
    G-->>C: 保留全局流水与受理状态
    C->>G: 按原请求单查证
    G->>H: 仅上送商户、日期和原请求号
    H-->>G: 交易、手续费与退汇状态
    G-->>C: 验签并核实原记录
~~~

[独立密钥、签名和收款方字段测试](../huifu/surrogate_test.go)

## 出金查单

~~~go
original := huifu.SettlementOrder{
    Kind: huifu.SettlementSurrogate,
    HuifuID: merchant, ReqDate: originalDate, ReqSeqID: originalNo,
    HFSeqID: platformNo, CashAmount: "1.20",
}
r, err := client.V2SettlementQuery(ctx, original)
if err != nil {
    return err
}
switch {
case r.IsReversed():
    // 银行已退汇，回查原单和资金记录。
case r.IsSuccess():
    // 出金结果成功，交接入方做幂等处理。
default:
    // 按实际的交易、通道和账务状态继续核对。
}
~~~

- `Kind` 由原交易决定，取现填写 `SettlementEncashment`，代发填写 `SettlementSurrogate`。查询不把本地产品标识或收款人信息发给平台。
- `POST /v2/trade/settlement/query` 只发送 `huifu_id`、原交易请求日期 `org_req_date` 和原请求流水 `org_req_seq_id`。平台要求两个定位键二选一，已知汇付流水只在本地核对。
- `resp_code=00000000` 表示查单成功。出金状态取 `trans_status`，S 成功、P 处理中、F 失败。金额 `cash_amt`、手续费 `fee_amt` 保留两位小数元字符串。
- 正式查单响应表未列出必返的商户和产品。签名内未回显商户时，必须提供已独立核实的 `HFSeqID` 并匹配本次返回的全局流水。商户号、流水等字段缺少足够证据时返回错误。成功交易还必须有平台流水。缺失值不从原请求补造。
- 平台不回显产品时，同一个返回体无法单独证明是取现还是代发。接入方应将原产品与全局流水一同保存，使用独立通知入口，禁止用不同产品反复试验同一报文。

## 异步通知

原始 JSON 使用 `VerifySettlementNotify(raw, original)`，表单使用 `VerifySettlementFormNotify(raw, original)`。商户配置与查询相同。可以使用 `NewVerifier` 将通知验证交给只装有平台公钥的独立服务。先校验原始 `resp_data` 签名，外层描述和返回码不作为出金证据。

| 数据项 | 核对规则 |
| --- | --- |
| `sub_resp_code` | 通知内业务码，不能用未签名的 `resp_code` 替代 |
| `req_date`、`req_seq_id`、`hf_seq_id` | 与本地原始记录逐项核对。与查询使用的 `org_` 字段不同 |
| `cash_amt`、`fee_amt` | 订单金额和手续费，通知两项均要校验 |
| `msg_type` | 01 通道通知、02 账务通知。不同通知可能先后到达 |
| `trans_status`、`channel_status` | S 成功、F 失败、P 处理中 |
| `acct_status` | 除上述三种状态外还有 B 回账成功。不能据此判断收款人到账 |
| `re_exchange` | Y 为已退汇，优先于此前成功。原协议未退汇时默认为空 |
| `trans_type` | 取现页面拼写为 `ENCHASHMENT`。`TSENCHASHMENT` 代表其他结算产品，当前入口拒绝接收 |

~~~mermaid
flowchart TD
    A[保留商户和原交易资料] --> B[选定原产品的查单或通知]
    B --> C{签名和原始凭据均相符}
    C -->|否| X[结果未确认，继续核对]
    C -->|是| D{退汇标记为 Y}
    D -->|是| E[按退汇核对原流水]
    D -->|否| F{出金交易状态}
    F -->|S| G{通道和账务有无矛盾}
    G -->|无| H[出金成功]
    G -->|有| X
    F -->|P| I[原单处理中]
    F -->|F| J[核实出金失败]
~~~

[查询和通知独立签名测试](../huifu/settlement_test.go) · [账户和额度查询](huifu_protocols.md#余额查询)
