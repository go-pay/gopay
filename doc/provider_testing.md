# 四家支付渠道的离线接入测试

本页用于新增或维护 GoPay 渠道接口。先从当前渠道的外部包示例开始。它们只调用公开的 SDK 方法，不读取商户配置，不发送真实交易。响应由测试端按每种协议独立生成。查看命令行参数时使用 [CLI 手册](cli.md) 的 `help --all`。

## 运行一份完整样本

在有对应 Go 工具链和已校验模块缓存的仓库根目录，选择一条命令。第一次在干净机器上准备依赖可使用 `go mod download` 和 `go mod verify`。日常测试保持只读模块模式。

```sh
go test -mod=readonly -count=1 -v -run '^(TestQueryContract|Example.*)$' ./yeepay
go test -mod=readonly -count=1 -v -run '^(TestQueryContract|Example.*)$' ./huiju
go test -mod=readonly -count=1 -v -run '^(TestQueryContract|Example.*)$' ./huifu
go test -mod=readonly -count=1 -v -run '^(TestQueryContract|Example.*)$' ./shouxinyi
```

| 渠道 | 外部调用样本 | 查单入口 | 原金额 | 成功、处理中、失败 |
| --- | --- | --- | --- | --- |
| 易宝 | [yeepay/example_test.go](../yeepay/example_test.go) | `QueryOrderDetail` | 元 `1.23` | `SUCCESS`、`PROCESSING`、`FAIL` |
| 汇聚 | [huiju/example_test.go](../huiju/example_test.go) | `AggregateQueryDetail` | 元 `1.23` | `100`、`102`、`101` |
| 汇付 | [huifu/example_test.go](../huifu/example_test.go) | `V4ScanpayQueryDetail` | 元 `1.23` | `S`、`P`、`F` |
| 首信易 | [shouxinyi/example_test.go](../shouxinyi/example_test.go) | `QueryOrderDetail` | 分 `123` | `SUCCESS`、`INIT`、`FAILED` |

查单正常返回包含失败状态的已签名证据是合法结果。签名不通过、原单错配、没有可信的金额或网络超时均应返回错误，不能把未知当成失败再发一笔。银行冲退、冻结和结算状态需另按相应产品核对。

## 新增接口时如何复用

1. **记录来源和版本。** 在对应的协议手册标出请求方法、路径、版本位置、金额单位、状态枚举、回调格式和重试语义。先明确哪些字段在应答中根本不返回。
2. **写外部包测试。** 参考同渠道的 `example_test.go`，只注入 `http.Client` 或 `RoundTripper`。在 `Lookup` 里使用真实公开客户端、调用方的 context 和原始预期记录。检查平台回显，不能把本地预期值补进响应。
3. **独立生成应答。** 在 `Respond` 里断言 HTTP 方法、路径、协议版本和字段集合，使用合成资料和独立平台密钥生成完整响应。定序签名用协议表逐项写出原文，整段 JSON 签名保留空格、顺序和数字尾零。不要调用被测的生产排序函数来产生预期原文。
4. **验证每个错误的原因。** 先让正确回包通过，再只变更一个条件。错商户、错订单、错金额等样本要重新签名，确保真正执行身份与金额校验。另写签名后篡改原文的测试，确保验签生效。
5. **验证负面场景。** 超时、取消、重定向和响应体上限要核对错误类型与实际发包次数。通知分别测试重名字段、重复表单参数、跨产品报文、先验签再取业务字段和幂等应答。
6. **扩展产品特有断言。** 表格中的状态只适用于对应查单。退款、代付、关单、核身和短信确认按各自协议补样本。已受理但没有终态时应保留原请求号。更新示例后，再运行所有门禁。

[通用场景](../internal/paytest/query.go)维护每家 18 个子测试。三种可信状态，商户、订单、平台单号、金额和未知状态五种不一致，缺签、错签、签后改金额和重复字段四种报文问题，以及跳转、超大回包、HTTP 错误、超时、传输异常和取消六种网络情况。此工具只用于 SDK 仓库内的测试。不要在业务模块导入 GoPay 的 `internal` 包。

```mermaid
flowchart TD
    A[阅读指定产品的协议表] --> B[建立已保存的合成原单]
    B --> C[独立实现测试应答编码]
    C --> D[从公开 SDK 接口发起查证]
    D --> E[正确与失败状态分别通过]
    E --> F[只改变一个条件并重新签名]
    F --> G{拒绝原因与预期一致}
    G -->|否| H[检查调用映射和验签边界]
    H --> D
    G -->|是| I[执行本地门禁和内网断网复验]
```

## 整套检查

```sh
go run -mod=readonly ./internal/paycheck ci
go run -mod=readonly ./internal/paycheck fuzz 30s
```

第一条检查依赖、格式、vet、构建、覆盖率、随机顺序和竞态。根据当前平台实际选中的测试源码，核对顶层测试、模糊测试种子和可执行示例。出现 `skipped`、`failed`、`missing` 非零或空包即失败。第二条发现所有受维护的模糊测试目标并分别给出执行次数，每个目标独立计时。

普通测试还会逐包输出 `statements` 和 `uncovered`。每个目标包都须有可执行语句且 `uncovered=0`。如报告指向未覆盖的位置，可在隔离环境复查对应包，例如：

```bash
go test -mod=readonly -count=1 -covermode=atomic -coverprofile=coverage.out ./huiju
go tool cover -func=coverage.out
awk '$2 > 0 && $3 == 0' coverage.out
```

覆盖文件是本地临时产物。修复时核对实际请求、签名字段和返回结果，保留原单核查、金额上限与异常处理。即使显示 `100.0%`，门禁也会根据原始计数拒绝四舍五入掩盖的漏测语句。

工具输出的 `-test.shuffle` 种子可用于重现同一包内的执行顺序。复查时用同一提交和工具链，结合 `go test -mod=readonly -shuffle=<种子> -count=1` 指定出错包。不要将原始失败日志、密钥、证件、账户资料或完整银行响应粘贴到评审和示例中。

## 验收范围

离线测试证明的是已列场景和合成协议证据。上线还需核实商户开通、实际产品版本、平台公钥、回调地址、来源 IP、渠道开关以及授权测试环境返回的真实格式。实际通知须在受控环境中脱敏并重新签名后再制作回归样本。运行 `go test ./...` 前应在操作系统层禁网，避免上游其他产品的示例联系真实网关。设置 `GOPROXY=off` 只能阻止模块下载。

[能力矩阵](provider_plan.md) · [易宝](yeepay_protocols.md) · [汇聚](huiju_protocols.md) · [汇付](huifu_protocols.md) · [首信易](shouxinyi_protocols.md)
