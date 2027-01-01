# GoPay 命令行

`gopay` 是 GoPay 的命令行入口。可在本地校验参数、创建临时收款单、取得调起链接、提交单笔付款、查询原单、申请退款和验证异步通知。业务余额、提现审核、补账和重试调度仍由接入方负责。

## 一、构建与帮助

在包含四家渠道的 GoPay 源码根目录运行。Windows 可将输出名改为 `gopay.exe`。

```sh
go build -mod=readonly -trimpath -o gopay ./cmd/gopay
./gopay version
./gopay help
./gopay help huiju
./gopay help --all
./gopay help huiju --all
./gopay yeepay payout-submit --help
```

下文用 `gopay` 指代本地二进制。可用 `go run -mod=readonly ./cmd/gopay` 替换它做离线试验。脚本需要区分错误类型时，请直接执行编译后的程序，`go run` 会把子进程的非零退出码映射成自己的错误码。

### 脚本和 AI 获取参数

`gopay help --all` 返回当前 SDK 版本和所有渠道命令，`gopay help huiju --all` 可只取汇聚。单条命令用 `gopay help yeepay payout-submit` 或 `gopay yeepay payout-submit --help`。帮助不会读取配置、凭据或请求文件。

| JSON 字段 | 用途 |
| --- | --- |
| `command`、`action`、`summary` | 命令名、操作类别和简要说明 |
| `options`、`required` | 全部可用参数和始终必填的输入。字段名不带 `--`，身份参数也能由配置提供 |
| `unit`、`conditions` | 金额单位与版本、产品、交易状态相关的附加条件 |
| `defaultMode`、`activate` | 默认执行模式和额外开关。确认值只是占位符，执行前必须另行获得授权 |
| `credentialEnv` | 适用的环境变量名。不同签名方式按条件选用，私有文件可替代对应环境变量 |
| `exampleArgs`、`stdin`、`files` | 不含程序名的参数数组、合成标准输入和文件要求。按参数数组调用，不拼接 shell 命令 |

`exampleArgs` 从不包含联网、签发或确认开关。通知验签要换成实际收到的原始报文及匹配的公钥或私钥。依赖前一步回执的命令需要先取得对应的真实回执。示例中的合成卡号、证件、验证码和金额仅供验证格式，不能用于实际业务。脚本必须检查退出码以及 `outcome`、`sent`、`accepted` 和 `unknown`。

## 二、先离线校验

以下示例都用合成资料，默认不发送网络请求。执行命令后，标准输出只有一份 JSON。

```sh
gopay huiju aggregate-prepay --merchant-no DEMO --trade-merchant-no SHOP --order-no DEMO_01 --amount 0.01 --product-name 商品 --product WEIXIN_NATIVE
gopay yeepay cashier-order --merchant-no DEMO --order-no DEMO_02 --amount 0.01 --goods-name 商品 --notify-url https://merchant.invalid/notify
```

| 字段 | 如何使用 |
| --- | --- |
| `mode`、`action` | `dry-run` 为离线计划，`issue` 为本地签发，`live` 为联网模式，`verify` 为本地通知验证。操作分别为 `validate`、`query`、`submit`、`issue` 或 `verify` |
| `valid`、`sent` | 前者表示参数通过校验，后者表示已进入 HTTP 传输。服务器可能还没收到请求 |
| `reference`、`amount`、`unit` | 本次核对的请求标识、期望金额与单位。金额为字符串。首信易使用 `--amount-fen 1`，其他渠道使用 `--amount 0.01` |
| `environment`、`merchantFingerprint` | 目标环境和商户标识摘要。先核对商户配置，摘要仅供区分配置 |
| `confirmation` | 离线提交计划的摘要。核对本次操作后，才可将原值作为 `--confirm` 传入 |
| `accepted`、`outcome` | 只有提交受理时 `accepted=true`。对账看 `outcome` 及签名内的 `status`、`transaction`、`isReversed`，不要用退出码判断是否到账 |
| `unknown`、`error` | 发出后发生超时、重定向、验签不通过、字段不一致或未知状态，保留原号查证。通知验签失败不得入账 |
| `launchSaved` | 调起资料已写入 `--launch-file`。未指定文件时不输出收银台链接、支付串或二维码 |

### 命令执行规则

1. 先保存本次商户、产品、收款人、原始订单或付款请求号、金额、单位和通知地址。在安全目录准备配置，收款人信息仅从 `--request-file` 或标准输入读取。
2. 查询命令加 `--live` 后联网。提交命令先按原参数运行一次，在本地核对计划、收款人和金额并取得授权。再次执行同一命令，额外传入 `--live --confirm <本次计划的完整摘要>`。固定字符串 `LIVE` 无效。禁止将计划自动管道到提交命令。
3. 参数、SDK 版本、目标环境和请求文件内容参与摘要。不要改变输入字节，换行或空格变化也会使确认值失效。摘要用于发现参数变化。它无法证明操作者身份或取代业务审批。实际授权由持有凭据的环境管理。
4. 预支付如需向付款人展示链接，应在校验和提交时均指定 `--launch-file`，使用受保护目录下未占用的新文件。文件按独占方式创建，类 Unix 权限为 `0600`。Windows 继承目录 ACL。只将指定字段交给可信支付界面，禁止输出整份文件到终端、聊天或 CI 日志。
5. 联网超时默认 30 秒，`--timeout` 支持 Go 时长格式，范围为 1 秒到 5 分钟。SDK 自身的较短超时仍然有效。收到中断或遇到结果不明时使用原号查询。

```mermaid
flowchart TD
    A[读取渠道与操作参数] --> B{参数校验}
    B -->|失败| X[拒绝发送]
    B -->|通过| C{运行模式}
    C -->|离线| D[输出校验结果和提交摘要]
    C -->|验签| E[核对原始通知与原单]
    C -->|联网查询| F[查询原请求]
    C -->|资金提交| G{确认摘要匹配}
    G -->|否| X
    G -->|是| H{独占登记原请求号}
    H -->|已登记或无法登记| X
    H -->|首次| I[只发送一次]
    I --> J{平台签名和原单核对}
    J -->|未确认| K[保留原号，停止提交]
    J -->|已受理| L[保存受理或调起资料]
    K --> F
    L --> F
    F --> M[读取已核实的当前状态]
```

### 防重复提交与退出码

同一环境、渠道、商户、操作类别和请求号共用一次本地提交登记。CLI 在首次发送前独占创建并同步 `.intent` 文件，内容仅为计划摘要。金额、收款人或文件路径变化不会重新开放原请求号。程序中断、写出失败、网络超时、明确失败均保留记录。默认目录为 Go `os.UserConfigDir()` 下的 `gopay/operations`，也可用 `GOPAY_STATE_DIR` 指定固定的私有绝对目录。类 Unix 环境目录使用 `0700`。

同一次提交涉及多笔指令时，先按固定顺序为全部请求号独占登记。若发现已有记录并且本次尚未发送，只回滚本次新建且文件身份仍相同的占位。进程中断或磁盘同步异常时可能保留未发出的占位，需先核查原单。单笔代付与批内明细共用同一订单号空间。

本地登记只保护共享同一目录且具有可靠独占创建语义的调用。多主机、不同用户、容器重建或切换目录时仍须由调用方保证全局唯一请求号和幂等。不要通过删除登记、换目录、换渠道或改请求号绕过重复提交保护。

| 退出码 | 结果与处理 |
| ---: | --- |
| 0 | 帮助、校验、受理或查询完成。可能是 `validated`、`issued`、`accepted`、`pending`、`observed`、`closed` 或 `succeeded` |
| 1 | 输出或保存调起文件失败。可能已经提交，请查原单 |
| 2 | 参数、配置、确认值或发送前校验不通过。核对命令帮助和本地配置 |
| 3 | 受信报文显示失败、拒绝、取消、冲退、退款中断、充值入账异常、要求身份核验或批量部分成功。按对应产品规则核查 |
| 4 | 结果未知或通知无法核实。不要自动重试，使用原请求号查证 |
| 5 | 提交登记冲突、状态目录不可用或平台受理后的回执登记失败。检查 `sent`、`accepted` 和原单。若 `sent=true`，不能重发 |

## 三、商户配置与密钥

`--profile` 是可选的本地 JSON 配置。字段名对应同名命令参数，不含前导短横线。仅允许当前渠道的身份、环境、签名类型和密钥文件路径。同一字段不能再由命令行覆盖。配置不能设置 `live`、`confirm`、金额、订单号或任意网关。相对密钥路径从配置文件所在目录解析。

示例文件 `yeepay.json`

