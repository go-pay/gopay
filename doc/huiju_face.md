# 汇聚快捷支付与人脸核身

本页依据《汇聚支付人脸核身接口 V1.0.2》第 10–18 页、《快捷人脸核身对接指引》第 2–11 页和《汇聚支付快捷协议支付 API 文档 V1.6》第 18、38、43、84 页。接口参数以商户签约版本为准。这里不记录真实姓名、证件号码、跳转令牌和生产报文。

## 入口和身份

申请与查询均向 `https://api.joinpay.com/user` 发送签名 JSON，`version=1.0`。快捷支付的 `/fastpay` 是另一入口。认证动作由用户在平台提供的页面完成。

| 业务 | method | GoPay 入口 | 需要保存或核对 |
| --- | --- | --- | --- |
| 离线校验 | 无 | `ValidateFaceApply` | 订单号、姓名和证件格式、回跳与通知地址、来源 |
| 申请 | `faceId.apply` | `FaceApply` | 原申请号、返回的 `face_trx_no` 和有效期 5 分钟的 `face_url` |
| 查询 | `faceId.query` | `FaceQuery`、`FaceQueryDetail` | 原申请号，已有核身流水时用后者额外比对 |
| 异步通知 | `faceId.apply.callback` | `VerifyFaceCallback`、`VerifyFaceCallbackDetail` | 平台签名、商户、方法和业务码。后者还核对原申请号与核身流水 |

申请报文的 `data` 包含以下字段。

| 字段 | 要求 |
| --- | --- |
| `mch_order_no` | 商户唯一申请号，1–50 位字母、数字或下划线 |
| `name` | 必填，最多 30 个字符，交由签验层加密 |
| `id_no` | 必填，身份证号码 18 位，交由签验层加密 |
| `return_url` | 必填，最长 256，SDK 使用 HTTPS 且不带查询参数，平台在回跳时添加参数 |
| `callback_url` | 可选，最长 256，SDK 使用 HTTPS，用于接收服务端通知 |
| `from` | 可选 `app`、`browser`、`xcx`，默认浏览器 |

申请表把核身流水和启动地址列为可选字段。GoPay 的页面启动入口要求可用的 HTTPS 地址。若申请没有回传流水，先按原申请号用 `FaceQuery` 查证并保存签名内的流水号。不要把回跳 URL 中的 `faceTrxNo` 当作可信来源。小程序按指引配置业务域名及校验文件，在 `web-view` 打开 H5 核身页。

## 签约前核身

```mermaid
sequenceDiagram
    participant U as 用户
    participant M as 商户服务
    participant G as GoPay
    participant H as 汇聚
    M->>G: 申请单号及授权的实名资料
    G->>H: faceId.apply
    H-->>G: 返回启动地址和可选的核身流水
    G-->>M: 核对原申请号
    M-->>U: 展示平台启动入口
    U->>H: 本人完成人脸核身
    H-->>U: return_url 回跳
    opt 配置了通知地址
        H-->>M: faceId.apply.callback
        M->>G: 验签并匹配原申请
    end
    M->>G: FaceQueryDetail 或 FaceQuery
    G->>H: faceId.query
    H-->>G: 状态和使用信息
    G-->>M: 认证成功且未使用
    M->>G: 签约短信携带本次 face_trx_no
    G->>H: fastPay.agreement.signSms
    U->>M: 用户提交签约验证码
    M->>G: AgreementSmsSign
    G->>H: fastPay.agreement.smsSign
    H-->>G: 签约结果和 sign_no
```

## 支付短信触发核身

```mermaid
sequenceDiagram
    participant U as 用户
    participant M as 商户服务
    participant H as 汇聚
    M->>H: 协议支付或直接支付申请短信
    alt 返回 JS100043
        H-->>M: 需要核身
        M->>H: 申请该次交易的核身链接
        U->>H: 本人完成核身
        M->>H: 查询核身状态
        H-->>M: 已签名的结果和使用状态
        M->>H: 确认可用后附 face_trx_no 申请短信
    else 正常受理
        H-->>M: 短信请求受理
    end
    U->>M: 用户确认验证码
    M->>H: 对应产品的短信支付确认
    M->>H: 查询原支付订单
    H-->>M: 已签名支付结果
```

支付短信返回明确的核身要求时，接入方可在核身成功后继续原业务。超时或结果未知时先查原单。SDK 不自动申请核身、接收验证码或重复扣款。

## 结果校验

| 字段 | 查询 | 异步通知 |
| --- | --- | --- |
| `status` | 100 认证成功、101 失败、102 未认证、107 认证中、108 已创建 | 100、101、102 |
| `used_status` | 0 未使用、1 已使用 | 同左 |
| `used_biz_type` | 可选，`FASTPAY_SIGN` 为快捷签约，`FASTPAY_PAY` 为快捷交易 | 同左 |
| `err_code` | 成功时为 0 或未返回 | 同左 |

`FaceResult.Usable()` 仅在认证成功、未使用、无已用业务类型、流水有效且无矛盾错误码时返回真。使用前仍须把商户、用户、本次操作和原申请对应起来。认证通过不能确认签约或付款结果。

页面回跳的 `errCode`、`mchOrderNo`、`faceTrxNo`、`liveRate` 仅用于页面流转。异步通知经独立验签和幂等接收后返回小写 `success`。指引列出最多 5 次投递，间隔 5、20、60、120 秒。不要在日志、控制台或异常中输出实名资料和启动地址。

[汇聚支付](huiju.md) · [协议矩阵](huiju_protocols.md) · [申请与通知测试](../huiju/fastpay_face_test.go) · [状态与原单回归](../huiju/fastpay_face_result_test.go)