```json
{
  "provider": "yeepay",
  "app-key": "DEMO_APP",
  "merchant-no": "DEMO",
  "merchant-private-key-file": "keys/merchant.pem",
  "platform-public-key-file": "keys/platform.pem"
}
```

| 渠道 | 主要参数 | 密钥来源 |
| --- | --- | --- |
| 易宝 | `--merchant-no`、可选 `--parent-merchant-no`，联网或验签时提供 `--app-key` 或 `GOPAY_YEEPAY_APP_KEY` | `GOPAY_YEEPAY_MERCHANT_PRIVATE_KEY`、`GOPAY_YEEPAY_PLATFORM_PUBLIC_KEY` |
| 汇聚聚合 | `--merchant-no`，`--sign-type MD5` 或 `RSA`，按签约选定 | 默认 `--api-key-file` 或 `GOPAY_HUIJU_API_KEY`。RSA 使用下行的密钥来源，按产品单独配置 |
| 汇聚委托付款 | `--merchant-no`，`--sign-type 2` 或 `3` | `GOPAY_HUIJU_MERCHANT_PRIVATE_KEY`、`GOPAY_HUIJU_PLATFORM_PUBLIC_KEY` |
| 汇付 | `--sys-id`、`--product-id`、可选 `--merchant-no`，默认 `--environment test`，生产明确选择 `production` | `GOPAY_HUIFU_MERCHANT_PRIVATE_KEY`、`GOPAY_HUIFU_PLATFORM_PUBLIC_KEY` |
| 首信易 | `--merchant-id`、按商户类型选填 `--partner-id` | `GOPAY_SHOUXINYI_MERCHANT_PRIVATE_KEY`、`GOPAY_SHOUXINYI_PLATFORM_PUBLIC_KEY`。通知另需 `--encrypt-key-file` 或 `GOPAY_SHOUXINYI_ENCRYPT_KEY` |

RSA 私钥和平台公钥也可使用 `--merchant-private-key-file` 和 `--platform-public-key-file`。文件优先，读取失败直接报错。普通离线计划不读取签名密钥。除汇付默认联调外，这些渠道联网使用 SDK 固定的生产地址。没有自由填写网关、忽略证书或失败切换端点的命令行开关。密钥、商户资料、收款资料、回调和调起文件应保存在仓库以外的私有目录。

## 四、收款与查单

以下示例在联网前都能独立校验。收款方先在自己的系统中创建真实且唯一的请求号。若用于临时充值，CLI 只负责创建渠道收款单并返回支付调起凭证。

```sh
gopay yeepay cashier-order --profile ./yeepay.json --order-no PAY_01 --amount 0.01 --goods-name 商品 --notify-url https://merchant.invalid/pay --launch-file ./checkout.json
gopay yeepay order-query --profile ./yeepay.json --order-no PAY_01 --amount 0.01
gopay huiju aggregate-prepay --merchant-no DEMO --order-no PAY_02 --trade-merchant-no SHOP --product WEIXIN_NATIVE --product-name 商品 --amount 0.01 --launch-file ./qr.json
gopay huiju aggregate-query --merchant-no DEMO --order-no PAY_02 --amount 0.01 --product WEIXIN_NATIVE
gopay huiju aggregate-close --merchant-no DEMO --order-no PAY_02 --product WEIXIN_NATIVE
gopay huiju legacy-close --merchant-no DEMO --order-no OLD_01 --product ALIPAY_NATIVE
```

- 易宝 `aggregate-prepay` 与 `cashier-order` 使用同一组收款参数。聚合另传 `--request-file`，其中包含 `channel`、`payWay`、`scene` 和 `userIp`。收银台链接保存为 `cashierUrl`，聚合支付参数保存为 `prePayTn`。
- 汇聚聚合可用 `--request-file` 提供产品扩展字段，如 `q5_OpenId` 和 `q7_AppId`。调起资料采用 `rc_Result` 和 `rd_Pic`。关单受理后查原单。查单可追加 `--transaction` 核对已保存的平台流水。
- `legacy-close` 只操作原始 V1.2 `.action` 的微信或支付宝订单。可选 `--transaction` 传原平台流水。旧接口应答不回显原单，通过后仍要按原协议查证。`aggregate-close` 用于 `tradeRt`，两种关单命令不做失败切换。
- 把上面命令的 `--launch-file` 放在已经建好的私有目录。命令只负责保存调起信息，不会打开浏览器或消费链接。

### 汇聚聚合表单与支付宝 H5

`aggregate-prepay` 的 `--request-file` 可包含产品扩展字段。`qj_DJPlan` 与 `qn_SpecialInfo` 可直接传对象或内嵌 JSON 字符串。SDK 会保留字段顺序、原始空格和数值精度。云微小程序可在 `p8_ReturnUrl` 指定页面路径。开票字段见[开票预检](huiju_invoice.md)。

示例文件 `aggregate-extra.json`

```json
{"p7_Mp":"ORDER_H5","qn_SpecialInfo":{"user_ip":"192.0.2.10"}}
```

```sh
gopay huiju alipay-h5-form --merchant-no DEMO --trade-merchant-no SHOP --order-no H5_01 --amount 0.01 --product-name 图书 --request-file ./aggregate-extra.json --launch-file ./h5-form.json
```

本命令固定 `ALIPAY_H5` 和 `MODEL2`，不要在输入文件中重复提供模式。仅在核准本次计划后追加 `--issue --confirm <计划摘要>` 本地签发。输出 `issued`、`sent=false`，表单和签名只保存到新文件。不会访问汇聚、打开浏览器或确认交易成功。同一订单号与普通聚合下单共用本地登记。`MODEL1` 与 `MODEL3` 使用普通 `aggregate-prepay`。具体时序见[支付宝 H5 直接跳转](huiju.md#支付宝-h5-直接跳转)。

### 易宝关单

```sh
gopay yeepay trade-close --merchant-no DEMO --order-no PAY_01
gopay yeepay aggregate-close --merchant-no DEMO --order-no PAY_04 --channel ALIPAY
gopay yeepay combined-close --parent-merchant-no PLATFORM --order-no MAIN_01
```

三条命令均需生成计划并单独确认。交易和合单关单的定位键最多 32 位，聚合关单最多 64 位。商户单号超过交易关单的上限时，保留原始 `--order-no`，另传从已验签查单结果取得的 `--transaction`。指定后只向平台传易宝订单号，原商户单号用于回显比对和防重。

- `aggregate-close` 在本地检查 `--channel WECHAT` 或 `--channel ALIPAY`，不把这个参数上送。请按原单确认渠道，微信直连 B2B 不支持该接口。
- `combined-close` 关闭合单主单，使用发起方商编，命令不接受 `--merchant-no`。
- 受理结果缺少可核对的商户订单号时返回 `unknown`。收到 `accepted` 后仍应查证原支付状态。`order-query` 对已核对的 `CLOSE` 返回 `closed`。合单查询按产品规则提供子单商户请求号。

### 易宝余额与记账簿

示例文件 `book.json`

```json
{"ypAccountBookNo":"DEMO_BOOK"}
```

```sh
gopay yeepay account-balance-query --merchant-no DEMO
gopay yeepay all-balances-query --merchant-no DEMO
gopay yeepay account-book-query --merchant-no DEMO --parent-merchant-no PARENT --request-file ./book.json
```

查询加 `--live`。资金账户看 `balance.amount` 和 `balance.status`，全部账户看 `accounts` 及可选的 `balance.totalAmount`。记账簿只输出类型和可用、冻结金额，不显示账簿号和证件资料。查询成功时输出 `observed`。字段表见[易宝账户查询](yeepay_protocols.md#账户查询)。

### 易宝商户账户充值

先确认目标是向商户在易宝的账户充值。银行汇款的汇款备注码和个人或企业网银的收银台地址分别保存在 `--launch-file` 指定的新文件中。下列示例只校验参数，不写文件。

```sh
gopay yeepay recharge-submit --merchant-no DEMO --request-no RC_01 --pay-type BANK_TRANSFER --amount 1.20 --launch-file ./remittance.json
gopay yeepay recharge-query --merchant-no DEMO --request-no RC_01 --pay-type BANK_TRANSFER --amount 1.20
```

示例文件 `recharge-bank.json`

```json
{"bankCode":"BOL","redirectUrl":"https://merchant.invalid/return"}
```

```sh
gopay yeepay recharge-submit --merchant-no DEMO --request-no RC_02 --amount 1.20 --pay-type B2B --account-type FEE_ACCOUNT --fee-type INTER --notify-url https://merchant.invalid/recharge --request-file ./recharge-bank.json --launch-file ./recharge-start.json
gopay yeepay recharge-query --merchant-no DEMO --request-no RC_02 --pay-type B2B --amount 1.20 --transaction YP_02
```

`--pay-type` 选择 `BANK_TRANSFER`、`B2B`、`B2C`、`BANK_PAY` 或 `QUICK_PUBLIC`。后三类银行操作和企业网银均须提供私有 JSON 文件或标准输入。按[充值方式字段表](yeepay_recharge.md#下单)直接填写扩展对象里的字段，可选附加 `remark` 和 `macAddress`。金额与商户身份只能从命令参数或商户配置取得。默认资金账户 `FUND_ACCOUNT`、外扣 `OUTER`。计划中会显示 `accountType`、`feeType` 和 `product`，请与授权指令逐项比对。

下单即使同步返回 `PAY_SUCCESS` 或 `SUCCESS` 也只报告 `accepted`。用已保存的请求号查单，`--amount` 始终是原充值金额，可另给 `--transaction` 核对平台充值号。`creditAmount` 与 `fee` 分别为查单回显的入账金额和手续费。`accounting_exception` 表示入账异常，需核查原申请，禁止重发。`recharge-notify` 按原始表单、金额、支付方式与账户类型核对，非默认账户要提供 `--account-type`。

## 五、代付

`--request-file -` 从标准输入读取一个 UTF-8 JSON 对象。也可以直接传入私有文件。请求号、订单号和金额只从命令参数读取，文件不能覆盖这些字段。

### 易宝企业付款

示例文件 `receiver.json`

```json
{
  "receiveType": "REAL_TIME",
  "receiverAccountNo": "DEMO_ACCOUNT",
  "receiverAccountName": "DEMO_HOLDER",
  "bankAccountType": "DEBIT_CARD",
  "receiverBankCode": "DEMO_BANK"
}
```

```sh
gopay yeepay payout-validate --merchant-no DEMO --request-no OUT_01 --amount 0.01 --request-file ./receiver.json
gopay yeepay payout-submit --profile ./yeepay.json --request-no OUT_01 --amount 0.01 --request-file ./receiver.json
gopay yeepay payout-query --profile ./yeepay.json --request-no OUT_01 --amount 0.01
```

`payout-validate` 仅校验，真正提交的确认摘要由 `payout-submit` 的离线计划提供。付款查询核对的是申请付款金额。若银行后续冲退，`isReversed=true` 优先于曾经的 `SUCCESS`，结果标记为 `reversed`。

### 易宝 YJZF 快捷协议支付

GoPay CLI 将 YJZF 的首次用卡、绑卡支付、短信申请和确认支付拆成四个固定命令。卡号、证件号、手机号、绑卡号、令牌和验证码只从私有 JSON 文件或标准输入读取。每一步都先生成离线计划，联网提交仍需 `--live --confirm <本次摘要>`。

```sh
gopay yeepay yjzf-firstpay --merchant-no DEMO --parent-merchant-no DEMO --request-no YJZF01 --request-file ./yjzf-firstpay.json
gopay yeepay yjzf-bindpay --merchant-no DEMO --parent-merchant-no DEMO --request-no YJZF02 --request-file ./yjzf-bindpay.json
gopay yeepay yjzf-sendsms --merchant-no DEMO --parent-merchant-no DEMO --request-no REC01 --request-file ./yjzf-sendsms.json
gopay yeepay yjzf-confirm --merchant-no DEMO --parent-merchant-no DEMO --request-no REC01 --request-file ./yjzf-confirm.json
```

示例文件 `yjzf-firstpay.json`

```json
{"token":"DEMO_TOKEN","version":"1.0","userIp":"192.0.2.1","userNo":"DEMO_USER","userType":"PERSON","cardNo":"DEMO_CARD","owner":"DEMO_NAME","idNo":"DEMO_ID","phoneNo":"13800000000"}
```

示例文件 `yjzf-bindpay.json`

```json
{"token":"DEMO_TOKEN","version":"1.0","userIp":"192.0.2.1","userNo":"DEMO_USER","userType":"PERSON","bindId":"DEMO_BIND"}
```

示例文件 `yjzf-sendsms.json`

```json
{"token":"DEMO_TOKEN","version":"1.0","recordId":"REC01"}
```

示例文件 `yjzf-confirm.json`

```json
{"token":"DEMO_TOKEN","version":"1.0","recordId":"REC01","verifyCode":"000000"}
```

首次用卡或绑卡申请返回的 `recordId` 由接入方安全保存。发送短信和确认支付的 `--request-no` 必须与 JSON 中的 `recordId` 一致。`CAS00000` 只表示当前请求受理，确认后仍要通过易宝原单查证，不能把短信申请或确认响应当成到账成功。

### 汇聚旧单笔代付查证

示例文件 `legacy-payout.json`

```json
{"tradeMerchantNo":"SHOP","receiverAccountNoEnc":"DEMO_ACCOUNT","receiverNameEnc":"DEMO_HOLDER"}
```

```sh
gopay huiju legacy-payout-query --merchant-no DEMO --order-no DEMOORDER001 --amount 1.20 --request-file ./legacy-payout.json
```

仅适用于旧 104/105 代付。原指令有报备商户时用相同的 `tradeMerchantNo`，已知平台流水时加 `--transaction`。收款资料只用于本地比对，联网查询不发送这些字段。平台返回 214 时保留为未确认，不重发付款。通知与回写方式见[旧代付手册](huiju_legacy_payout.md)。

### 汇聚账户余额

```sh
gopay huiju account-balance-query --merchant-no DEMO
gopay huiju advance-balance-query --merchant-no DEMO
```

两个命令只支持旧协议 108 的商户 API 密钥。加 `--live` 后每次只查询一种账户，成功返回 `outcome=observed` 和 `balance`。`product=settlement` 为可取余额，`product=advance` 为收款余额。`availableAmount` 和 `frozenAmount` 保留人民币原金额字符串，收款账户另有 `currentAmount` 当日未清算金额和 `usedAmount` 当日已使用金额。余额不代表某笔付款的结果。详见[账户字段表](huiju.md#账户余额查询)。

### 汇聚委托付款

示例文件 `remit.json`

```json
{
  "receiver_account_no": "DEMO_ACCOUNT",
  "receiver_name": "DEMO_HOLDER",
  "receiver_account_type": "201",
  "paid_use": "204",
  "paid_desc": "货款"
}
```

```sh
gopay huiju remit-submit --merchant-no DEMO --order-no OUT_02 --amount 0.01 --request-file ./remit.json
gopay huiju remit-query --merchant-no DEMO --order-no OUT_02 --amount 0.01 --request-file ./remit.json
```

单笔 V2 固定商户复核。支持 `--product` 指定委托付款产品，组合付还需 `--first-product`。默认沿用 Z 产品。产品代码见[汇聚付款产品表](huiju.md#委托付款-v201)。对公账户传 `receiver_account_type=204` 和 `receiver_bank_channel_no`。查询沿用提交时的收款资料，在本地与已解密的回包核对，查询仅上送原订单号，报备号在本地核对。提交 `204` 和查询 `214` 均为已核实的未受理结果，不重新发送。`201` 是受理或已创建，`205` 才是平台报告付款成功。

### 汇聚批量委托付款

`--request-file` 传一份 1 到 200 行的 JSON 数组。每笔商户订单号仅允许字母和数字，独立且不可重复。提交固定使用 `is_checked=201`，出款前由商户复核。查询和验证通知时使用提交前保存的同一份明细。收款资料不会再次发送给查单接口。

示例文件 `batch.json`

```json
[
  {"merchant_order_no":"ITEM01","receiver_account_no":"DEMO_ACCOUNT","receiver_name":"DEMO_NAME","receiver_account_type":"201","paid_amount":"0.01","paid_use":"204","paid_desc":"货款"},
  {"merchant_order_no":"ITEM02","receiver_account_no":"DEMO_CORP","receiver_name":"DEMO_COMPANY","receiver_account_type":"204","receiver_bank_channel_no":"DEMO_BRANCH","paid_amount":"0.02","paid_use":"204","paid_desc":"货款"}
]
```

```sh
gopay huiju batch-remit-submit --merchant-no DEMO --batch-no BATCH_01 --amount 0.03 --request-file ./batch.json
gopay huiju batch-remit-query --merchant-no DEMO --batch-no BATCH_01 --amount 0.03 --request-file ./batch.json
```

批次金额由 SDK 按分求和，必须和 `--amount` 一致。下单可传 `--notify-url`。组合付传 `--product BANK_PAY_COMPOSE_ORDER` 和 `--first-product`，优先产品仅支持 Z 或 R。查询和通知可以加 `--transaction` 绑定汇聚平台批次号。

| 输出 | 含义 |
| --- | --- |
| `batchSize` | 商户原始明细总笔数 |
| `batch.acceptedCount`、`batch.acceptedAmount` | 已受理笔数和金额，不能据此判断到账 |
| `batch.successCount`、`batch.failedCount`、`batch.pendingCount` | 按已核实的明细分别统计，金额见对应的 `*Amount`，手续费汇总为 `fee` |
| `outcome=partial` | 批次已完成，但并非整批成功。退出码 3，按单笔证据核实，禁止重发整批 |

CLI 不打印明细、收款资料或银行错误原文。需要逐笔处理时使用 `QueryBatchRemitDetail` 或 `VerifyBatchRemitNotifyDetail`，与已保存的原始指令核对。

### 首信易余额

```sh
gopay shouxinyi balance-query --merchant-id DEMO --currency CNY --account-type fundAccount
gopay shouxinyi balance-snapshot --merchant-id DEMO --currency JPY --snapshot-date 2020-01-02
gopay shouxinyi transfer-balance-query --merchant-id DEMO --request-id QUERY01
```

查询加 `--live`，使用北京时间生成查询时间戳。实时账户和日终余额默认查询 CNY 总账户。顶层 `accountType` 是请求的类型，`balance.type` 只展示回显。快照日期必须早于当天。可代付余额仅有 `balance.availableAmount`，不能套用账户总额。根据 `balance.unit` 区分 `fen` 和日元 `yen`。详见[余额字段表](shouxinyi_protocols.md#余额查询)。

### 首信易商户提现

提现到商户已绑定的结算卡。`--amount-fen` 表示商户提现金额，单位分。普通提现只需商户身份、原请求号、分金额和通知地址。近场场景用私有 JSON 传 `location` 的 `lng`、`lat` 字符串，可另传 `remark`。提交文件不接受卡号或户名。

```sh
gopay shouxinyi withdraw-submit --merchant-id DEMO --request-id WD01 --amount-fen 100 --notify-url https://merchant.invalid/withdraw
gopay shouxinyi withdraw-submit --merchant-id DEMO --request-id WD02 --amount-fen 100 --notify-url https://merchant.invalid/withdraw --depute-mark DO_DEPUTE --received-fen 98 --fee-fen 2
gopay shouxinyi withdraw-query --merchant-id DEMO --request-id WD02 --amount-fen 100 --transaction TX02 --received-fen 98 --depute-mark DO_DEPUTE
```

托管模式下如指定预期到账金额，须同时提供已核实的手续费。`--fee-fen` 只用于本地复算下限，不会发给平台。受理结果保留平台提现流水，终态需另行查证。查询和通知可通过 `--account-file` 指定私有 JSON，只写需要核对的 `accountType`、`accountName`、`bankCode` 和 `bankCardNumberDec`，这些资料不会发给网关或写入标准输出。

查单的 `status` 取自已验证的 `withdrawStatus`，`pending` 表示待处理或提现中。`expectedReceivedFen` 和 `receivedFen` 分别为预期及平台回传的到账金额。超时未取得平台单号时，可省略 `--transaction` 查询原请求。提现退票通过独立命令验证。详见[提现流程](shouxinyi_protocols.md#商户提现)。

### 首信易单笔代付

示例文件 `payee.json`

```json
{"name":"DEMO_HOLDER","bankCardNum":"DEMO_ACCOUNT"}
```

```sh
gopay shouxinyi transfer-submit --merchant-id DEMO --request-id OUT_03 --amount-fen 1 --notify-url https://merchant.invalid/payout --request-file ./payee.json
gopay shouxinyi transfer-query --merchant-id DEMO --request-id OUT_03 --amount-fen 1
```

按签约场景提供 `bankName`、`branchBankName` 和 `remark`。所有金额都是人民币分。提交同步应答的 `SUCCESS` 只作为受理保存。

### 首信易统一收单

下单命令从标准输入或私有文件读取 `PayOrder` 的商品和付款参数。商户、服务商、请求号、金额由命令参数提供，币种固定 CNY，签名由 SDK 创建。输入文件不要重复传 `merchantId`、`partnerId`、`requestId`、`orderAmount`、`orderCurrency` 或 `hmac`。下面的 IP 和地址仅用于说明格式。

示例文件 `order.json`

```json
{
  "notifyUrl": "https://merchant.invalid/payment-notify",
  "callbackUrl": "https://merchant.invalid/return",
  "clientIp": "192.0.2.10",
  "productDetails": [{"name": "测试商品", "quantity": 2, "amount": "5"}],
  "payer": {},
  "timeout": "15"
}
```

```sh
gopay shouxinyi payment-submit --merchant-id DEMO --request-id PAY_06 --amount-fen 10 --request-file ./order.json
gopay shouxinyi payment-query --merchant-id DEMO --request-id PAY_06 --amount-fen 10
gopay shouxinyi payment-cancel --merchant-id DEMO --request-id PAY_07
```

`quantity` 支持正整数和规范的正整数字符串，`amount` 是单价的分字符串。默认复算商品明细，合计应等于 `--amount-fen`。例如商品总额 10 分、优惠后收款 9 分时用 `--product-total-fen 10 --amount-fen 9`。结果分别列出 `productTotalFen` 和 `amount`，实际上送的订单金额始终来自 `--amount-fen`。

需要保存二维码、跳转地址或支付令牌时，在生成计划时就提供 `--launch-file`。下单返回 `REDIRECT` 和 `SUCCESS` 都只表示受理。取消命令使用未完成支付的商户请求号，不核对金额，调用成功后再查原支付状态。

### 首信易原路退款

```sh
gopay shouxinyi refund-submit --merchant-id DEMO --request-id REF_06 --order-id PAYMENT_SERIAL --amount-fen 1 --notify-url https://merchant.invalid/refund-notify
gopay shouxinyi refund-query --merchant-id DEMO --request-id REF_06 --amount-fen 1
```

`--order-id` 必须来自原支付查单或已验签支付通知中的 `serialNumber`。`--request-id` 是新的退款请求号。查询和通知可加 `--transaction` 绑定退款平台流水。需要备注、归集或退回补贴明细时，用可选的 `--request-file` 传 `RefundOrder` 的扩展字段，不重复传身份、金额、原支付流水或通知地址。见[退款协议矩阵](shouxinyi_protocols.md#退款单号和状态)。

## 六、退款与明细

易宝的 `--transaction` 是原支付平台单号，退款查询和通知用 `--refund-transaction` 额外核对平台退款单号。申请时可用 `--original-amount` 和 `--refunded-amount` 核对原支付金额和已退金额，两者仅供本地预检。记录不完整时不要把已退金额假定为零。`SUSPEND` 会返回 `suspended` 和退出码 3，请核查原退款中断原因，不自动重发。

```sh
gopay yeepay refund-submit --merchant-no DEMO --order-no PAY_01 --refund-no REF_01 --amount 0.01
gopay yeepay refund-query --merchant-no DEMO --order-no PAY_01 --refund-no REF_01 --amount 0.01
gopay huiju refund-submit --merchant-no DEMO --order-no PAY_02 --refund-no REF_02 --amount 0.01 --version 2.4 --original-amount 1.00 --refunded-amount 0.99
gopay huiju refund-query --merchant-no DEMO --refund-no REF_02 --amount 0.01 --version 2.4
gopay huiju refund-info --merchant-no DEMO --order-no PAY_02 --amount 0.01 --version 2.3
```

退款申请和单笔退款查询的 `--amount` 为申请退款金额。汇聚 `refund-info` 要求原支付金额，成功时只输出 `recordCount`、`remaining` 等汇总信息。明细格式未确认前不推断单笔状态。单笔申请和查询默认 2.4，按原商户协议可选 2.3，2.3 申请必填 `--notify-url`。订单维度明细默认 2.3，商户采用官方无版本示例时明确设置 `--version none`。失败不会自动切换。

汇聚申请可额外核对 `--original-amount` 和 `--refunded-amount`，两项仅用于本地复算，不提交给平台。使用 `--funds-account SETTLED` 或 `ADVANCE` 核对已知资金来源，2.3 通知没有该签名字段，需要使用单笔查询。查询和通知分别保留签名中的 `refundWay`、`fundsAccount` 和 `refundDiscountAmount`，不输出退款入账账户。系统忙、退款单号已存在或状态无法核实时使用原号继续查证。

### 汇聚发货资金查证

```sh
gopay huiju funds-query --merchant-no DEMO --order-no PAY_02 --amount 0.01
```

`--amount` 是原支付金额。已保存流水时用 `--transaction` 比对。查询成功和相关通知验签通过均返回 `outcome=observed`。查看 `funds.state` 的 `frozen` 或 `unfrozen`，以及已签名的 `frozenAmount`、`unfrozenAmount`、`refundedAmount` 和 `fee`。冻结状态不能推导普通支付或退款终态。

### 汇聚人脸核身

申请需要持卡人本人知情和通过平台页面完成认证。实名资料只通过私有文件或标准输入提供，JSON 字段为 `name` 和 `id_no`。不要把真实资料放在命令行、仓库或聊天记录中。以下命令默认离线校验。

```sh
gopay huiju face-apply --merchant-no DEMO --order-no FACE_01 --source browser --return-url https://merchant.invalid/face --request-file ./face-identity.json --launch-file ./face-start.json
gopay huiju face-query --merchant-no DEMO --order-no FACE_01 --request-file ./face-start.json --receipt-file ./face-verified.json
```

`face-apply` 的启动文件包含商户、申请单号、`face_url` 以及平台回传时的 `face_trx_no`。启动链接有效期 5 分钟。若启动文件缺少流水，可省略查询命令的 `--request-file`，仅按原申请号主动查证。已有流水时建议提供文件同时核对。结果中的 `usable` 表示是否可用，不能据此认定付款成功。只有结果可用且显式指定 `--receipt-file`，才会把已核对的身份与流水写入另一个私有文件，输出 `receiptSaved=true`。

`face-notify` 通过 `--request-file` 指定含核身流水的原申请文件，通过 `--notify-file` 指定收到的原始签名 JSON。浏览器回跳链接不能用于验签。申请文件和验证结果文件要分开保存，掌握文件不等于取得业务授权。详细时序见[核身手册](huiju_face.md)。

### 汇聚网关签约与解约

```sh
gopay huiju agreement-gw-sign --merchant-no DEMO --order-no SIGN01 --return-url https://merchant.invalid/return --model POST --request-file ./bank-identity.json --launch-file ./bank-launch.json
gopay huiju agreement-query --merchant-no DEMO --order-no SIGN01 --operation sign --receipt-file ./agreement.json
gopay huiju agreement-unsign --merchant-no DEMO --order-no END01 --request-time "2026-12-01 10:11:12" --request-file ./agreement.json
gopay huiju agreement-query --merchant-no DEMO --order-no END01 --operation unsign
```

网关签约文件使用 `payer_name`、`id_type`、`id_no`、`bank_card_type` 和 `bank_code`。确认提交后，`--launch-file` 只保存 `REDIRECT` 地址或 `POST` 所需的地址与字段。用户完成银行侧操作后，查询 `--operation sign` 或接收 `agreement-notify`。只有成功签约并收到签约号时，`--receipt-file` 才会保存绑定商户、申请号和平台流水的凭据。该文件含支付凭据，限制读取权限并妥善保管。

解约申请使用新的商户订单号。可以使用上述凭据文件，或在私有输入里只提供 `sign_no` 或 `bank_card_no` 之一。解约提交受理后，用解约订单号查询 `--operation unsign`，不能用签约成功代替解约成功。

### 汇聚协议支付、直接支付和签约短信

支付申请与短信确认是两次明确的操作。每次各自生成计划，核实后再使用该动作的确认摘要。验证码、银行卡信息、证件号和签约号只走私有输入。禁止在示例、日志或工单里粘贴真实值。

| 命令 | `--request-file` 数据 | 其他关键输入 |
| --- | --- | --- |
| `agreement-sign-sms` | 姓名、证件、银行卡、预留手机和可选 `sign_way` | 签约订单号、请求时间、短信回执输出路径。可选校验金额，不扣款 |
| `agreement-sms-sign` | 仅 `sms_code` | 原签约订单号、`--sms-file`。可用 `--receipt-file` 保存签约号 |
| `agreement-pay` | 同商户签约凭据，或 `sign_no`、`bank_card_no` 二选一 | 申请无短支付。只能用于已取得对应授权的产品 |
| `agreement-pay-sms` | 同上 | 原支付信息和 `--receipt-file` |
| `direct-pay-sms` | 姓名、证件、银行卡和预留手机 | 支付信息和 `--receipt-file`，只支持签名类型 2 |
| `agreement-sms-pay`、`direct-sms-pay` | 仅 `sms_code` | 原请求时间、订单号、金额和 `--sms-file`。有报备号时必须保持相同 |

卡要素输入为一个 JSON 对象，字段包括 `payer_name`、`id_type`、`id_no`、`bank_card_no` 和 `mobile_no`。信用卡另传 `expire_date`、`cvv`。不要把安全码或验证码持久化，建议使用受控的标准输入。付款申请可以传 `--ip-num` 与 `--ip-mode`，不要把分期数当作网络 IP。

```sh
gopay huiju agreement-sign-sms --merchant-no DEMO --order-no SIGN02 --request-time "2026-12-01 09:00:00" --request-file - --receipt-file ./sign-sms.json
gopay huiju agreement-sms-sign --merchant-no DEMO --order-no SIGN02 --sms-file ./sign-sms.json --request-file - --receipt-file ./signed-card.json
gopay huiju agreement-pay-sms --merchant-no DEMO --order-no FAST01 --request-time "2026-12-01 10:11:12" --amount 1.20 --product-name 图书 --notify-url https://merchant.invalid/pay --request-file ./signed-card.json --receipt-file ./pay-sms.json
gopay huiju agreement-sms-pay --merchant-no DEMO --order-no FAST01 --request-time "2026-12-01 10:11:12" --amount 1.20 --sms-file ./pay-sms.json --request-file -
```

`--sms-file` 是上一步产生的私有回执，包含申请时保存的方法、原时间、请求号、汇聚流水与原始签名应答。Base64 编码不提供保密性。不要修改文件或从不可信来源接受申请记录。接口未回显的请求时间和方法由本地记录提供。离线计划绑定两份文件的内容。真正确认前还会用汇聚公钥复验应答和原交易信息。验证码和上送的明文卡资料不写入回执。短信申请受理、签约成功和扣款提交均不能代替支付查单。

#### 核身后继续申请短信

若支付短信返回 `JS100043`，检查 `faceContinuation`。仅经平台签名验证、明确要求核身且回显原单号的支付短信响应会记录一次继续机会。用户完成核身后，以同一状态目录、同一订单、相同原参数和相同输入字节，附上 `--face-file` 指向 `face-query` 或 `face-notify` 保存的已核验流水文件。重新生成计划并单独确认。不要传入原始跳转文件。

继续申请不释放原始提交记录，只允许占用一个新的后续位置。未返回原单、未知结果、已附核身流水、已经继续过的请求及真正扣款均不适用此流程。SDK 和 CLI 不自动触发下一步，核身资料与用户、交易的关联由接入方确认。

### 汇聚快捷支付和网银

#### 网银签名表单

```sh
gopay huiju netbank-prepay --merchant-no DEMO --order-no BANK01 --request-time "2026-12-01 10:11:12" --amount 1.20 --pay-way-code ICBC_NET_B2C --product-name 图书 --notify-url https://merchant.invalid/notify --page-url https://merchant.invalid/return --launch-file ./netbank-form.json
```

默认只返回计划。核准后沿用完全相同的参数追加 `--issue --confirm <本次计划摘要>`，签发包含 `gatewayUrl` 和 `params` 的私有 JSON。该命令不接受 `--live`，不提交表单，不打开浏览器。`mode=issue`、`outcome=issued`、`sent=false`、`accepted=false` 表示已生成可提交的签名材料。签发前按原订单号登记，禁止因为更换输出文件而重复签发。材料交给受控接入方处理，不写入对话或日志。

#### 网银和快捷查单退款

下单时间必须与原指令一致，使用完整的 `yyyy-MM-dd HH:mm:ss`，不带时区后缀。快捷和网银查单分别核对自己的产品字段。网银查单使用 1.1 报文，签名类型固定为 2。

```sh
gopay huiju fastpay-query --merchant-no DEMO --order-no FAST01 --request-time "2026-12-01 10:11:12" --amount 1.20
gopay huiju fastpay-refund-submit --merchant-no DEMO --order-no FAST01 --request-time "2026-12-01 10:11:12" --original-amount 1.20 --refund-no FR01 --amount 0.10 --notify-url https://merchant.invalid/refund
gopay huiju fastpay-refund-query --merchant-no DEMO --refund-no FR01 --amount 0.10
gopay huiju netbank-query --merchant-no DEMO --order-no BANK01 --request-time "2026-12-01 10:11:12" --amount 1.20 --product NET_B2C
gopay huiju netbank-refund-submit --merchant-no DEMO --order-no BANK01 --request-time "2026-12-01 10:11:12" --original-amount 1.20 --refund-no NR01 --amount 0.10 --notify-url https://merchant.invalid/refund
gopay huiju netbank-refund-query --merchant-no DEMO --refund-no NR01 --amount 0.10
```

退款命令的 `--amount` 只表示本次退款。申请时 `--original-amount` 为原交易金额，两者分别在结果中显示为 `amount` 和 `originalAmount`。可选 `--funds-account SETTLED` 或 `ADVANCE`。查询和通知可用 `--transaction` 指定同一产品的平台流水，退款时应使用退款流水。查证前请阅读[快捷协议说明](huiju_fastpay.md)和[网银说明](huiju_netbank.md)。

## 七、汇付

同步回包按平台协议选择 `--response-sign-mode raw`（默认）或 `--response-sign-mode sorted`，也可在汇付 profile 中设置 `response-sign-mode`。新的提交计划会绑定该选项。异步通知始终按原始正文验签。参见[汇付验签模式](huifu_protocols.md#原始-json-验签)。

默认 `--environment test`，生产环境必须显式指定 `--environment production`。默认 RSA，已开通国密的商户可用 `--sign-type SM2`，相同的密钥路径或环境变量应提供匹配的 SM2 密钥。渠道模式同时提供系统号 `--sys-id` 和独立的交易商户号 `--merchant-no`。

```sh
gopay huifu scanpay-query --sys-id DEMO --product-id PRODUCT --request-date 20261011 --request-no PAY_03 --amount 0.01
gopay huifu scanpay-refund-query --sys-id DEMO --product-id PRODUCT --request-date 20261012 --request-no REF_03 --amount 0.01
```

这两条命令沿用 V3 的 `org_req_seq_id`、`org_hf_seq_id`，不会回退到其他版本的同名近似字段。使用原支付或原退款的请求日期和流水，保留 `trans_amt` 与 `ord_amt` 的区别。按 `trans_stat` 判定结果。

### 汇付取现与银行卡代发

取现使用已绑定的卡序列号，银行卡代发使用本次授权的收款资料。私有文件中不要重复填写命令行已传的商户、金额、流水、日期和到账方式。以下内容全部为合成数据。

示例文件 `encashment.json`

```json
{"token_no":"DEMO_TOKEN","acct_id":"DEMO_ACCT"}
```

示例文件 `surrogate.json`

```json
{"purpose_desc":"货款","bank_account_name":"DEMO_NAME","card_acct_type":"P","bank_card_no":"DEMO_ACCOUNT","certificate_no":"DEMO_ID","certificate_type":"01"}
```

```sh
gopay huifu encashment-submit --sys-id DEMO --product-id PRODUCT --request-date 20261201 --request-no OUT01 --amount 1.20 --into-acct-date-type D0 --request-file ./encashment.json
gopay huifu surrogate-submit --sys-id DEMO --product-id PRODUCT --request-date 20261201 --request-no OUT02 --amount 1.20 --into-acct-date-type T0 --request-file ./surrogate.json
gopay huifu settlement-query --sys-id DEMO --product-id PRODUCT --request-date 20261201 --request-no OUT02 --amount 1.20 --product surrogate --transaction HF02
```

两种提交都需要先查看离线计划，核对 `settlementKind`、`intoAcctDateType`、目标环境、原请求号和金额。取现与代发共用提交登记，同商户不能改用另一种命令重复使用原请求号。日期类型和对公必填条件见[汇付出金手册](huifu_settlement.md)。

代发账号和证件号由 SDK 分别加密。已配置独立 RSA 加密公钥时传 `--encryption-key-file` 或 `GOPAY_HUIFU_RSA_ENCRYPT_PUBLIC_KEY`。RSA 签名默认复用平台公钥，SM2 签名必须另配 RSA 字段加密公钥。该公钥用于银行卡代发，不要与商户签名私钥混用。姓名和用途按协议以原文发送，不记录原始 HTTP 内容。

出金查询与通知按原产品指定 `--product encashment` 或 `--product surrogate`。平台不回显商户时必须核对已有的 `--transaction`。`status`、`channelStatus` 和 `acctStatus` 分别为交易、通道和账务状态。已退汇时返回 `outcome=reversed`，原先的交易成功状态仍可保留。证据不足或账户状态冲突时先查证，不再次发起付款。

### 汇付余额和 DM 取现额度

```sh
gopay huifu balance-query --sys-id DEMO --product-id PRODUCT --request-no B01 --request-date 20261201
gopay huifu dm-amount-query --sys-id DEMO --product-id PRODUCT
```

`balance-query` 需要新的查询流水，可加 `--account-date yyyyMMdd` 指定不晚于请求日的账务日期。每项 `accounts` 返回账户类型、状态与账户指纹，`amount`、`availableAmount`、`frozenAmount` 分别是账户余额、可用和冻结金额，`previous` 开头的字段为上一日对应数值。`controlledAmount` 属于冻结金额。缺少的一组金额保持缺失。

`dm-amount-query` 默认查询基本户，指定账户时可用 `--account-file` 传只含 `acct_id` 的 JSON 文件。`balance.amount` 在此处是剩余 DM 取现额度，不能与余额相加。账户指纹只便于同一环境、商户内识别展示，不作为交易定位凭据。参见[余额及额度协议](huifu_protocols.md#余额查询)。

### 汇付快捷短信、确认与查证

先确认商户已开通对应产品、用户已经绑卡且授权当前操作。选择 `--order-type P` 支付或 `--order-type R` 充值，默认 P。以下示例只供离线校验，设备信息和令牌为合成数据。

示例文件 `quickpay.json`

```json
{
  "user_huifu_id": "DEMO_USER",
  "card_bind_id": "DEMO_CARD",
  "nucc_data": {"goods_short_name": "图书"},
  "terminal_device_data": {"device_type": "4", "device_ip": "192.0.2.1"},
  "risk_check_data": {"ip_addr": "192.0.2.1"}
}
```

```sh
gopay huifu quickpay-sms --sys-id DEMO --product-id PRODUCT --request-date 20261201 --request-no REQ01 --amount 0.01 --notify-url https://merchant.invalid/sms --request-file ./quickpay.json --receipt-file ./quickpay-sms.json
gopay huifu quickpay-confirm --sys-id DEMO --product-id PRODUCT --request-date 20261201 --request-no REQ01 --amount 0.01 --sms-file ./quickpay-sms.json --request-file - --notify-url https://merchant.invalid/pay
gopay huifu quickpay-query --sys-id DEMO --product-id PRODUCT --request-date 20261201 --request-no REQ01 --amount 0.01
gopay huifu quickpay-frontpay --sys-id DEMO --product-id PRODUCT --amount 0.01 --request-file ./quickpay-frontpay.json --launch-file ./quickpay-frontpay-launch.json
gopay huifu withhold-pay --sys-id DEMO --product-id PRODUCT --amount 0.01 --request-file ./withhold-pay.json
```

申请与确认是两次单独授权的操作。第一条命令默认不写文件。确认前先取得已受理且保存成功的短信申请回执，保持同一私有状态目录、商户、产品、环境、日期、流水、订单类型和金额。标准输入仅传一个含 `sms_code` 的 JSON 对象，验证码由用户主动提供，按六位字符串保留前导零。勿将真实验证码写入命令历史、文档或日志。

托管快捷支付页面使用 `quickpay-frontpay`。示例文件 `quickpay-frontpay.json`

```json
{"huifu_id":"DEMO","req_date":"20261201","req_seq_id":"FRONT01","trans_amt":"0.01","order_type":"P","request_type":"P","notify_url":"https://merchant.invalid/pay","extend_pay_data":{"goods_short_name":"图书","biz_tp":"100001","gw_chnnl_tp":"01"},"terminal_device_data":{"device_type":"4","device_ip":"192.0.2.1"},"risk_check_data":{"ip_addr":"192.0.2.1"}}
```

示例设备地址仅用于离线校验。CLI 将三个扩展对象按接口要求写成 JSON 字符串，按[快捷支付业务种类](https://paas.huifu.com/open/doc/api/#/api_ywzlzd)校验分类。实际请求使用真实设备及风控信息。页面地址只从已签名的 `form_url` 读取，写入新的 `--launch-file`。页面跳转或同步受理不能证明支付成功，保存原日期和流水后使用快捷查单继续核实。

`withhold-pay` 是已绑卡后的代扣支付接口。它使用用户号、绑卡号、金额和风控对象，和 `withhold-bind` 的绑卡申请分开。代扣受理后继续使用原请求号查证，不能把代扣绑卡结果或同步响应当成扣款成功。

示例文件 `withhold-pay.json`

```json
{"huifu_id":"DEMO","req_date":"20261201","req_seq_id":"WITHHOLD_PAY01","user_huifu_id":"DEMO_USER","card_bind_id":"DEMO_TOKEN","trans_amt":"0.01","goods_desc":"图书","withhold_type":"D0","notify_url":"https://shop.invalid/pay","extend_pay_data":{"goods_desc":"图书"},"risk_check_data":{"ip_addr":"192.0.2.1"},"terminal_device_data":{"device_type":"4","device_ip":"192.0.2.1"}}
```

离线计划核对输入。实际扣款前复验原始平台签名、金额、用户号、绑卡标识和原申请登记，核对回执文件字节，禁止修改或重新排版。回执包含用户号、绑卡标识和原始签名响应，Base64 不提供保密性。确认接口沿用原日期与请求号，只发验证码和所需字段。受理后通过 `quickpay-query` 查证，已知平台支付流水时加 `--transaction`。短信通知只报告 `observed` 或 `failed`。详细协议见[汇付快捷支付](huifu_quickpay.md)。

### 汇付线上退款

以下命令针对线上支付原单，不适用于扫码退款。提交和查询默认只生成离线计划，通知命令直接在本地验签。用 `--amount` 表示本次退款金额，用 `--original-amount` 表示原支付金额。两者均为元。接口不会读取商户自身的累计退款账本，提交前须核对已退和在途金额。

```shell
gopay huifu online-refund-submit --sys-id DEMO --product-id PRODUCT --request-no REF01 --request-date 20261201 --amount 0.01 --order-no ORDER01 --payment-date 20261130 --original-amount 1.00 --request-file ./device.json
gopay huifu online-refund-query --sys-id DEMO --product-id PRODUCT --request-no REF01 --request-date 20261201 --amount 0.01
gopay huifu online-refund-notify --sys-id DEMO --product-id PRODUCT --request-no REF01 --request-date 20261201 --amount 0.01 --order-no ORDER01 --payment-date 20261130 --original-amount 1.00 --request-file ./notification.json
```

线上申请要提供真实设备和风控信息，不能填网关、代理或服务器的 IP。以下数据仅供离线演示。

示例文件 `device.json`

```json
{"terminal_device_data":{"device_type":"4","device_ip":"192.0.2.1"},"risk_check_data":{"ip_addr":"192.0.2.1"}}
```

`--payment-transaction` 用于核对原支付平台流水，`--transaction` 用于核对本次退款的汇付流水。异步通知支持 JSON 和 `--format form` 原表单验签，只需平台公钥。网络中断或应答不完整时按原退款记录查证。详见[线上退款](huifu_online_refund.md)。

### 汇付绑卡、代扣绑卡与银行列表

绑卡命令的卡号、证件号、手机号、验证码和用户号都从私有 JSON 文件或标准输入读取。它们不会进入命令摘要以外的标准输出，也不会写入错误信息。每个命令使用固定的汇付接口路径，不能通过参数替换为其他网关路径。

| 命令 | 产品 | 结果边界 |
| --- | --- | --- |
| `card-bind` | V3 快捷绑卡申请 | 只表示申请已受理，后续使用 `card-confirm` |
| `card-confirm` | V3 快捷绑卡确认 | 验证码必须由持卡人本人提供，确认后仍按原请求查询 |
| `card-query` | 用户快捷绑卡查询 | `observed` 只表示已验签的绑定观察结果 |
| `card-unbind` | 快捷解绑 | 只表示解绑请求已受理 |
| `withhold-bind` | V2 代扣绑卡申请 | 只表示代扣绑卡申请已受理 |
| `withhold-page` | V2 代扣绑卡页面 | 页面材料保存到新的 `--launch-file`，页面跳转不是绑定成功证据 |
| `withhold-query` | V2 代扣绑卡查询 | 按原订单日期和订单号查证绑定状态 |
| `bind-cardinfo-query` | 一键绑卡信息查询 | 只保存平台签名内的查询结果，不把银行卡资料打印到终端 |
| `bank-query` | 快捷绑卡银行列表 | 返回已验签的银行列表观察结果 |

示例使用合成资料。真实调用要把输入文件放在权限受控的私有目录，先运行离线计划，再按命令类型追加 `--live --confirm <本次摘要>`。页面命令还必须指定一个不存在的新 `--launch-file`。

```sh
gopay huifu card-bind --sys-id DEMO --product-id PRODUCT --merchant-no DEMO --request-file ./card-bind.json
gopay huifu card-confirm --sys-id DEMO --product-id PRODUCT --merchant-no DEMO --request-file ./card-confirm.json
gopay huifu card-query --sys-id DEMO --product-id PRODUCT --merchant-no DEMO --request-file ./card-query.json
gopay huifu card-unbind --sys-id DEMO --product-id PRODUCT --merchant-no DEMO --request-file ./card-unbind.json
gopay huifu withhold-bind --sys-id DEMO --product-id PRODUCT --merchant-no DEMO --request-file ./withhold-bind.json
gopay huifu withhold-page --sys-id DEMO --product-id PRODUCT --merchant-no DEMO --request-file ./withhold-page.json --launch-file ./withhold-page.json.out
gopay huifu withhold-query --sys-id DEMO --product-id PRODUCT --merchant-no DEMO --request-file ./withhold-query.json
gopay huifu bind-cardinfo-query --sys-id DEMO --product-id PRODUCT --merchant-no DEMO --request-file ./bind-cardinfo-query.json
gopay huifu bank-query --sys-id DEMO --product-id PRODUCT --merchant-no DEMO --request-file ./bank-query.json
```

示例文件 `card-bind.json`

```json
{"huifu_id":"DEMO","req_date":"20261201","req_seq_id":"BIND01","out_cust_id":"DEMO_USER","card_no":"DEMO_CARD","card_name":"DEMO_NAME","cert_no":"DEMO_ID","cert_validity_type":"1","cert_begin_date":"20200101","mobile_no":"13800000000"}
```

示例文件 `card-confirm.json`

```json
{"huifu_id":"DEMO","req_date":"20261201","req_seq_id":"CONFIRM01","org_req_seq_id":"BIND01","org_req_date":"20261201","verify_code":"000000"}
```

示例文件 `card-query.json`

```json
{"huifu_id":"DEMO","req_date":"20261201","req_seq_id":"QUERY01","out_cust_id":"DEMO_USER"}
```

示例文件 `card-unbind.json`

```json
{"huifu_id":"DEMO","req_date":"20261201","req_seq_id":"UNBIND01","out_cust_id":"DEMO_USER","token_no":"DEMO_TOKEN"}
```

示例文件 `withhold-bind.json`

```json
{"huifu_id":"DEMO","req_date":"20261201","req_seq_id":"WITHHOLD01","return_url":"https://shop.invalid/return","out_cust_id":"DEMO_USER","order_id":"ORDER01","order_date":"20261201","card_id":"DEMO_CARD","card_name":"DEMO_NAME","cert_type":"01","cert_id":"DEMO_ID","card_mp":"13800000000","cert_validity_type":"1","cert_begin_date":"20200101","dc_type":"D"}
```

示例文件 `withhold-page.json`

```json
{"huifu_id":"DEMO","req_date":"20261201","req_seq_id":"PAGE01","order_id":"ORDER01","order_date":"20261201"}
```

示例文件 `withhold-query.json`

```json
{"huifu_id":"DEMO","req_date":"20261201","req_seq_id":"WQUERY01","out_cust_id":"DEMO_USER","order_id":"ORDER01","order_date":"20261201"}
```

示例文件 `bind-cardinfo-query.json`

```json
{"huifu_id":"DEMO","req_date":"20261201","req_seq_id":"INFO01","product_id":"PRODUCT","card_name":"DEMO_NAME","cert_type":"01","cert_no":"DEMO_ID","card_mobile":"13800000000","notify_url":"https://shop.invalid/card"}
```

示例文件 `bank-query.json`

```json
{"huifu_id":"DEMO","req_date":"20261201","req_seq_id":"BANK01","biz_type":"QUICK_PAY","dc_type":"D"}
```

`card-confirm` 和 `withhold-page` 不能用一次性拼接命令自动完成用户授权。请求超时或返回不完整时保留原请求号，先查 `card-query` 或 `withhold-query`，不要更换请求号重发。

### V4 聚合支付与 V2 关单

新版命令使用固定路径，不接收 `--path` 或 `--operation`。下单、退款和关单即使使用测试环境也要先离线生成计划，再单独确认。CLI 要求显式传入 `req_date`，以便未知结果时按同一日期和流水查证。渠道商将 `--sys-id` 设为系统号，另传 `--merchant-no`，并保证 JSON 的 `huifu_id` 与该商户一致。

| 命令 | 输入 | 结果说明 |
| --- | --- | --- |
| `v4-create` | 订单 JSON，支持 `--launch-file` | 已受理后，调起参数只写入指定的新文件 |
| `v4-query` | 支付日期、请求号、金额，可选 `--transaction` | 签名内的支付流水和 `trans_amt` |
| `v4-refund` | 退款 JSON | 提交申请，保存退款请求号和日期 |
| `v4-refund-query` | 退款日期、退款请求号、申请金额，可选 `--transaction` | 校验 `ord_amt`。若回包缺少退款日期，必须提供可匹配的 `--transaction` 退款全局流水 |
| `v2-close` | 关单 JSON | 只表示关单申请受理 |
| `v2-close-query` | 新查询号及原支付定位键的 JSON | 关单状态成功时返回 `closed`，原交易状态单独核对 |

以下是四份不同的输入文件，示例数据仅用于离线校验。

示例文件 `pay.json`

```json
{"req_date":"20261011","req_seq_id":"PAY_04","huifu_id":"DEMO","trade_type":"A_NATIVE","goods_desc":"测试商品","trans_amt":"0.10"}
```

示例文件 `refund.json`

```json
{"req_date":"20261012","req_seq_id":"REF_04","huifu_id":"DEMO","org_req_date":"20261011","org_req_seq_id":"PAY_04","ord_amt":"0.01"}
```

示例文件 `close.json`

```json
{"req_date":"20261012","req_seq_id":"CLOSE_05","huifu_id":"DEMO","org_req_date":"20261011","org_req_seq_id":"PAY_05"}
```

示例文件 `close-query.json`

```json
{"req_date":"20261012","req_seq_id":"QUERY_05","huifu_id":"DEMO","org_req_date":"20261011","org_req_seq_id":"PAY_05"}
```

```sh
gopay huifu v4-create --sys-id DEMO --product-id PRODUCT --request-file ./pay.json
gopay huifu v4-query --sys-id DEMO --product-id PRODUCT --request-date 20261011 --request-no PAY_04 --amount 0.10
gopay huifu v4-refund --sys-id DEMO --product-id PRODUCT --request-file ./refund.json
gopay huifu v4-refund-query --sys-id DEMO --product-id PRODUCT --request-date 20261012 --request-no REF_04 --amount 0.01
gopay huifu v2-close --sys-id DEMO --product-id PRODUCT --request-file ./close.json
gopay huifu v2-close-query --sys-id DEMO --product-id PRODUCT --request-file ./close-query.json
```

`--request-file -` 从标准输入读取一份 JSON。使用需要用户授权的支付方式时，按[汇付协议矩阵](huifu_protocols.md#下单渠道字段)填写 `method_expand`，避免在命令参数中传付款码或用户标识。

### 通用入口

通用入口仅允许 GoPay 明确列出的路径。传入扁平业务 JSON，不带 `data`、`extend_infos`、签名、凭据或网关地址。示例查询文件与离线命令如下。

示例文件 `query.json`

```json
{"huifu_id":"DEMO","org_req_date":"20261011","org_req_seq_id":"PAY_03"}
```

```sh
gopay huifu request --operation query --path /v3/trade/payment/scanpay/query --sys-id DEMO --product-id PRODUCT --amount 0.01 --request-file ./query.json
```

| `--operation` | SDK 接口常量 | 业务输入 |
| --- | --- | --- |
| `query` | `ScanpayQueryPath`、`ScanpayRefundQueryPath`、`OnlinePaymentQueryPath` | 原日期、原请求号和可选原流水。网银另需 `pay_type` |
| `query` | `QuickbuckleQueryPath` | 请求日期、流水号、`out_cust_id`。仅查询绑卡信息，不返回卡资料 |
| `submit` | `JSPayPath`、`QuickpayFrontpayPath` | 本次日期和请求号，加所选产品的支付参数 |
| `submit` | `QuickpayPayPath` | 原日期、请求流水、商户及短信码。另需 `--amount`、`--sms-file` 和原操作状态目录，与 `quickpay-confirm` 共用防重登记 |
| `refund` | `ScanpayRefundPath` | 本次日期、退款号、`ord_amt`、原支付日期和原流水 |
| `close` | `ScanpayClosePath` | 本次日期、请求号、原支付日期和原流水 |

路径取值以 [SDK 常量](../huifu/models.go) 和 [CLI 字段表](../internal/gopaycli/huifu.go) 为准。客户端不接受任意 URL 或自定义请求头。回包缺少可核对的凭证时保留为未知。签名、商户开通条件和联调地址详见[汇付支付](huifu.md)。

## 八、离线验签

通知命令不支持 `--live`。提供收到的原始字节和从可信记录取得的预期值。不要先重排 JSON、解码表单、补金额或拼接 URL 参数。

| 命令 | `--request-file` 与原始资料 | 本地核对 |
| --- | --- | --- |
| `huiju legacy-payout-notify` | 旧代付原收款资料，另用 `--notify-file` 指定 104 号通知的原始 JSON | 商户、报备号、订单、平台流水、收款人和金额。验签命令不自动发送接收应答 |
| `huifu settlement-notify` | JSON 或 `--format form`，只需汇付平台公钥 | 原产品、商户、日期、流水、金额、消息类型和退汇状态。平台未返回商户时必须有匹配的原平台出金号 |
| `huifu quickpay-sms-notify`、`quickpay-notify` | 原始签名 JSON 或 `--format form`，另用 `--sms-file` 传原申请回执 | 平台公钥、商户、日期、流水、订单类型、金额。`--transaction` 按命令分别使用短信或支付流水 |
| `shouxinyi withdraw-notify` | 原始提现通知 JSON 和单独的 `encryptKey` 头值 | 原请求号、提现金额、可选的 `--transaction`、`--received-fen` 和 `--account-file`，只接受 `SUCCESS` 或 `FAIL` 终态 |
| `shouxinyi transfer-return-notify`、`withdraw-return-notify` | 各自退票地址接收的原始正文和独立的 `encryptKey` | 必填 `--request-id`、`--transaction` 和 `--amount-fen`。平台单号分别为原代付 `serialNumber` 和原提现 `orderId`。`status=SUCCESS` 在这里表示退票，输出 `outcome=reversed`、`isReversed=true` 并以 3 退出 |
| `yeepay recharge-notify` | 原始 YOP 充值表单 | 原充值号、充值金额、`--pay-type`、`--account-type` 及可选平台单号 |
| `yeepay order-notify`、`refund-notify`、`payout-notify` | 原始 YOP 表单 | 原商户及父商户，支付号、退款号或付款请求号，元金额 |
| `huiju aggregate-notify`、`refund-notify` | 原始表单、查询串或 JSON | 原订单、金额、产品或退款号及协议版本 |
| `huiju agreement-notify` | 原始 JSON 加原商户签约号和 `--transaction` | 核对原始网关申请流水，成功后可用 `--receipt-file` 私密保存签约号 |
| `huiju unfreeze-notify` | 资金解冻通知原文 | 原单号、支付金额及必填的 `--transaction` 平台支付流水 |
| `huiju platform-refund-notify` | 平台退款通知原文 | `--order-no`、`--refund-no`、`--original-amount` 和本次退款 `--amount` |
| `huiju face-notify` | 原申请文件与 `--notify-file` 后台通知 | 原商户、申请单号、核身流水、认证状态与使用状态 |
| `huiju fastpay-notify`、`netbank-notify` | 原始签名 JSON | 原单和金额。快捷支付另核对可选 `--trade-merchant-no`，网银要求 `--product NET_B2C` 或 `NET_B2B` |
| `huiju fastpay-refund-notify`、`netbank-refund-notify` | 原始签名 JSON | 退款号、金额、终态和可选的退款流水、资金账户 |
| `huiju batch-remit-notify` | 原批次 JSON 数组，另用 `--notify-file` 传通知 | 原批次号、明细、收款人、金额、手续费与终态。两个输入不能同时占用 stdin |
| `huiju remit-notify` | 原付款资料，另用 `--notify-file` 传原始通知 | 原收款人和金额。两个输入不能同时占用 stdin |
| `huifu payment-notify` | 含 `sign` 和 `resp_data` 的原始 JSON，表单使用 `--format form` | 只读取平台公钥。核对商户、`--request-date`、`--request-no`、`--amount`、状态与可选 `--transaction` |
| `shouxinyi payment-notify`、`transfer-notify`、`refund-notify` | 原始 JSON，加单独的 `encryptKey` 头值 | 按回调路由和已保存的请求号、币种、分金额及可选平台流水核对。退款和代付的通知结构可能相同 |

只做验证，不回放通知或修改业务数据。详细参数请执行 `gopay help <渠道> <命令>`。开发回归使用 `go test -mod=readonly -count=1 ./cmd/gopay ./internal/gopaycli`，完整验证执行 `go run -mod=readonly ./internal/paycheck ci`。
