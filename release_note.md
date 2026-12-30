## 版本号：v1.5.136

* 修改记录：
    * 汇付增加独立的 `WithholdPay` 代扣支付入口和 CLI 命令，与代扣绑卡申请分离并核对已绑定用户、卡令牌、金额和风控 JSON。
    * 补齐四家支付机构在本阶段已核对的产品能力，并继续保持 GoPay SDK、网络边界、签验和业务状态机分离。
    * 汇付增加快捷绑卡与代扣绑卡的 V2/V3 细粒度入口，包括一键绑卡信息查询、绑卡银行列表、页面请求、申请、确认、查询和解绑。绑卡信息查询允许协议要求的请求体 `product_id`，仍禁止把外层 envelope 字段注入其他接口。
    * 汇付命令行增加固定的 `quickpay-frontpay` 托管快捷支付页面命令，金额、原请求和调起文件均纳入离线计划，页面材料不被当成支付成功证据。
    * 汇付命令行增加固定路径的 `card-bind`、`card-confirm`、`card-query`、`card-unbind`、`withhold-bind`、`withhold-page`、`withhold-query`、`bind-cardinfo-query` 和 `bank-query`。请求资料只从受控 JSON 输入读取，页面材料独占保存，写操作仍需要离线计划和本次摘要确认。
    * 易宝聚合下单增加微信、支付宝、银联、数字人民币、京东白条、华为、抖音等渠道条件、用户标识、终端字段、分期字段和实时分账金额预检。
    * 易宝命令行增加 YJZF 首次用卡、绑卡支付、发送短信和确认支付四个固定命令，按 `recordId` 绑定后续步骤并保留受理与支付终态边界。
    * 汇聚增加聚合产品条件、开票整数分复算、旧代付原收款人核对、退款原单证据、支付宝 H5 表单及分步签验边界。
    * 汇付增加快捷短信和交易确认、账户余额、DM 额度、取现、银行卡代发、出金查询与退汇状态核对，并保持同步验签模式显式选择。
    * 首信易增加证书输入边界、提现、退票和实时余额、日终余额、可代付余额的独立模型与回归测试。
    * 文档和 Mermaid 图同步到当前版本，命令行帮助示例、协议矩阵与本地门禁保持一致。

## 版本号：v1.5.135

* 修改记录：
    * [GoPay 命令行](doc/cli.md) 增加 `help --all`、分渠道参数与合成示例。四家渠道共 104 条命令，支持离线计划、原请求登记、原单查询与独立通知验证。旧版确认摘要需要重新生成，已发送的原单不要重发。
    * 易宝增加 YOP JSON 签名、[商户充值](doc/yeepay_recharge.md)、资金账户与记账簿查询。按官方字段表核对三种关单、退款额度与独立平台流水。
    * 汇聚增加批量付款分步签验和收款人核对，独立处理旧版关单、发货资金、账户余额、网银、快捷签约、支付、退款及人脸核身。单笔与批内明细共用原订单防重记录。
    * 汇付按产品区分 V4 聚合交易、V2 关单、[卡基快捷](doc/huifu_quickpay.md)、[取现与银行卡代发](doc/huifu_settlement.md)、账户和 DM 剩余额度。支持商户与系统号分离、同步验签顺序配置、独立公钥验签。通用命令的快捷扣款也需核对原短信回执和金额。
    * 首信易增加统一收单、取消、退款、商户提现和三类余额查询。单独核验代付与提现退票，防止将退票成功计为正常到账。
    * [接入测试](doc/provider_testing.md) 增加四家公开查单接口的统一场景、签名后字段变化、命令行跨进程防重及文档示例回放。门禁对照测试源码检查漏跑和跳过，自动发现模糊测试目标。

## 版本号：v1.5.134

* 修改记录：
    * 调整 [GoPay 命令行](doc/cli.md) 参数。收款资料改用私有 JSON 文件或标准输入。离线校验输出 `validated`，联网提交使用本次计划摘要替代固定确认词，原请求号在本地独占登记。
    * 增加易宝收银台、聚合支付、原单查询与退款，汇聚关单、退款与明细，汇付扫码查单与退款查询，以及四家渠道的本地通知验证。支付链接和调起参数可单独保存。
    * 易宝区分同步调起与查单字段。增加 `QueryPayoutDetail`，核对原付款金额并保留到账、扣账及银行冲退。
    * 首信易增加 `BuildRequest`、`VerifyResponse`、`QueryTransferDetail` 和 `ValidateTransfer`，签名保留大整数，拒绝非法金额、跨类型通知和错误身份。
    * 命令行入口和实现均纳入普通测试与竞态测试，网络操作使用合成报文验证。

## 版本号：v1.5.133

* 修改记录：
    * 新增 `cmd/gopay` 命令行工具，支持易宝企业付款、汇聚聚合支付和委托付款、汇付指定接口、首信易单笔代付。
    * 支持离线校验、JSON 输出、按原单查询和显式确认后提交。汇付请求按 GoPay 接口路径核对操作类型。
    * 增加 `yeepay.ValidatePayoutParams`、`huiju.ValidateAggregatePrepay`、`huiju.ValidateRemit`，离线复用 SDK 参数校验。

## 版本号：v1.5.132

* 修改记录：
    * 新增易宝、汇聚、汇付和首信易协议矩阵，整理离线 PDF、官网入口、字段边界和 Mermaid 流程。
    * 汇聚增加 V2 批量委托付款汇总/逐笔终态校验，退款信息查询绑定商户号，并保留快捷、人脸、关单和委托付款版本边界。
    * 易宝绑定收银台、聚合预支付、企业付款和退款申请的商户、原单/请求号与金额回显，增加企业付款 context 查单，并处理 requestId 随机数失败。
    * 汇付收紧网关路径、产品身份、签名类型和身份字段类型，递归拒绝回调 `resp_data` 重复字段，并修复未初始化响应解析 panic。
    * 首信易绑定成功回包的商户、服务商和请求号，拒绝不安全请求路径/HTTP header 身份，增加代付 context 入口并脱敏 HTTP 错误。
    * 根包加入普通测试和竞态门禁，公共 JSON/form、易宝 envelope、汇聚退款数组、汇付响应和首信易 AES 解密增加 fuzz seed。
    * `internal/paycheck ci` 作为本地、GitHub Actions 和办公室内网的共同入口。75 打包机已用 Go 1.25.11 与 Go 1.26.10 完成禁网构建、普通测试和竞态测试。
    * 支付三层架构、接入验收清单、fuzz 目标和长期文件规划同步写入 `doc/provider_plan.md`。

## 版本号：v1.5.131

* 修改记录：
    * 汇付和首信易客户端注入 HTTP 策略时统一禁止重定向，回调和响应外层 JSON 拒绝重复字段。
    * 易宝新增按原单金额、支付金额、实际退款金额和平台退款请求号核对的结构化查询入口。
    * 易宝收银台、聚合、直连和 YJZF 的调起凭证分别核验，不跨产品复用成功码。
    * 增加汇付、首信易、易宝和汇聚协议矩阵 Markdown，包含 Mermaid 流程和 PDF 资料边界。
    * `github.com/sirupsen/logrus` 升级到 `v1.10.2`，保持 Go `1.25.0` 最低版本。`x/crypto` 保留 `v0.53.0`，因为更新版本要求 Go 1.26，当前内网 Go 1.25 验证矩阵继续保留。

## 版本号：v1.5.130

* 修改记录：
    * 汇聚退款协议增加 2.3 / 2.4 显式入口，单笔查询和异步通知按版本使用独立签名字段。
    * 新增汇聚原支付单维度退款明细查询，验签后保留退款列表原文并使用有界 JSON 数组解析。
    * 新增汇聚 V2.0 批量委托付款提交与批次查询，批量明细的收款账户和收款人使用会话密钥加密。
    * 易宝对齐 YOP 官方参数规范化，补充收银台调起凭证、原单金额、退款请求号、实付金额和退款金额的独立核对。
    * 易宝银行卡 BIN 响应增加重复字段和响应体上限检查。
    * 本地 provider 门禁继续覆盖随机顺序测试、竞态测试和每个 Provider 的实际测试数量。

## 版本号：v1.5.129

* 修改记录：
    * 修复汇聚旧 `.action` 兼容入口的协议边界。
        * `UniPayApi` 恢复旧协议固定字段顺序签名，不复用 `tradeRt` 的排序规则。
        * `Refund`、`QueryOrder` 和 `QueryRefund` 分别使用各自的响应签名字段顺序。
        * 旧接口在返回金融结果前强制验证响应 HMAC，并核对原订单号、退款订单号和金额。
        * `OnlinePay` 继续返回网关启动页面，不把页面返回误报为支付成功证据。
    * 增加旧协议签名、错配响应、金额和响应验签负例测试。

## 版本号：v1.5.128

* 修改记录：
    * 修复首信易代付便捷入口在 nil client 下可能访问配置字段导致 panic 的问题，改为返回明确初始化错误。
    * 增加 nil client 回归测试。

## 版本号：v1.5.127

* 修改记录：
    * 新增首信易支付 SDK。
        * `shouxinyi.NewClient()`，初始化商户号、服务商号、RSA 密钥、官方地址和可注入 HTTP 策略。
        * `client.ExecuteRequest()` / `ExecuteRequestContext()`，覆盖首信易加密请求、响应解密、响应验签和业务错误分类。
        * `client.SingleTransfer()` / `SingleTransferQuery()`，覆盖单笔代付提交和查单。
        * `client.VerifyCallback()` / `VerifyTransferCallback()`，统一处理 `encryptKey` 信封、AES 解密、hmac 验签和商户身份绑定。
        * 保留 `PayOrder`、`QueryOrder`、`RefundOrder`、`SplitOrder` 等协议模型，用于统一收单、查单、退款和分账扩展。
    * 安全与回归：
        * 响应体大小限制、HTTP 错误脱敏、非法 AES 填充拒绝和错误业务响应不误报成功。
        * 回调按协议签名原文验签，支付通知和代付通知使用不同结构，商户号和 requestId 均校验。
        * 单笔代付不会改写调用方传入的请求对象。
        * context 取消、响应签名缺失/错误、敏感响应错误和加密回调 fixture 均有离线测试。

## 版本号：v1.5.126

* 修改记录：
    * 新增汇付支付 SDK，底层使用官方 `bspay-go-sdk v1.0.36` 的签名算法和请求模型。
        * `huifu.NewClient()`，初始化生产/联调环境、商户身份、RSA/SM2 密钥和可注入 HTTP 策略。
        * `client.Execute()`，提供统一的细粒度 Huifu JSON envelope 调用入口。
        * `client.JSPay()` / `ScanpayQuery()` / `ScanpayRefund()` / `ScanpayRefundQuery()` / `ScanpayClose()`，覆盖聚合支付、查单、退款与关单。
        * `client.QuickpayFrontpay()` / `QuickpaySmsSend()` / `QuickpayPay()`，覆盖快捷托管页和卡基快捷支付。
        * `client.OnekeyCardbind()` / `WithholdApply()` / `QuickbuckleUnbind()` / `QuickbuckleQuery()`，覆盖绑卡和协议关系维护。
        * `client.IndividualBasicData()` / `OnlinePaymentQuery()`，保留商户与网银快捷产品的细粒度入口。
        * `client.VerifyDataSignature()` / `VerifyCallback()`，按回调 `resp_data` 原文验签并绑定当前商户。
    * 安全与回归：
        * RSA 模式在 GoPay 内完成 SHA256-RSA 签名与验签，避免官方 SDK 默认日志和全局 HTTP client 副作用；SM2 模式继续复用官方算法实现。
        * 响应严格限制大小、检查 `data`、验签原始 JSON、核对 `sys_id`，错误信息不携带响应正文。
        * 离线 fixture 覆盖请求签名、响应验签、篡改拒绝、context 取消、金额数字字面量保留和异步回调商户绑定。

## 版本号：v1.5.125

* 修改记录：
    * 新增汇聚支付 SDK。
        * `huiju.NewClient()`，初始化聚合支付商户、密钥和网络策略。
        * `client.AggregatePrepay()` / `client.AggregateQuery()`，接入当前 `tradeRt` 聚合下单与查单，并在返回业务数据前强制验证 HMAC、商户号、订单号、币种和金额。
        * 保留 `client.UniPayApi()`、`client.QueryOrder()` 等旧协议入口，支持存量商户平滑迁移。
        * `client.AggregateRefund()` / `AggregateRefundQuery()` / `AggregateClose()`，提供退款、退款查询和未付款关单的独立调用入口。
        * `huiju.NewFastpayClient()`，支持快捷直接、快捷协议、网银、人脸核身和异步通知的 RSA/AES 信封协议。
        * `client.SinglePay()` / `SinglePayQuery()` / `BatchPay()` / `BatchPayQuery()` / `AccountBalanceQuery()` / `AdvanceQuery()`，提供代付与资金查询能力。
        * `VerifyPayResultSign()`、`ParseJoinNotifyResult()`、`FastpayClient.VerifyNotify()`，覆盖旧聚合通知和快捷支付通知验签。
    * 安全与回归：
        * 快捷支付响应按收到的原始 JSON 字段值重建签名串，拒绝缺签、错签和商户号不匹配。
        * 敏感字段使用 AES-128-ECB/PKCS7，AES 密钥使用平台 RSA 公钥加密，密钥生成使用 crypto/rand。
        * 查询、退款、关单和云闪付控件流程均校验原商户、原订单、产品、金额及响应 HMAC。
        * context 取消、响应体上限、HTTP 重定向限制、响应原文脱敏和类型漂移均有离线 fixture 测试。

## 版本号：v1.5.124

* 修改记录：
    * 新增易宝支付 SDK（YOP）。
        * `yeepay.NewClient()`，初始化应用、收款商户和 RSA 私钥配置。
        * `client.SetHttpClient()` / `client.WithHttpClient()`，按实例注入 HTTP 传输策略，单次请求不会改写共享客户端。
        * `client.PostForm()` / `client.GetQuery()`，发送 YOP 产品请求并统一解析 `result` 业务码。
        * `client.QueryOrderVerified()` / `client.QueryPayoutVerifiedContext()`，强制要求平台对查单响应签名，拒绝缺少或无效签名的财务证据。
        * `client.DecryptNotify()`，解密并验签支付或退款异步通知数字信封。
        * `client.CreatePayout()` / `client.QueryPayout()`，企业付款受理与原请求号查单。
        * `client.AccountPreparation()` / `client.CreateIndividualPayout()` / `client.CreateDFDFPayout()` / `client.QueryDFDFPayout()`，提供已存在产品的细粒度通道调用。
        * `client.QueryCardBIN()`，查询银行卡 BIN，不创建交易且不返回完整卡号。
        * `yeepay.FetchCashierQRCodeURL()`，将收银台链接换取主扫二维码，失败时由业务层保留收银台降级路径。
    * 安全与回归：
        * 业务失败保留原始 `result` 证据，同时以 `BusinessError` 返回业务码和消息。
        * 企业付款只报告接口受理，不把受理结果误报为到账成功。
        * context 取消、HTTP 策略隔离、响应业务码、查单强制验签、银行卡号错误脱敏和收银台降级路径均有离线 fixture 测试。

## 版本号：v1.5.123

* 修改记录：
    * 新增 招商银行聚合支付 SDK（cmbpay）。
        * 基础设施：
            * `cmbpay.NewClient()`，初始化招行聚合支付客户端。
            * `client.SetLogger()`，替换日志实现；`Config.DebugSwitch` 置为 `gopay.DebugOn` 时打印请求与响应报文。
            * 签名 / 验签 / 加解密：SM2withSM3 请求加签与响应/通知验签、SM4-ECB 敏感字段加密、SM2 数字信封（`encryptKey`）、报文头 `apisign`（MD5）。
            * 国密算法改由 `github.com/go-pay/crypto` 的 `sm2` / `sm3` / `sm4` 提供（仅依赖 Go 标准库），不再引入 `github.com/tjfoc/gmsm`。
        * 支付与订单：
            * `client.QrCodeApply()` / `OrderQrCodeApply()`，收款码申请、订单二维码申请。
            * `client.OrderQuery()`，支付结果查询；`client.Close()`，关闭订单。
            * `client.Pay()` / `PayEncrypted()`，付款码收款；`client.Cancel()`，付款码支付撤销。
            * `client.Refund()` / `RefundQuery()`，退款申请与退款结果查询。
            * `client.OnlinePay()` / `MiniAppOrder()` / `ServPay()` / `ZfbNative()` / `CloudPay()` 等各渠道下单接口。
            * `client.Execute()` / `ExecuteEncrypted()`，通用调用入口，覆盖数字人民币、微信支付分、支付宝 APP/WAP 等未封装接口。
        * 对账：
            * `client.BillRecord()`，对账文件下载地址获取（需配置 `Config.BillCheckHost` 或传入专用主机地址）。
        * 回调通知：
            * `client.ParseNotify()` / `ParseNotifyValues()` / `ParseNotifyBytes()`，异步通知验签并结构化。
            * `client.NotifySuccessBody()` / `NotifyFailBody()`，生成商户应答报文（加签失败时返回 error）。
            * `(n *NotifyData).IsPaySuccess()`，判断是否支付成功（仅 `tradeState=S` 为 true）。
    * 修复 底层加解密的 panic 隐患（依赖 `github.com/go-pay/crypto` 升级至 v0.0.3）。
        * AES-GCM 的 nonce 长度非法时返回 error，不再 panic。微信 V3 回调报文中的
          `resource.nonce` 来自外部输入，此前长度不为 12 字节会打挂商户进程。
        * AES / DES 的 CBC、ECB 解密在密文长度非分组整数倍、iv 短于一个分组时返回 error，
          不再 panic。
        * PKCS5 / PKCS7 去填充对空数据、非法填充数不再越界 panic，原样返回。

## 版本号：v1.5.122

* 修改记录：
    * 新增 抖音支付 SDK。
        * 基础设施：
            * `douyin.NewClient()`，初始化抖音支付客户端。
            * `client.SetPlatformCert()`，注册抖音支付平台证书（支持多证书）。
            * `client.PlatformCertMap()`，获取已注册平台证书 map，用于回调验签。
            * `client.NewestPlatformSerialNo()`，获取最新平台证书序列号。
            * `client.SetHttpClient()` / `SetLogger()` / `SetProxyHost()` / `SetBodySize()`，通用配置项。
            * 签名 / 验签 / 加解密：SHA256-RSA 请求签名与响应验签、RSA-PKCS1v15 敏感字段加解密、AEAD-AES-256-GCM 回调解密。
        * 基础支付（下单）：
            * `client.AppOrder()`，App 支付下单。
            * `client.JsapiOrder()`，JSAPI / 小程序支付下单。
            * `client.H5Order()`，H5 支付下单（直接返回 `h5_url`）。
            * `client.NativeOrder()`，Native 支付下单（直接返回 `code_url`）。
        * 基础支付（调起签名）：
            * `client.PaySignOfApp()`，生成 App 端调起支付参数。
            * `client.PaySignOfJSAPI()`,生成 JSAPI 前端调起支付参数。
        * 订单与退款：
            * `client.OrderQueryByTransactionId()`，通过抖音支付订单号查询订单。
            * `client.OrderQueryByOutTradeNo()`，通过商户订单号查询订单。
            * `client.CloseOrder()`，关闭订单。
            * `client.Refund()`，申请退款。
            * `client.RefundQuery()`，查询退款。
        * 账单：
            * `client.ApplyTradeBill()`，申请交易账单。
            * `client.ApplyFundBill()`，申请资金账单。
            * `client.ApplyProfitBill()`，申请分账账单。
            * `client.DownloadBillFile()`，下载账单文件（跨域名下载 + 自动签名）。
            * `douyin.UngzipBill()`，GZIP 账单解压工具。
            * `douyin.VerifyBillHash()`，SHA1 完整性校验工具。
        * 分账：
            * `client.ProfitRequest()`，请求分账（异步受理）。
            * `client.ProfitQuery()`，查询分账结果。
            * `client.ProfitRollback()`，请求分账回退。
            * `client.ProfitRollbackQuery()`，查询分账回退结果。
            * `client.ProfitComplete()`，完结分账。
            * `client.ProfitBalanceQuery()`，查询订单剩余待分账金额。
            * `client.ProfitReceiverAdd()`，添加分账接收方。
            * `client.ProfitReceiverDelete()`，删除分账接收方。
        * 转账：
            * `client.Transfer()`，商户转账到抖音零钱。
            * `client.TransferQueryByOutBillNo()`，通过商户订单号查询转账单。
            * `client.TransferQueryByTransferBillNo()`，通过抖音转账单号查询转账单。
        * 回调通知：
            * `douyin.ParseNotify()`，解析回调请求为 `NotifyReq` 结构体（含 SignInfo）。
            * `douyin.ParseNotifyToBodyMap()`，解析回调请求到 `gopay.BodyMap`。
            * `(v *NotifyReq).VerifySignByPK()`，指定平台公钥验签。
            * `(v *NotifyReq).VerifySignByPKMap()`，按 Serial 从公钥 map 匹配验签。
            * `(v *NotifyReq).DecryptCipherTextToStruct()`，通用回调密文解密到任意结构体。
            * `(v *NotifyReq).DecryptPayCipherText()`，`TRANSACTION.SUCCESS` 支付成功通知解密。
            * `(v *NotifyReq).DecryptRefundCipherText()`，`REFUND.SUCCESS` 退款结果通知解密。
            * `(v *NotifyReq).DecryptProfitResultCipherText()`，`ASYNC_SPLIT.FINISH` 分账结果通知解密。
            * `(v *NotifyReq).DecryptProfitDynamicCipherText()`，`SPLIT.SUCCESS` 分账动账通知解密。
            * `(v *NotifyReq).DecryptTransferCipherText()`，`TRANSFER.SUCCESS` 转账结果通知解密。

## 版本号：v1.5.121

* 修改记录：
    * gopay：优化 pkg/xhttp 包。

## 版本号：v1.5.120

* 修改记录：
    * gopay：golang.org/x/crypto 版本升级到 v0.53.0，module 版本 go 1.25.0。
    * 微信v3：新增 扣费服务（预约扣费）相关接口。
        * 预签约（4 个渠道各自独立函数）：
            * `client.V3ScheduledDeductPreSignMiniProgram()`，小程序预签约。
            * `client.V3ScheduledDeductPreSignApp()`，APP 预签约。
            * `client.V3ScheduledDeductPreSignH5()`，H5 预签约。
            * `client.V3ScheduledDeductPreSignJsapi()`，JSAPI 预签约。
        * 协议管理：
            * `client.V3ScheduledDeductContractQuery()`，通过商户协议号查询签约。
            * `client.V3ScheduledDeductContractTerminate()`，通过商户协议号解约。
        * 预约扣款：
            * `client.V3ScheduledDeductSchedule()`，创建预约扣费。
            * `client.V3ScheduledDeductScheduleQuery()`，查询预约扣费结果。
            * `client.V3ScheduledDeductApply()`，受理扣款。
        * 回调通知载荷模型：`PapayScheduledSignNotifyResource`（签解约结果）、`PapayScheduledPayNotifyResource`
          （支付结果）；回调验签 / 解密复用现有 `wechat.V3DecryptNotifyCipherTextToStruct` 等公共方法。
        * 新增 商家转账（免确认收款授权）相关接口。
            * `client.V3TransferPreTransferWithAuth()`，发起转账并完成免确认收款授权（一步式，POST）。
            * `client.V3TransferUserConfirmAuth()`，发起免确认收款授权（仅授权，POST）。
            * `client.V3TransferUserConfirmAuthQuery()`，商户单号查询授权结果（GET）。
            * `client.V3TransferUserConfirmAuthClose()`，解除免确认收款授权（POST）。
        * 商家转账（新版）补充。
            * `client.V3TransferElecsignDownload()`，下载电子回单
        * 消费者投诉 2.0 补充。
            * `client.V3ComplaintResponseImmediateService()`，回复需要即时服务的投诉单（POST，2024-09 上线）。
    * PayPal：
        * 新增接口。
            * `client.FindEligiblePaymentMethods()`，可用支付方式查询
            * `client.UpdateTracker()`，更新或取消订单物流信息
            * `client.InvoiceTemplateDetail()`，发票模板详情查询
        * 其他
            * 参数校验补充，model模型完善，部分已知问题修复。

## 版本号：v1.5.119

* 修改记录：
    * 安全修复：`pkg/xhttp.NewClient()` 默认启用 TLS 证书校验（修复 CWE-295，issue #540）。
        * 此前默认 `tls.Config{InsecureSkipVerify: true}`
          ，所有支付平台（alipay/wechat/apple/paypal/allinpay/lakala/saobei/qq）的请求均存在中间人攻击风险。
        * **BREAKING CHANGE**：升级后，沙箱环境或使用自签证书的场景会出现 TLS 握手失败。如需保留旧行为，请在创建 client
          后显式调用：
          ```go
          hc := xhttp.NewClient().SetHttpTLSConfig(&tls.Config{InsecureSkipVerify: true})
          ```
    * PayPal：`Item` 新增 `BillingPlan` 字段，配套新增 `OrderBillingPlan` / `OrderBillingCycle` 类型，支持 Orders v2 API
      内联订阅计划（循环扣款 / 保存支付方式 / 分期），无需再用 `map[string]interface{}` 绕过（issue #541）。
    * Apple：`RenewalInfo` / `JWSTransactionDecodedPayload` 补齐 Advanced Commerce / Subscription Commitment 新字段（issue
      #542）。
        * `RenewalInfo` 新增：`commitmentInfo` (`*RenewalCommitmentInfo`)、`renewalBillingPlanType`、`appAccountToken`、
          `appTransactionId`、`offerPeriod`、`advancedCommerceInfo` (`json.RawMessage`)。
        * `JWSTransactionDecodedPayload` 新增：`commitmentInfo` (`*TransactionCommitmentInfo`)、`billingPlanType`、
          `previousOriginalTransactionId`、`advancedCommerceInfo` (`json.RawMessage`)。
        * 新增类型：`RenewalCommitmentInfo`、`TransactionCommitmentInfo`。
        * `advancedCommerceInfo` 用 `json.RawMessage` 透传原始 JSON，需要解码时由调用方按 Apple
          `advancedCommerceRenewalInfo` / `advancedCommerceTransactionInfo` schema 自行 Unmarshal。

## 版本号：v1.5.118

* 修改记录：
    * 支付宝v2：新增 订阅 相关接口。
        * client.TradeProductCreate()，商品创建接口。
        * client.TradeProductModify()，商品修改接口。
        * client.TradeProductQuery()，商品查询接口。
        * client.TradePriceCreate()，价格创建接口。
        * client.TradePriceQuery()，价格查询接口。
        * client.TradeCustomerCreate()，客户创建接口。
        * client.TradeSubscriptionCreate()，订阅创建接口。
        * client.TradeSubscriptionModify()，订阅修改接口。
        * client.TradeSubscriptionQuery()，订阅查询接口。
    * 支付宝v2：新增 RiskGO 相关接口。
        * client.SecurityRiskComplaintProcessFinish()，处理消费者投诉接口。
        * client.SecurityRiskComplaintFileUpload()，投诉处理附件图片上传接口。
        * client.SecurityRiskComplaintInfoQuery()，查询消费者投诉详情接口。
        * client.SecurityRiskComplaintInfoBatchquery()，查询消费者投诉列表接口。
        * client.SecurityRiskMarketingAwardingQuery()，营销风险识别发奖接口。
        * client.SecurityRiskMarketingPurchaseQuery()，营销风险识别抢购接口。
        * client.SecurityRiskIndustryScalperQuery()，行业风险识别黄牛接口。
        * client.SecurityRiskIndustryFarmingQuery()，行业风险识别刷单接口。
        * client.SecurityRiskIndustryNsfQuery()，行业风险识别先享后付违约接口。
        * client.SecurityRiskContentSyncDetect()，内容风险同步识别接口。
    * 支付宝v2：新增 支付宝广告投放 相关接口。
        * client.DataServiceAdConversionUpload()，转化数据回传接口。
        * client.DataServiceAdReportdataQuery()，广告投放数据通用查询接口。
        * client.DataServiceAdPromotepageBatchquery()，自建推广页列表批量查询接口。
        * client.DataServiceAdPromotepageDownload()，自建推广页留资数据查询接口。
        * client.DataServiceXlightTaskQuery()，任务广告完成状态查询接口。
    * 支付宝v2：新增 商家费率申请 相关接口。
        * client.OpenFeeAdjustApply()，特殊费率申请接口。

## 版本号：v1.5.117

* 修改记录：
    * 微信v3：新增 医保支付 相关接口。
        * client.V3MedInsOrder()，医保自费混合收款下单。
        * client.V3MedInsOrderQueryByMixNo()，使用医保自费混合订单号查看下单结果。
        * client.V3MedInsOrderQueryByOutNo()，使用商户订单号查看下单结果。

## 版本号：v1.5.116

* 修改记录：
    * gopay：golang.org/x/crypto 版本升级到 v0.48.0。
    * gopay：golang module 版本升级到 go 1.24.0。
    * 微信v3：新增 wechat.GetOauth2AccessToken()，返回参数新增 is_snapshotuser 字段。
    * 支付宝v3：新增 client.MerchantItemFileUpload()，商家商品文件上传接口。
    * 支付宝v3：新增 棋盘密云 相关接口。
        * client.MerchantQipanCrowdCreate()，上传创建人群。
        * client.MerchantQipanCrowdUserAdd()，人群中追加用户。
        * client.MerchantQipanCrowdUserDelete()，人群中删除用户。
        * client.MarketingQipanTagBaseBatchQuery()，棋盘人群圈选标签基本信息查询。
        * client.MarketingQipanTagQuery()，棋盘标签圈选值查询。
        * client.MarketingQipanCrowdBatchQuery()，查询人群列表。
        * client.MarketingQipanCrowdQuery()，查询人群详情。
        * client.MarketingQipanCrowdModify()，修改人群。
        * client.MerchantQipanCrowdPoolCreate()，人群池创建。
        * client.MerchantQipanCrowdSpread()，人群扩展接口。
        * client.MerchantQipanGreyBlackCrowdCreate()，上传创建灰黑产人群。
        * client.MerchantQipanGreyBlackCrowdUserAdd()，灰黑产人群中追加用户。
        * client.MerchantQipanGreyBlackCrowdUserDelete()，灰黑产人群中删除用户。
    * 支付宝v3：新增 client.MarketingCampaignOrderVoucherConsult()，订单优惠前置咨询接口。
    * 支付宝v3：删除已下架接口 client.MarketingQipanCrowdOperationCreate()。
    * 支付宝v3：修复多个棋盘密云接口的必传参数和响应结构体字段，确保与官方文档一致。

## 版本号：v1.5.114

* 修改记录：
    * gopay：golang.org/x/crypto 版本升级到 v0.39.0。
    * 支付宝v3：新增 client.TradeAppPay()，支付宝APP支付（v2版本）。
    * 支付宝v3：新增 client.TradePagePay()，统一收单下单并支付页面接口（v2版本）。
    * 支付宝v3：修复上传文件相关接口签名错误问题。
    * 支付宝v3：新增 小程序开发相关接口。
        * client.OpenMiniVersionAuditedCancel()，小程序退回开发。
        * client.OpenMiniVersionGrayOnline()，小程序灰度上架。
        * client.OpenMiniVersionGrayCancel()，小程序结束灰度。
        * client.OpenMiniVersionOnline()，小程序上架。
        * client.OpenMiniVersionOffline()，小程序下架。
        * client.OpenMiniVersionRollback()，小程序回滚。
        * client.OpenMiniVersionDelete()，小程序删除版本。
        * client.OpenMiniVersionAuditApply()，小程序提交审核。
        * client.OpenMiniVersionUpload()，小程序基于模板上传版本。
        * client.OpenMiniTemplateUsageQuery()，查询使用模板的小程序列表。
        * client.OpenMiniVersionBuildQuery()，小程序查询版本构建状态。
        * client.OpenMiniVersionDetailQuery()，小程序版本详情查询。
        * client.OpenMiniVersionListQuery()，小程序版本列表查询。
        * client.OpenMiniExperienceCreate()，小程序生成体验版。
        * client.OpenMiniExperienceQuery()，小程序体验版状态查询接口。
        * client.OpenMiniExperienceCancel()，小程序取消体验版。

## 版本号：v1.5.113

* 修改记录：
    * 微信v3：修正接口 client.V3ComplaintImage() 的数据返回，新增 ImageData bytes。
    * 支付宝v3：新增 商家活动券 相关接口。
        * client.MarketingActivityOrderVoucherCreate()，创建商家活动券。
        * client.MarketingActivityOrderVoucherCodeDeposit()，同步商家券券码。
        * client.MarketingActivityOrderVoucherModify()，修改商家活动券基本信息。
        * client.MarketingActivityOrderVoucherStop()，停止商家活动券。
        * client.MarketingActivityOrderVoucherAppend()，修改商家活动券发券数量上限。
        * client.MarketingActivityOrderVoucherUse()，同步券核销状态。
        * client.MarketingActivityOrderVoucherRefund()，取消券核销状态。
        * client.MarketingActivityConsult()，活动领取咨询接口。
        * client.MarketingActivityOrderVoucherQuery()，查询商家活动券。
        * client.MarketingActivityQuery()，查询活动详情。
        * client.MarketingActivityOrderVoucherCodeCount()，统计商家券券码数量。
        * client.MarketingActivityBatchQuery()，条件查询活动列表。
        * client.MarketingActivityQueryUserBatchQueryVoucher()，条件查询用户券。
        * client.MarketingActivityQueryUserQueryVoucher()，查询用户券详情。
        * client.MarketingActivityQueryAppBatchQuery()，查询活动可用小程序。
        * client.MarketingActivityQueryShopBatchQuery()，查询活动可用门店。
        * client.MarketingActivityQueryGoodsBatchQuery()，查询活动适用商品。
    * 支付宝v3：新增 蚂蚁店铺 相关接口。
        * client.AntMerchantShopCreate()，蚂蚁店铺创建。
        * client.AntMerchantShopModify()，修改蚂蚁店铺。
        * client.AntMerchantShopQuery()，店铺查询接口。
        * client.AntMerchantShopClose()，蚂蚁店铺关闭。
        * client.AntMerchantOrderQuery()，商户申请单查询。
        * client.AntMerchantShopPageQuery()，店铺分页查询接口。
        * client.AntMerchantExpandIndirectImageUpload()，图片上传。
        * client.AntMerchantExpandMccQuery()，商户mcc信息查询。
        * client.AntMerchantExpandShopReceiptAccountSave()，店铺增加收单账号。
    * 支付宝v3：新增 商家会员卡 相关接口。
        * client.MarketingCardTemplateCreate()，会员卡模板创建。
        * client.MarketingCardTemplateQuery()，会员卡模板查询接口。
        * client.MarketingCardTemplateModify()，会员卡模板修改。
        * client.MarketingCardFormTemplateSet()，会员卡开卡表单模板配置。
        * client.MarketingCardQuery()，会员卡查询。
        * client.MarketingCardUpdate()，会员卡更新。
        * client.MarketingCardDelete()，会员卡删卡。
        * client.MarketingCardMessageNotify()，会员卡消息通知。
        * client.OfflineMaterialImageUpload()，上传门店照片和视频。
    * 支付宝v3：新增 红包 相关接口。
        * client.FundTransRefund()，资金退回接口。

## 版本号：v1.5.112

* 修改记录：
    * 支付宝v2：新增部分第三方应用接口。
    * 微信v2：修正接口 client.EntrustPublic() 的数据返回。
    * 支付宝v3：修复已知问题。

## 版本号：v1.5.111

* 修改记录：
    * gopay：go mod 升级至 go 1.23.0
    * gopay：golang.org/x/crypto 版本升级到 v0.37.0。
    * 微信V3：删除废弃的 wechat.V3VerifySign()、notify.VerifySign() 函数和方法。
    * 微信V3：client.verifySyncSign() 私有方法优化，证书没找到时，如果是微信支付公钥模式，直接返回报错。
    * 支付宝v3：修复 alipay-app-auth-token 无法设置问题，提供 client.SetAppAuthToken() 方法。
    * 支付宝v3：支持方法自定义设置 alipay-app-auth-token，bm.Set(alipay.HeaderAppAuthToken, "xxx")。
    * 支付宝v3：新增部分接口，详情查看v3文档接口列表

## 版本号：v1.5.110

* 修改记录：
    * gopay：module 最低版本 go 1.22
    * Apple：client.GetRefundHistory() 接口优化，无version时，请求query参数中不再带上version字段。
    * 微信V3：新增 client.AutoVerifySignByPublicKey()，微信公钥自动验签。
    * 微信V3：每个业务方法优化错误判断优先级，增加ErrResponse字段。
    * PayPal：新增 client.SetRequestHeader()，设置自定义Header。
    * PayPal：新增 client.ClearRequestHeader()，清除自定义Header。
    * PayPal：新增 Subscriptions 相关接口。
        * client.PlanList()，计划列表。
        * client.PlanDetails()，计划详情。
        * client.PlanUpdate()，更新计划。
        * client.PlanActivate()，激活计划。
        * client.PlanDeactivate()，停用计划。
        * client.PlanUpdatePrice()，更新计划价格。
        * client.SubscriptionCreate()，创建订阅。
        * client.SubscriptionDetails()，订阅详情。
        * client.SubscriptionUpdate()，更新订阅。
        * client.SubscriptionRevise()，修改计划或订阅数量。
        * client.SubscriptionSuspend()，暂停订阅。
        * client.SubscriptionCancel()，取消订阅。
        * client.SubscriptionActivate()，激活订阅。
        * client.SubscriptionCapture()，订阅时获取授权付款。
        * client.SubscriptionTransactionList()，订阅的交易列表。
    * PayPal：新增 Product 相关接口。
        * client.ProductCreate()，创建产品。
        * client.ProductList()，产品列表。
        * client.ProductDetails()，产品详情。
        * client.ProductUpdate()，更新产品。
    * 支付宝V3：新增推广计划接口
        * client.MarketingActivityDeliveryCreate()，创建推广计划。
        * client.MarketingActivityDeliveryQuery()，查询推广计划。
        * client.MarketingActivityDeliveryStop()，停止推广计划。
    * 支付宝V3：新增图片素材接口
        * client.MarketingMaterialImageUpload()，营销图片资源上传。

## 版本号：v1.5.109

* 修改记录：
    * gopay：golang.org/x/crypto 版本升级到 v0.33.0。
    * 支付宝：作废 client.UserAgreementPageSignInApp() 方法，使用 client.UserAgreementPageSignInQRCode() 方法替换。
    * 支付宝：修改 client.FundTransAppPay() 方法返回参数。
    * PayPal：新增 Payment Method Tokens 相关接口。
    * PayPal：新增 client.WithoutAutoRefreshToken() 方法，不自动刷新token。
    * 支付宝V3：新增 商家转账 相关的接口。
        * client.FundAccountQuery()，支付宝资金账户资产查询接口。
        * client.FundQuotaQuery()，转账额度查询接口。
        * client.FundTransUniTransfer()，单笔转账接口。
        * client.DataBillEreceiptApply()，申请电子回单(incubating)。
        * client.DataBillEreceiptQuery()，查询电子回单状态(incubating)。
        * client.FundTransCommonQuery()，转账业务单据查询接口。
        * client.FundTransMultistepTransfer()，多步转账创建并支付。
        * client.FundTransMultistepQuery()，多步转账查询接口。

## 版本号：v1.5.108

* 修改记录：
    * gopay：golang.org/x/crypto 版本升级到 v0.32.0。
    * 微信V3：支持设置代理 Host 地址，client.SetProxyHost()，wechat.SetProxyHost()。
    * 微信V3：已支持新版本商家转账相关接口。
        * client.V3TransferBills()，发起转账。
        * client.V3TransferBillsCancel()，撤销转账。
        * client.V3TransferBillsMerchantQuery()，商户单号查询转账单。
        * client.V3TransferBillsQuery()，微信单号查询转账单。
        * client.V3TransferElecsignMerchant()，商户单号申请电子回单。
        * client.V3TransferElecsign()，微信单号申请电子回单。
        * client.V3TransferElecsignQuery()，微信单号查询电子回单。
        * client.V3TransferElecsignMerchantQuery()，商户单号查询电子回单。
        * notify.DecryptTransferBillsNotifyCipherText()，解密 新版商家转账通知 回调中的加密参数。
    * 支付宝V3：支持设置代理 Host 地址，client.SetProxyHost()。
    * 补充部分支付宝V3接口。
    * 支付宝V3：处理公共参数方法 a.pubParamsHandle() 内逻辑变更，优先判断非body map内的参数赋值。

## 版本号：v1.5.107

* 修改记录：
    * gopay：golang.org/x/crypto 版本升级到 v0.31.0。
    * gopay：xhttp transport 的默认 MaxIdleConnsPerHost 设置为 1000，MaxConnsPerHost 设置为 3000。
    * 微信V3：新增掌纹支付相关接口。
    * 微信V3：补充 支付有礼相关接口。
    * 微信V3：补充 电子发票相关接口。
    * 支付宝V3：补充 支付宝的若干v3接口。

## 版本号：v1.5.106

* 修改记录：
    * 支付宝：支付宝支持V3接口，接口还在完善中，欢迎提PR一起建设。
    * gopay：支付宝、微信接口请求支持设置自定义RequestId的函数，client.SetRequestIdFunc()。
    * gopay：修复部分已知问题。

## 版本号：v1.5.105

* 修改记录：
    * gopay：golang.org/x/crypto v0.26.0 版本升级到 v0.27.0。
    * 支付宝：新增 client.MarketingCampaignCashCreate()，创建现金活动接口。
    * 支付宝：新增 client.MarketingCampaignCashTrigger()，触发现金红包活动接口。
    * 支付宝：新增 client.MarketingCampaignCashStatusModify()，更改现金活动状态接口。
    * 支付宝：新增 client.MarketingCampaignCashListQuery()，现金活动列表查询接口。
    * 支付宝：新增 client.MarketingCampaignCashDetailQuery()，现金活动详情查询接口。
    * 支付宝：新增 client.MerchantQipanCrowdCreate()，上传创建人群接口。
    * 支付宝：新增 client.MerchantQipanCrowdUserAdd()，人群中追加用户接口。
    * 支付宝：新增 client.MerchantQipanCrowdUserDelete()，人群中删除用户接口。
    * 支付宝：新增 client.MarketingQipanTagBaseBatchQuery()，棋盘人群圈选标签基本信息查询接口。
    * 支付宝：新增 client.MarketingQipanTagQuery()，棋盘标签圈选值查询接口。
    * 支付宝：新增 client.MarketingQipanCrowdOperationCreate()，棋盘人群创建接口。
    * 支付宝：新增 client.MarketingQipanCrowdTagQuery()，查询圈选标签列表接口。
    * 支付宝：新增 client.MarketingQipanCrowdWithTagCreate()，标签圈选创建人群接口。
    * 支付宝：新增 client.MarketingQipanCrowdWithTagQuery()，标签圈选预估人群规模接口。
    * 支付宝：新增 client.MarketingQipanCrowdBatchQuery()，查询人群列表接口。
    * 支付宝：新增 client.MarketingQipanCrowdQuery()，查询人群详情接口。
    * 支付宝：新增 client.MarketingQipanCrowdModify()，修改人群接口。
    * 支付宝：新增 client.MarketingQipanBoardQuery()，看板分析接口。
    * 支付宝：新增 client.MarketingQipanInsightQuery()，画像分析接口。
    * 支付宝：新增 client.MarketingQipanBehaviorQuery()，行为分析接口。
    * 支付宝：新增 client.MarketingQipanTrendQuery()，趋势分析接口。
    * 支付宝：新增 client.MarketingQipanInsightCityQuery()，常住省市查询接口。
    * PayPal：新增 client.AddTrackingNumber()，添加物流单号接口。
    * PayPal：优化部分结构体字段。。
    * 支付宝：FundTransCommonQuery 结构体补充字段。
    * Apple：client.SendConsumptionInformation() 方法成功状态码判断修改。
    * gopay：升级内部依赖module库。

## 版本号：Release 1.5.104

* 修改记录：
    * gopay：golang.org/x/crypto v0.24.0 版本升级到 v0.26.0。
    * 支付宝：client.TradeOrderSettle()，response 完善字段。
    * 微信V3：新增 client.V3QQTransactionH5()，QQ小程序H5下单。
    * 微信V3：新增 client.V3CombineQQTransactionH5()，合单QQ小程序下单-H5。
    * 微信V3：新增 wechat.V3DecryptViolationNotifyCipherText()，解密 服务商子商户处置记录 回调中的加密信息。#412
    * 微信V3：新增 V3NotifyReq method req.DecryptViolationCipherText()，解密 服务商子商户处置记录 回调中的加密信息。
    * 微信V3：新增 wechat.V3DecryptTransferBatchNotifyCipherText()，解密 商家转账批次回调通知 回调中的加密信息。
    * 微信V3：新增 V3NotifyReq method req.DecryptTransferBatchCipherText()，解密 商家转账批次回调通知 回调中的加密信息。
    * 支付宝：新增 client.MarketingCardTemplateCreate()，会员卡模板创建接口。
    * 支付宝：新增 client.MarketingCardTemplateModify()，会员卡模板修改接口。
    * 支付宝：新增 client.MarketingCardTemplateQuery()，会员卡模板查询接口。
    * 支付宝：新增 client.MarketingCardUpdate()，会员卡更新接口。
    * 支付宝：新增 client.MarketingCardQuery()，会员卡查询接口。
    * 支付宝：新增 client.MarketingCardDelete()，会员卡删卡接口。
    * 支付宝：新增 client.MarketingCardMessageNotify()，会员卡消息通知接口。
    * 支付宝：新增 client.MarketingCardFormTemplateSet()，会员卡开卡表单模板配置接口。
    * 支付宝：新增 client.OfflineMaterialImageUpload()，上传门店照片和视频接口。

## 版本号：Release 1.5.103

* 修改记录：
    * gopay：xlog 库更新，支持接口自定义logger。
    * gopay：go mod 版本升级至 1.21。
    * 支付宝：新增 client.PayAppMarketingConsult()，商户前置内容咨询接口。
    * 支付宝：新增 client.MarketingActivityOrderVoucherCreate()，创建商家券活动接口
    * 支付宝：新增 client.MarketingActivityOrderVoucherCodeDeposit()，同步商家券券码接口
    * 支付宝：新增 client.MarketingActivityOrderVoucherModify()，修改商家券活动基本信息接口
    * 支付宝：新增 client.MarketingActivityOrderVoucherStop()，停止商家券活动接口
    * 支付宝：新增 client.MarketingActivityOrderVoucherAppend()，修改商家券活动发券数量上限接口
    * 支付宝：新增 client.MarketingActivityOrderVoucherUse()，同步券核销状态接口
    * 支付宝：新增 client.MarketingActivityOrderVoucherRefund()，取消券核销状态接口
    * 支付宝：新增 client.MarketingActivityOrderVoucherQuery()，查询商家券活动接口
    * 支付宝：新增 client.MarketingActivityOrderVoucherCodeCount()，统计商家券券码数量接口

## 版本号：Release 1.5.102

* 修改记录：
    * gopay：golang.org/x/crypto v0.23.0 版本升级到 v0.24.0。
    * 微信V3：client.V3Refund() 返回值修复错误结构。
    * 支付宝：新增 client.AntMerchantShopPageQuery()，店铺分页查询接口。
    * 支付宝：新增 client.AntMerchantExpandMccQuery()，商户mcc信息查询接口。
    * 支付宝：新增 client.AntMerchantExpandShopReceiptAccountSave()，店铺增加收单账号接口。
    * 支付宝：新增 client.DataBillEreceiptApply()，申请电子回单(incubating)接口。
    * 支付宝：新增 client.DataBillEreceiptQuery()，查询电子回单状态(incubating)接口。
    * 支付宝：新增 client.FaceVerificationInitialize()，APP人脸核身初始化接口。
    * 支付宝：新增 client.FaceVerificationQuery()，APP人脸核身结果查询接口。
    * 支付宝：新增 client.FaceCertifyInitialize()，H5人脸核身初始化接口。
    * 支付宝：新增 client.FaceCertifyVerify()，H5人脸核身开始认证接口。
    * 支付宝：新增 client.FaceCertifyQuery()，H5人脸核身查询记录接口。
    * 支付宝：新增 client.FaceSourceCertify()，纯服务端人脸核身接口。
    * 支付宝：新增 client.FaceCheckInitialize()，人脸检测初始化接口。
    * 支付宝：新增 client.FaceCheckQuery()，人脸检测结果数据查询接口。
    * 支付宝：新增 client.OcrServerDetect()，服务端OCR接口。
    * 支付宝：新增 client.OcrMobileInitialize()，App端OCR初始化接口。
    * 支付宝：新增 client.OcrCommonDetect()，文字识别OCR接口。

## 版本号：Release 1.5.101

* 修改记录：
    * gopay：golang.org/x/crypto v0.20.0 版本升级到 v0.23.0。
    * gopay：xhttp移除外部依赖，修复文件上传相关接口的Bug。
    * 微信V3：新增 client.V3AbnormalRefund()，发起异常退款。
    * 微信V3：新增 client.V3FavorCallbackUrl()，查询消息通知地址。
    * 微信V3：新增 client.V3ComplaintImage()，商户反馈图片请求接口。
    * 微信V3：修改 wechat.V3DecryptNotifyCipherText() -> wechat.V3DecryptPayNotifyCipherText()，解密 普通支付 回调中的加密信息
    * 微信V3：修改 wechat.DecryptPartnerCipherText() -> wechat.DecryptPartnerPayCipherText()，解密 普通支付 回调中的加密信息
    * 微信V3：新增 wechat.V3DecryptNotifyCipherTextToStruct()，解密 统一数据 到指针结构体对象。
    * 支付宝：新增 client.ZolozAuthenticationSmilepayInit()，刷脸支付初始化接口。
    * 支付宝：新增 client.ZolozAuthenticationCustomerFtokenQuery()，查询刷脸结果信息接口。
    * 支付宝：新增 client.MarketingActivityDeliveryChanged()，推广计划状态变更消息接口。
    * 支付宝：新增 client.MarketingActivityDeliveryCreate()，创建推广计划接口。
    * 支付宝：新增 client.MarketingActivityDeliveryQuery()，查询推广计划接口。
    * 支付宝：新增 client.MarketingActivityDeliveryStop()，停止推广计划接口。
    * 支付宝：新增 client.MarketingMaterialImageUpload()，营销图片资源上传接口。
    * 支付宝：新增 client.AntMerchantExpandIndirectImageUpload()，图片上传接口。

## 版本号：Release 1.5.100

* 修改记录：
    * 支付宝：整理异步通知 NotifyRequest 结构体。
    * 微信V2：新增 client.ProfitSharingOrderAmountQuery()，查询订单待分账金额。
    * 微信V2：新增 client.ProfitSharingMerchantRatioQuery()，查询最大分账比例。
    * gopay：依赖库整理拆分整理，go mod 版本升级到 go1.20。
    * gopay：升级 1.5.100 版本需要伴随部分代码替换修改，谨慎升级。
    * gopay：优化一些已知问题。

## 版本号：Release 1.5.99

* 修改记录：
    * 微信V3：新增微信服务商模式支付分。
    * PayPal：支持代理BaseURL，国内部署以代理转发请求流量。

## 版本号：Release 1.5.98

* 修改记录：
    * 支付宝：PR新增 client.PostFileAliPayAPISelfV2()，文件上传自定义方法（未做验证，不知道是否好用）。
    * Apple：更新部分结构体字段。
    * PayPal：增加Token的自动刷新功能。

## 版本号：Release 1.5.97

* 修改记录：
    * 支付宝：新增 client.TradeOrderOnSettleQuery()，分账剩余金额查询。
    * 支付宝：新增 client.TradeRoyaltyRateQuery()，分账比例查询。
    * 支付宝：更新部分结构体，增加 open_id 相关字段。
    * 扫呗：新增扫呗支付方式。
    * gopay：xhttp库升级改造。

## 版本号：Release 1.5.96

* 修改记录：
    * 拉卡拉：新增拉卡拉支付。
    * interface{} -> any。

## 版本号：Release 1.5.95

* 修改记录：
    * 支付宝：新增 client.DoAliPay()。支付宝http请求方法。
    * Apple：苹果SDK client 化。新增多个 App Store Server API。client 模式为做严格测试（无测试信息key等信息）

## 版本号：Release 1.5.94

* 修改记录：
    * 支付宝：新增 client.TradeSettleConfirm()，统一收单确认结算接口。
    * 微信V3：新增 client.V3MediaDownloadImage()，图片下载
    * 微信V3：修正 查询投诉单协商历史 返回结构提结构

## 版本号：Release 1.5.93

* 修改记录：
    * 微信V2：服务商模式下，付款码支付response新增 sub_openid、sub_is_subscribe 字段。
    * 微信V3：新增 client.V3AsyncApply4SubModifySettlement()，(新)修改结算账户。
    * 微信V3：新增 client.V3Apply4SubMerchantsApplication()，查询结算账户修改申请状态。
    * 支付宝：沙箱模式网关URL替换升级成新版，沙箱调试时请跳转至新版沙箱应用。

## 版本号：Release 1.5.92

* 修改记录：
    * 微信V3：新增 client.V3ComplaintUpdateRefundProgress()，更新退款审批结果。
    * 微信V3：查询投诉单列表/详情，返回新增字段。
    * 微信V3：拆分model文件内结构体至不同文件内。
    * 微信V3：删除 client.V3TransferMerchantDetailQuery()，请更换 client.V3TransferMerchantDetail()
    * 支付宝：拆分model文件内结构体至不同文件内。

## 版本号：Release 1.5.91

* 修改记录：
    * 通联支付：新增通联支付对接，实现基本支付及其他接口。

## 版本号：Release 1.5.90

* 修改记录：
    * 微信V3：新增 client.V3BusinessPointsStatusQuery()，商圈会员待积分状态查询。
    * 微信V3：新增 client.V3BusinessParkingSync()，商圈会员停车状态同步。
    * 微信V3：新增 国密 支持。
    * 微信V3：新增 微信支付分停车服务 相关接口。
    * gopay：go mod 版本升级到 go1.18。

## 版本号：Release 1.5.89

* 修改记录：
    * 微信V2：新增 签约、扣款服务 相关接口。
    * 微信V3：新增 预扣款通知 接口。
    * gopay：debug 模式下，增加签名字符串的输出，更新 mod 包，优化部分方法。
    * alipay：新增 client.OpenAuthTokenAppInviteCreate()，ISV向商户发起应用授权邀约。
    * PayPal：新增 invoice 相关接口。

## 版本号：Release 1.5.88

* 修改记录：
    * PayPal：新增 invoice 相关接口。
    * gopay：更新 mod 包，优化部分方法。
    * alipay：修改过期时间字段类型为 int。

## 版本号：Release 1.5.87

* 修改记录：
    * 微信V3：新增小程序调起支付分所需要的支付参数方法：client.PaySignOfAppletScore()。
    * 微信V3：异步通知解析方法接收BodySize大小调至5MB。
    * 支付宝：统一收单交易退款接口，response补充接收字段。
    * 支付宝：alipay.SystemOauthToken() 接口增加可变参数 AppAuthToken 字段，如需要时可传。

## 版本号：Release 1.5.86

* 修改记录：
    * 微信V3：优化异步验签方法，v3NotifyReq.VerifySignByPKMap()，通过证书Map自动选择相应的证书验签。
    * 微信V3：微信平台证书获取方法变更，client.WxPublicKey() 获取最新微信平台证书；client.WxPublicKeyMap()，获取微信平台证书Map。
    * 支付宝：修复 app_auth_token 的问题。

## 版本号：Release 1.5.85

* 修改记录：
    * 微信V3：修复自动验签的bug

## 版本号：Release 1.5.84

* 修改记录：
    * 微信V3：优化微信平台证书的获取和选择
    * gopay：新增 retry 工具类包

## 版本号：Release 1.5.83

* 修改记录：
    * alipay：新增商家分账相关接口
    * alipay：更新部分注释上的接口文档地址。

## 版本号：Release 1.5.82

* 修改记录：
    * gopay：xhttp库增加BodySize的自定义化设置，各支付渠道 Client 增加 client.SetBodySize() 方法。
    * gopay：xlog 支持自定义实现接口。
    * apple：修改结构体字段 `revocationReason` 类型。

## 版本号：Release 1.5.81

* 修改记录：
    * 微信V3：签名方法，统一判断请求时path后缀是否为 ?，修复当bm为nil时的签名错误问题。
    * QQ：增加了异常结果处理。
    * 支付宝：补充了部分接口的回执参数。

## 版本号：Release 1.5.80

* 修改记录：
    * PayPal：增加payout相关的v1接口
    * PayPal：部分接口返回参数补齐

## 版本号：Release 1.5.79

* 修改记录：
    * PayPal：增加订阅相关的v1接口
    * 微信V3：更新部分接口上注释的文档地址
    * 支付宝：接口请求中，如下公共参数（version、return_url、notify_url、app_auth_token）支持 BodyMap 中此次请求自定义设置

## 版本号：Release 1.5.78

* 修改记录：
    * 微信V3：V3EcommerceBalance() 缺失参数补充
    * 微信V3：新增 client.V3EcommerceDayBalance() 方法，电商平台预约提现
    * 微信V3：修复 银行列表获取相关接口，路由修正
    * 微信V3：修复 client.V3BankSearchBank() 接口，私钥解密出错的问题

## 版本号：Release 1.5.77

* 修改记录：
    * 微信V3：V3EcommerceRefundQueryById()、V3EcommerceRefundQueryByNo()，缺失参数补充
    * 微信V3：新增 client.V3EcommerceWithdraw() 方法，电商平台预约提现
    * 微信V3：新增 client.V3EcommerceWithdrawStatus() 方法，电商平台查询预约提现状态

## 版本号：Release 1.5.76

* 修改记录：
    * gopay：大量优化error处理和返回，统一部分通用错误到 error.go 中
    * 支付宝：新增 alipay.IsBizError()，判断并捕获业务错误
    * 微信、支付宝：优化部分 error 返回格式以及透传，优化参数校验返回

## 版本号：Release 1.5.75

* 修改记录：
    * 微信V3：client.V3Apply4SubModifySettlement()，sub_mchid 问题处理
    * 微信V3：微信分账接收方，model参数补充添加 detail_id
    * PayPal：注释中接口文档地址更新
    * PayPal：新增 client.OrderConfirm()，订单确认
    * PayPal：OrderDetail、Capture、Payer、Name 等结构体，遗漏参数补充
    * gopay：pkg/xtime/parse_format.go，优化 DurationToUnit() 方法，int -> int64

## 版本号：Release 1.5.74

* 修改记录：
    * gopay：一些小改动，util.GetRandomString() -> util.RandomString()
    * gopay：升级 xlog

## 版本号：Release 1.5.73

* 修改记录：
    * Apple：新增内购支付通知V2解析

## 版本号：Release 1.5.72

* 修改记录：
    * Apple：返回参数类型错误修复，pending_renewal_info -> 数组类型
    * QQ：获取 AccessToken 结果 expires_in 类型修复，expires_in -> 字符串类型
    * 微信V3：证书相关代码优化

## 版本号：Release 1.5.71

* 修改记录：
    * 微信V2：去除所有微信小程序、公众号相关接口，请使用 wechat-sdk
    * 支付宝：client.UserCertdocCertverifyConsult() 方法，增加 authToken 参数
    * 微信V3：新增 银行组件（服务商） 相关接口，详情查看v3文档最下方的接口列表

## 版本号：Release 1.5.69

* 修改记录：
    * 微信V3：修改 client.V3RefundQuery()、增加入参参数，适配 服务商 模式
    * 微信V3：修复 client.V3Apply4SubSubmit()，接口路由修复
    * gopay：BodyMap 新增 Unmarshal() 方法，解析数据到结构体、数组指针

## 版本号：Release 1.5.68

* 修改记录：
    * 微信V3：修复 client.V3ComplaintResponse()、client.V3ComplaintComplete()， complaintId 参数类型错误问题
    * 微信V3：新增 电商收付通（分账）相关接口，详情查看v3文档最下方的接口列表
    * 微信V3：新增 电商收付通（补差）相关接口，详情查看v3文档最下方的接口列表
    * 微信V3：新增 电商收付通（退款）相关接口，详情查看v3文档最下方的接口列表
    * 微信V3：返回参数中字段，ID写法全部改写为Id写法

## 版本号：Release 1.5.67

* 修改记录：
    * 微信V3：配合微信文档修改，拆分服务商 批量转账 相关接口，接口如下：
    * 微信V3：新增 client.V3PartnerTransfer()
    * 微信V3：新增 client.V3PartnerTransferQuery()
    * 微信V3：新增 client.V3PartnerTransferDetail()
    * 微信V3：新增 client.V3PartnerTransferMerchantQuery()
    * 微信V3：新增 client.V3PartnerTransferMerchantDetail()
    * 微信V3：新增 client.V3Withdraw()
    * 微信V3：新增 client.V3WithdrawStatus()
    * 微信V3：新增 client.V3WithdrawDownloadErrBill()
      (10) 微信V3：修改 V3TransferDetailQuery() => V3TransferDetail()
      (11) 微信V3：修改 V3TransferMerchantDetailQuery() => V3TransferMerchantDetail()

## 版本号：Release 1.5.66

* 修改记录：
    * 微信V3：fix bug that `{"code":"PARAM_ERROR","message":"平台证书序列号Wechatpay-Serial错误"}`

## 版本号：Release 1.5.65

* 修改记录：
    * 微信V3：新增 client.V3EcommerceApply()，二级商户进件
    * 微信V3：新增 client.V3EcommerceApplyStatus()，查询申请状态
    * 微信V3：新增 client.V3GoldPlanManage()，点金计划管理
    * 微信V3：新增 client.V3GoldPlanBillManage()，商家小票管理
    * 微信V3：新增 client.V3GoldPlanFilterManage()，同业过滤标签管理
    * 微信V3：新增 client.V3GoldPlanOpenAdShow()，开通广告展示
    * 微信V3：新增 client.V3GoldPlanCloseAdShow()，关闭广告展示
    * 微信V3：公有化 wechat.GetReleaseSign()、wechat.GetSandBoxSign() 方法
    * 微信V3：修改 client.V3PartnerCloseOrder() 入参参数
      (10) GoPay：一些小修改优化

## 版本号：Release 1.5.64

* 修改记录：
    * xhttp：恢复 xhttp

## 版本号：Release 1.5.63

* 修改记录：
    * GoPay：部分代码优化
    * xhttp：xhttp client 优化，支持自定义client，默认还是使用标准 http.Client

## 版本号：Release 1.5.62

* 修改记录：
    * 微信V3：client 内 WxSerialNo、ApiV3Key 公有化
    * 微信V3：client 提供新方法 client.WxPublicKey() 直接获取 微信平台公钥
    * 微信V3：wechat 提供新方法 wechat.V3VerifySignByPK()，不再推荐使用 wechat.V3VerifySign()
    * 微信V3：V3NotifyReq 提供新方法 notify.VerifySignByPK()，不再推荐使用 notify.VerifySign()
    * 微信V3：整理微信v3说明文档

## 版本号：Release 1.5.61

* 修改记录：
    * gopay：更新 xhttp pkg, 方法全部增加 context 传递

## 版本号：Release 1.5.60

* 修改记录：
    * 微信V3：不再推荐使用 client.SetPlatformCert() 方法
    * 微信V3：新增 client.GetAndSelectNewestCert() 方法
    * 微信V3：重构 client.AutoVerifySign() 方法
    * QQ：新增 qq.GetAccessToken() 方法
    * QQ：新增 qq.GetOpenId() 方法
    * QQ：新增 qq.GetUserInfo() 方法

## 版本号：Release 1.5.59

* 修改记录：
    * 微信V3：证书获取方法返回结构体，去除 SignInfo 字段
    * gopay：BodyMap，EncodeURLParams 方法稍作调整
    * PayPal：PayPal支付能力接入（订单、支付）

## 版本号：Release 1.5.58

* 修改记录：
    * 微信V3：新增 client.V3FavorMediaUploadImage() 图片上传(营销专用)
    * 微信V3：新增 client.V3EcommerceIncomeRecord() 特约商户银行来账查询
    * 微信V3：新增 client.V3EcommerceBalance() 查询特约商户账户实时余额
    * 微信V3：新增 client.V3BusiFavorSend() 发放消费卡
    * 微信V3：新增 client.V3PartnershipsBuild() 建立合作关系
    * 微信V3：新增 client.V3PartnershipsTerminate() 终止合作关系
    * 微信V3：新增 client.V3PartnershipsList() 查询合作关系列表
    * 微信V3：修改 client.V3PartnerQueryOrder() 入参参数调整
    * 微信V3：修改 client.V3BillLevel2FundFlowBill() => client.V3BillEcommerceFundFlowBill() 申请特约商户资金账单
      (10) 支付宝：按照支付宝更新后的文档，修改大量接口返回参数结构体字段

## 版本号：Release 1.5.57

* 修改记录：
    * 微信V3：修复一些已知问题
    * 支付宝：一些细小的修复，部分参数类型更正

## 版本号：Release 1.5.56

* 修改记录：
    * 微信V3：修改 client.V3ProfitShareReturnResult() 接口入参，适配服务商模式
    * 微信V3：部分接口参数需要加密，修复 V3EncryptText() 和 V3DecryptText() 方法
    * 支付宝：修改 alipay.NewClient()，增加error返回值，去除Client内部分字段
    * Apple：新增apple pay的 apple.VerifyReceipt() 校验收据API
    * 优化代码中所有有关证书的解析操作

## 版本号：Release 1.5.55

* 修改记录：
    * 微信V3：wechat.NewClientV3()，去掉初始化参数 appid，所以方法中需要 appid 或sp_appid 的，需要自行传参
    * 微信V3：新增 代金券 相关接口
    * 微信V3：新增 商家券 相关接口
    * 微信V2、V3：修复部分接口发现的Bug

## 版本号：Release 1.5.54

* 修改记录：
    * 微信V3：新增微信支付分回调参数解密方法 notifyReq.DecryptScoreCipherText()
    * 微信V3：新增分账接口 client.V3ProfitShareMerchantConfigs()
    * Readme：更新Readme

## 版本号：Release 1.5.53

* 修改记录：
    * 支付宝：补充接口
    * 微信V3：修改支付分相关接口的返回参数字段， out_trade_no 为 out_order_no

## 版本号：Release 1.5.52

* 修改记录：
    * 支付宝：补充 支付API 相关接口
    * pkg：xhttp.Client 的 Transport 默认配置：Proxy: http.ProxyFromEnvironment

## 版本号：Release 1.5.51

* 修改记录：
    * 微信：新增 特约商户进件（服务商平台） 相关接口
    * 支付宝：补充完整 芝麻分 相关接口
    * 支付宝：补充 会员API 相关接口

## 版本号：Release 1.5.50

* 修改记录：
    * 支付宝：新增 芝麻分 相关接口
    * 支付宝：当判断 Response 中 code!="10000" 时，不再返回nil，而是返回 aliRsp 结果

## 版本号：Release 1.5.49

* 修改记录：
    * 微信V3：新增 wechat.GetPlatformCerts()，无需初始化V3client，直接获取微信平台证书和序列号等信息
    * gopay：更新 go mod version
    * 微信V2：新增 client.CustomsDeclareOrder()，订单附加信息提交（正式环境）
    * 微信V2：新增 client.CustomsDeclareQuery()，订单附加信息查询（正式环境）
    * 微信V2：新增 client.CustomsReDeclareOrder()，订单附加信息重推（正式环境）
    * 支付宝：新增 client.TradeCustomsDeclare()，统一收单报关接口（正式环境）
    * 支付宝：新增 client.AcquireCustoms()，报关接口（正式环境），未经测试
    * 支付宝：新增 client.AcquireCustomsQuery()，报关查询接口（正式环境），未经测试

## 版本号：Release 1.5.48

* 修改记录：
    * 微信V3：修复 平台证书序列号Wechatpay-Serial错误 问题
    * 微信V3：新增 client.SetPlatformCert()，设置 微信支付平台证书 和 证书序列号 方法
    * 微信V3：新增 client.V3EncryptText()，请求参数 敏感信息 加密方法
    * 微信V3：新增 client.V3DecryptText()，返回参数 敏感信息 解密方法
    * 微信V3：修改 client.AutoVerifySign() 方法无需传参，但需要提前调用 client.SetPlatformCert() 设置 微信支付平台证书 和
      证书序列号

## 版本号：Release 1.5.47

* 修改记录：
    * 微信V3：新增 转账相关 相关接口
    * 微信V3：新增 账户余额查询 相关接口
    * 微信V3：新增 来账识别 相关接口

## 版本号：Release 1.5.46

* 修改记录：
    * 微信V3：新增敏感信息加解密方法，wechat.V3EncryptText() 加密数据，wechat.V3DecryptText() 解密数据
    * 微信V3：新增 微信先享卡 相关接口
    * 微信V3：新增 支付即服务 相关接口
    * 微信V3：新增 智慧商圈 相关接口

## 版本号：Release 1.5.45

* 修改记录：
    * 支付宝：优化现有代码，修复公钥证书模式下，同步验签失败的问题
    * 支付宝：新增 client.AutoVerifySign()，自动同步验签设置（公钥证书模式）
    * 支付宝：新增 client.PublicCertDownload()，应用支付宝公钥证书下载
    * 支付宝：新增 client.FundTransPayeeBindQuery()，资金收款账号绑定关系查询
    * 支付宝：新增 client.OpenAppQrcodeCreate()，小程序生成推广二维码接口
    * 支付宝：新增 client.UserAgreementPageSign()，支付宝个人协议页面签约接口
    * 支付宝：新增 client.UserAgreementPageUnSign()，支付宝个人代扣协议解约接口
    * 支付宝：新增 client.UserAgreementQuery()，支付宝个人代扣协议查询接口
    * 支付宝：新增 client.TradeOrderInfoSync()，支付宝订单信息同步接口
      (10) 支付宝：新增 client.TradeAdvanceConsult()，订单咨询服务

## 版本号：Release 1.5.44

* 修改记录：
    * 微信V3：新增 图片上传 接口
    * 微信V3：新增 视频上传 接口
    * 微信V3：修复消费者投诉接口中的图片上传失败问题

## 版本号：Release 1.5.42

* 修改记录：
    * 迁移新仓库 https://github.com/go-pay/gopay

## 版本号：Release 1.5.41

* 修改记录：
    * 微信V3：新增 消费者投诉2.0 相关接口
    * 微信V3：新增 分账 相关接口

## 版本号：Release 1.5.40

* 修改记录：
    * 微信V3：新增微信支付分（免确认模式）相关接口
    * 微信V3：新增微信支付分（免确认预授权模式）相关接口

## 版本号：Release 1.5.39

* 修改记录：
    * 微信V3：新增微信支付分（公共API）相关接口

## 版本号：Release 1.5.38

* 修改记录：
    * 微信：去掉所以微信 client 方法中需要传证书的参数，请统一在初始化client时，添加证书
    * 微信：使用方法请参考 wechat/client_test.go 下的初始化，以及各个方法使用

## 版本号：Release 1.5.37

* 修改记录：
    * 支付宝：修改 client.FundAuthOrderAppFreeze() 接口返回参数
    * 支付宝：新增 client.GetRequestSignParam()，获取已签名的完整请求参数
    * 微信V3：增加 client.GetPlatformCerts()，获取微信平台证书公钥，增加注释说明
    * 支付宝：拆分 _test.go 文件

## 版本号：Release 1.5.36

* 修改记录：
    * 支付宝：新增 资金API 类别 接口实现
    * 微信V3：修复银行转账接口，银行卡号和收款人的 RSA 加密bug
    * 一些其他小修复调整

## 版本号：Release 1.5.35

* 修改记录：
    * 微信V3：修复 普通支付回调通知 解密后的结构体问题
    * 微信V3：新增 合单支付回调通知
    * 微信V3：修复 退款回调通知 解密后的结构体问题

## 版本号：Release 1.5.34

* 修改记录：
    * 微信V3：修复 client.GetPlatformCerts() 的返回值 code 问题
    * ReadMe：补充 README.md 说明
    * 微信V3：修复 PaySignOfApp() 签名出错的问题
    * 微信V2：部分文件调整

## 版本号：Release 1.5.32

* 修改记录：
    * xhttp：Fix bug about Transport

## 版本号：Release 1.5.31

* 修改记录：
    * 微信：新增服务商支付接口

## 版本号：Release 1.5.30

* 修改记录：
    * BodyMap：恢复 bm.Get() 方法获取的是string类型，增加 bm.GetInterface()
    * 微信：新增V3版本退款查询接口

## 版本号：Release 1.5.29

发布时间：2021/02/27 22:49

* 修改记录：
    * 支付宝：新增 client.PostAliPayAPISelfV2()，比非V2版本更灵活化，具体参考 client_test.go 内的
      TestClient_PostAliPayAPISelfV2() 方法
    * BodyMap：新增 bm.SetFormFile() 的部分方法，修改 bm.Get() 方法，新增bm.GetString() 方法
    * xHttp：更新 httpClient， httpClient.Type() 支持 TypeMultipartFormData 类型
    * go mod 版本改为 1.14

## 版本号：Release 1.5.28

发布时间：2021/02/19 18:48

* 修改记录：
    * QQ：新增 client.AddCertFileContent()，解决无证书文件，只有证书内容的问题
    * 支付宝：新增 alipay.VerifySyncSignWithCert()，同步证书验签
    * 支付宝：新增 client.SetCertSnByContent()，通过应用公钥证书内容设置 app_cert_sn、alipay_root_cert_sn、alipay_cert_sn
    * 支付宝：删除废弃接口 client.FundTransToaccountTransfer()
    * fix BodyMap 的部分方法

## 版本号：Release 1.5.27

发布时间：2021/02/03 18:50

* 修改记录：
    * GoPay：去掉对 gotil 的强依赖

## 版本号：Release 1.5.26

发布时间：2021/01/29 19:38

* 修改记录：
    * 微信：重新整理文件分级，商户分账模块增加test方法说明
    * BodyMap: 去除 GetArrayBodyMap()、GetBodyMap() 方法

## 版本号：Release 1.5.25

发布时间：2020/12/31 18:38

* 修改记录：
    * 微信：v3 基础支付接口完成，使用请参考：gopay/wechat/v3/client_test.go

## 版本号：Release 1.5.24

发布时间：2020/12/21 18:58

* 修改记录：
    * 微信：证书支持二选一，只传 apiclient_cert.pem 和 apiclient_key.pem 或者只传 apiclient_cert.p12

## 版本号：Release 1.5.23

发布时间：2020/12/15 17:58

* 修改记录：
    * 微信：新增 client.AddCertFileContent()，解决无证书文件，只有证书内容的问题

## 版本号：Release 1.5.22

发布时间：2020/12/04 02:58

* 修改记录：
    * 更新 gotil，修复xlog导致 go 1.14 以下版本报bug问题
    * 采纳 WenyXu 的意见，优化BodyMap的用法

## 版本号：Release 1.5.20

发布时间：2020/09/30 23:58

* 修改记录：
    * 微信：client 添加 DebugSwitch 开关，默认关闭，不输出 请求参数和返回参数，通过 client.DebugSwitch = gopay.DebugOn 打开
    * 支付宝：client 添加 DebugSwitch 开关，默认关闭，不输出 请求参数和返回参数，通过 client.DebugSwitch = gopay.DebugOn 打开
    * QQ：client 添加 DebugSwitch 开关，默认关闭，不输出 请求参数和返回参数，通过 client.DebugSwitch = gopay.DebugOn 打开
    * 更新 Gotil

## 版本号：Release 1.5.19

发布时间：2020/09/20 23:58

* 修改记录：
    * 微信：修复 client.ProfitSharingQuery() 接口的Bug，https://github.com/iGoogle-ink/gopay/issues/68
    * 微信：优化 client.doProdPost()
    * 支付宝：优化 client.doAliPay()
    * 微信：项目文件区分改动，开放平台接口和微信公众号区分
    * 微信：替换 wechat.GetAppLoginAccessToken() = > wechat.GetOauth2AccessToken()
    * 微信：替换 wechat.RefreshAppLoginAccessToken() = > wechat.RefreshOauth2AccessToken()
    * 微信：替换 wechat.GetUserInfoOpen() = > wechat.GetOauth2UserInfo()
    * 微信：替换 wechat.GetUserInfo() = > wechat.GetPublicUserInfo()
    * 微信：新增 wechat.CheckOauth2AccessToken() 检验授权凭证（access_token）是否有效
      (10) 微信：新增 wechat.GetPublicUserInfoBatch() 批量获取用户基本信息（微信公众号）
      (11) 微信：新增 client.SendCashRed() 发放现金红包
      (12) 微信：新增 client.SendGroupCashRed() 发放现金裂变红包
      (13) 微信：新增 client.SendAppletRed() 发放小程序红包
      (14) 微信：新增 client.QueryRedRecord() 查询红包记录
      (15) QQ：新增 client.SendCashRed() 创建现金红包，（未经测试，有条件的帮忙测一下吧，有问题提PR）
      (16) QQ：新增 client.DownloadRedListFile() 对账单下载，（未经测试，有条件的帮忙测一下吧，有问题提PR）
      (17) QQ：新增 client.QueryRedInfo() 查询红包详情，（未经测试，有条件的帮忙测一下吧，有问题提PR）

## 版本号：Release 1.5.18

发布时间：2020/08/29 18:30

* 修改记录：
    * 微信：修复 client.AddCertFilePath() 无效的Bug
    * QQ：修复 client.AddCertFilePath() 无效的Bug
    * Gotil：升级 gotil 到 v1.0.7-beta2 版本
    * 支付宝：OpenAuthTokenAppResponse 结构体中 ExpiresIn、ReExpiresIn
      字段改为int64（有用户反馈返回的是int类型，但文档写的是string），如果此处有问题，请立马联系改回去。

## 版本号：Release 1.5.17

发布时间：2020/08/23 15:30

* 修改记录：
    * 微信：Response model 增加字段
    * ReadMe：修改部分遗留未更改的文档内容
    * 支付宝：添加证书由只支持证书路径，改为支持证书路径或者这书Byte数组
    * 支付宝：修复SystemOauthToken()方法未添加 AppCertSN 和 AliPayRootCertSN 的问题

## 版本号：Release 1.5.16

发布时间：2020/07/29 18:30

* 修改记录：
    * 微信：新增公共方法：wechat.GetUserInfoOpen()，微信开放平台：获取用户个人信息(UnionID机制)
    * Gotil：升级 gotil 到 v1.0.4 版本
    * 微信：新增ReadMe说明，微信支付下单等操作可用沙箱环境测试是否成功，但真正支付时，请使用正式环境，isProd = true，不然会报错

## 版本号：Release 1.5.15

发布时间：2020/07/09 18:30

* 修改记录：
    * 微信：新增client方法：client.ProfitSharing()，请求单次分账
    * 微信：新增client方法：client.MultiProfitSharing()，请求多次分账
    * 微信：新增client方法：client.ProfitSharingQuery()，查询分账结果
    * 微信：新增client方法：client.ProfitSharingAddReceiver()，添加分账接收方
    * 微信：新增client方法：client.ProfitSharingRemoveReceiver()，删除分账接收方
    * 微信：新增client方法：client.ProfitSharingFinish()，完结分账
    * 微信：新增client方法：client.ProfitSharingReturn()，分账回退
    * 微信：新增client方法：client.ProfitSharingReturnQuery()，分账回退结果查询
    * 微信：新增client方法：client.PayBank()，企业付款到银行卡API
      (10) 微信：新增client方法：client.QueryBank()，查询企业付款到银行卡API
      (11) 微信：新增client方法：client.GetRSAPublicKey()，获取RSA加密公钥API
      (12) 微信：修改client方法名：client.PostRequest() -> client.PostWeChatAPISelf()
      (13) QQ：修改client方法名：client.PostRequest() -> client.PostQQAPISelf()
      (14) 说明：方法未经严格测试，还请开发者在开始使用时确认是否正常使用，有问题请提 issue

## 版本号：Release 1.5.14

发布时间：2020/06/27 3:30

* 修改记录：
    * 引入 github.com/iGoogle-ink/gotil 包
    * 替换 log 输出样式
    * 支付宝：新增client方法：client.PostAliPayAPISelf()，支付宝接口自行实现方法

## 版本号：Release 1.5.12

发布时间：2020/05/20 02:10

* 修改记录：
    * http_client：增加默认请求的超时时间 60s，增加 SetTimeout() 方法，可自定义超时时间
    * 微信：修改 申请退款、退款查询、订单查询 接口的返回结构体，增加带下标的部分字段
    * 微信：增加 申请退款、退款查询、订单查询 接口的返回值，新增了 resBm BodyMap 类型，方便接收结构体中未定义到的下标字段
    * 微信：新增client方法：client.GetTransferInfo()，查询企业退款，此方法实际暂未测试，请自行测试，有问题提issue

## 版本号：Release 1.5.11

发布时间：2020/05/13 17:15

* 修改记录：
    * 支付宝：修复rsp解析出错的问题 client.SystemOauthToken()
    * 微信：修改部分公共方法Rsp结构体参数问题，同步微信文档

## 版本号：Release 1.5.10

发布时间：2020/05/06 20:15

* 修改记录：
    * 微信：修改部分公共方法返回值结构体字段类型
    * drone fix

## 版本号：Release 1.5.9

发布时间：2020/04/25 15:32

* 修改记录：
    * 支付宝：异步验签，推荐使用 alipay.ParseNotifyToBodyMap()，解析参数后参数在Verify验签时，推荐传入参数BodyMap bm。
    * 支付宝：修改公共方法：alipay.ParseNotifyResultToBodyMap() 为 alipay.ParseNotifyToBodyMap()
    * 支付宝：修改公共方法：alipay.ParseNotifyResultByURLValues() 为 alipay.ParseNotifyByURLValues()
    * 支付宝：废弃公共方法：alipay.ParseNotifyResult()，因为异步通知有参数因为支付接口不同，返回的字段不同，无法使用结构体全部定义好
    * 支付宝：调整了部分接口的文档地址
    * 微信：修改公共方法：wechat.ParseNotifyResultToBodyMap() 为 wechat.ParseNotifyToBodyMap()
    * 微信：修改公共方法：wechat.ParseNotifyResult() 为 wechat.ParseNotify()
    * 微信：修改公告方法：wechat.ParseRefundNotifyResult() 为 wechat.ParseRefundNotify()

## 版本号：Release 1.5.8

发布时间：2020/04/18 21:32

* 修改记录：
    * 微信：新增Client方法：client.PostRequest()，向微信发送Post请求，对于本库未提供的微信API，可自行实现，通过此方法发送请求
    * 微信：微信同步返回结构体类型全部修改为string类型，验签出错的问题
    * 微信：Client方法，需要传证书的接口方法，入参类型统一改为any,无需传证书地址时，由 "" 改为 nil
    * QQ：同微信改动
    * 支付宝：model结构体参数全部修改为string类型

## 版本号：Release 1.5.7

发布时间：2020/03/25 20:32

* 修改记录：
    * 支付宝：修改 client.UserCertifyOpenQuery() 方法的返回值解析类型报错问题，官方文档类型实例有误

## 版本号：Release 1.5.6

发布时间：2020/03/06 17:32

* 修改记录：
    * 支付宝：新增Client方法：client.SetPrivateKeyType()，设置 支付宝 私钥类型，alipay.PKCS1 或 alipay.PKCS8，默认 PKCS1。
    * 支付宝：修改公共方法：alipay.GetRsaSign()，增加了私钥类型参数，并将私钥的格式化操作，移动到该方法内，传入的私钥无需事先格式化。

## 版本号：Release 1.5.5

发布时间：2020/03/05 18:32

* 修改记录：
    * 支付宝：新增Client方法：client.DataBillBalanceQuery()，支付宝商家账户当前余额查询。
    * 支付宝：新增Client方法：client.DataBillDownloadUrlQuery()，查询对账单下载地址。
    * 支付宝：开放公共方法：alipay.GetRsaSign()，获取支付宝参数签名（参数sign值）。
    * 支付宝：开放公共方法：alipay.FormatURLParam()，格式化支付宝请求URL参数。
    * 支付宝：新增公共方法：alipay.ParseNotifyResultByURLValues()，通过 url.Values 解析支付宝支付异步通知的参数到Struct。

## 版本号：Release 1.5.4

发布时间：2020/02/29 14:32

* 修改记录：
    * 支付宝：新增Client方法：client.UserInfoAuth()，用户登陆授权。（方法未测试通过，待有测试条件的同学测试一下吧）
    * 支付宝：新增公共方法：alipay.MonitorHeartbeatSyn()，验签接口。（方法未测试通过，待有测试条件的同学测试一下吧）

## 版本号：Release 1.5.3

发布时间：2020/02/19 11:32

* 修改记录：
    * 支付宝：修改公共方法：SystemOauthToken()，添加参数 signType

## 版本号：Release 1.5.2

发布时间：2020/02/14 13:32

* 修改记录：
    * 支付宝：官方单笔转账接口更新，新增Client方法：client.FundTransUniTransfer()，单笔转账接口
    * 支付宝：新增Client方法：client.FundTransCommonQuery()，转账业务单据查询接口
    * 支付宝：新增Client放大：client.FundAccountQuery()，支付宝资金账户资产查询接口
    * 支付宝：Client的方法，必选参数校验

## 版本号：Release 1.5.1

发布时间：2020/01/03 17:32

* 修改记录：
    * 由于下载包需要 /v2 的问题，替换版本号到 1.x，代码不变，只改变版本号记录

## 版本号：Release 2.0.5

发布时间：2020/01/01 22:55

* 修改记录：
    * 添加一些函数参数判空操作，避免Panic
    * 去掉不用的结构体 ReturnMessage
    * 去掉 go mod v1.4.8版本的依赖

## 版本号：Release 2.0.4

发布时间：2019/12/24 14:29

* 修改记录：
    * 支付宝：新增支付宝公钥文件验证签方法（公钥证书模式）：client.VerifySignWithCert()

## 版本号：Release 2.0.3

发布时间：2019/12/18 19:25

* 修改记录：
    * 微信：新增Client方法：client.AuthCodeToOpenId()，授权码查询OpenId（正式）
    * 微信：新增Client方法：client.Report()，交易保障
    * 微信：新增Client方法：client.EntrustPublic()，公众号纯签约（正式）
    * 微信：新增Client方法：client.EntrustAppPre()，APP纯签约-预签约接口-获取预签约ID（正式）
    * 微信：新增Client方法：client.EntrustH5()，H5纯签约（正式）
    * 微信：新增Client方法：client.EntrustPaying()，支付中签约（正式）

## 版本号：Release 2.0.2

发布时间：2019/12/13 23:25

* 修改记录：
    * 微信：删除Client方法：client.AddCertFileByte()
    * 版本限制 golang 1.13，fmt.Errorf() 使用 %w 格式化 error，1.13新特性

## 版本号：Release 2.0.1

发布时间：2019/12/13 17:20

* 修改记录：
    * 处理 go mod 包，go get github.com/iGoogle-ink/gopay/v2

## 版本号：Release 2.0.0

发布时间：2019/12/12 18:22

* 修改记录：
    * 按支付渠道模块分包大调整
    * 一大推细小改动，不一一描述了
    * 支付宝：修改公共API方法：alipay.GetCertSN()，不再支持支付宝根证书的SN获取
    * 支付宝：新增公共API方法：alipay.GetRootCertSN()，获取root证书序列号SN
    * 支付宝：新增Client方法：alipay.SetLocation()，设置时区，不设置或出错均为默认服务器时间

## 版本号：Release 1.4.8

发布时间：2019/12/11 16:40

* 修改记录：
    * 1.几 最后一个版本
    * 修复一些问题
    * 支付宝：修改公共API方法：gopay.GetCertSN()，不再支持支付宝根证书的SN获取
    * 支付宝：新增公共API方法：gopay.GetRootCertSN()，获取root证书序列号SN
    * 微信：修改公共API方法：gopay.GetWeChatSanBoxParamSign()，修复 沙箱验签出错问题

## 版本号：Release 1.4.6

发布时间：2019/12/09 18:37

* 修改记录：
    * 移除第三方http请求库，自己封装了一个请求库使用，解决不会设置 goproxy 无法下载包的问题
    * 使用中如有问题，请微信联系作者处理 或 提issue

## 版本号：Release 1.4.5

发布时间：2019/12/07 21:56

* 修改记录：
    * 支付宝：修复 公钥证书模式 下，同步返回参数接收问题，返回接收结构体增加参数 alipay_cert_sn，同步返回证书模式验签，暂时未解决
    * 支付宝：修改公共API方法：gopay.VerifyAliPaySign()，不再支持同步验签，只做异步通知验签
    * 支付宝：新增公共API方法：gopay.VerifyAliPaySyncSign()，支付宝同步返回验签
    * 支付宝：新增Client方法：client.SetAliPayPublicCertSN()，设置 支付宝公钥证书SN，通过 gopay.GetCertSN() 获取
      alipay_cert_sn
    * 支付宝：新增Client方法：client.SetAppCertSnByPath()，设置 app_cert_sn 通过应用公钥证书路径
    * 支付宝：新增Client方法：client.SetAliPayPublicCertSnByPath()，设置 alipay_cert_sn 通过 支付宝公钥证书文件路径
    * 支付宝：新增Client方法：client.SetAliPayRootCertSnByPath()，设置 alipay_root_cert_sn 通过支付宝CA根证书文件路径

## 版本号：Release 1.4.4

发布时间：2019/11/16 15:56

* 修改记录：
    * 支付宝：新增公共API方法：gopay.ParseAliPayNotifyResultToBodyMap()，解析支付宝支付异步通知的参数到BodyMap
    * 支付宝：修改公共API方法：gopay.VerifyAliPaySign()，支付宝异步验签支持传入 BodyMap
    * 微信：新增Client方法：client.AddCertFileByte()，添加微信证书 Byte 数组
    * 微信：新增Client方法：client.AddCertFilePath()，添加微信证书 Path 路径
    * 微信：微信Client需要证书的方法，如已使用client.AddCertFilePath()或client.AddCertFileByte()
      添加过证书，参数certFilePath、keyFilePath、pkcs12FilePath全传空字符串 ""，否则，3证书Path均不可空
    * BodyMap 的Set方法去掉switch判断，直接赋值
    * WeChatClient、AliPayClient 加锁
    * 修改部分小问题和部分样式

## 版本号：Release 1.4.3

发布时间：2019/11/12 01:15

* 修改记录：
    * 微信：新增公共API方法：gopay.ParseWeChatRefundNotifyResult()，解析微信退款异步通知的请求参数
    * 微信：新增公共API方法：gopay.DecryptRefundNotifyReqInfo()，解密微信退款异步通知的加密数据
    * 支付宝：修改Client方法：client.AliPayUserCertifyOpenCertify()，身份认证开始认证（获取认证链接）
    * 修改部分小问题

## 版本号：Release 1.4.2

发布时间：2019/11/11 16:43

* 修改记录：
    * 支付宝：新增Client方法：client.AliPayUserCertifyOpenInit()，身份认证初始化服务
    * 支付宝：新增Client方法：client.AliPayUserCertifyOpenCertify()，身份认证开始认证
    * 支付宝：新增Client方法：client.AliPayUserCertifyOpenQuery()，身份认证记录查询
    * 支付宝：所有方法的返回结构体下的 XxxResponse 字段，统一修改为 Response，如：
      type AliPayTradeCreateResponse struct {
      Response createResponse `json:"alipay_trade_create_response,omitempty"`
      SignData string         `json:"-"`
      Sign string         `json:"sign"`
      }
    * 支付宝：修改一些代码格式问题
    * 支付宝：client.AlipayOpenAuthTokenApp() 修改为 client.AliPayOpenAuthTokenApp()

## 版本号：Release 1.4.1

发布时间：2019/11/04 14:28

* 修改记录：
    * 支付宝：修改公共API方法：GetCertSN()，修复获取支付宝根证书获取 sn 的问题（wziww）
    * 支付宝：新增Client方法：client.SetAppCertSN()，可自行获取公钥 sn 并赋值
    * 支付宝：新增Client方法：client.SetAliPayRootCertSN()，可自行获取根证书 sn 并赋值

## 版本号：Release 1.4.0

发布时间：2019/10/10 13:51

* 修改记录：
    * AliPayNotifyRequest 结构体，新增加两个字段：method、timestamp，修复电脑网站支付，配置 return_url 支付成功后，支付宝请求该
      return_url 返回参数验签失败的问题
    * 去除支付宝老验签方法 VerifyAliPayResultSign()
    * 去除微信老验签方法 VerifyWeChatResultSign()

## 版本号：Release 1.3.9

发布时间：2019/09/30 00:01

* 修改记录：
    * 修复支付宝支付验签出错的问题！

## 版本号：Release 1.3.8

发布时间：2019/09/24 17:51

* 修改记录：
    * 代码风格修改更新

## 版本号：Release 1.3.7

发布时间：2019/09/22 11:41

* 修改记录：
    * README 增加 go mod 安装gopay的方法指导

## 版本号：Release 1.3.6

发布时间：2019/09/09 23:51

* 修改记录：
    * 新增支付宝Client方法：client.AlipayUserInfoShare() => 支付宝会员授权信息查询接口（App支付宝登录）

## 版本号：Release 1.3.6

发布时间：2019/09/05 02:55

* 修改记录：
    * 更改微信公共API方法名称：gopay.GetAccessToken() to gopay.GetWeChatAppletAccessToken() => 获取微信小程序全局唯一后台接口调用凭据
    * 更改微信公共API方法名称：gopay.GetPaidUnionId() to gopay.GetWeChatAppletPaidUnionId() => 微信小程序用户支付完成后，获取该用户的
      UnionId，无需用户授权
    * 新增微信公共API方法：gopay.GetAppWeChatLoginAccessToken() => App应用微信第三方登录，code换取access_token
    * 新增微信公共API方法：gopay.RefreshAppWeChatLoginAccessToken() => 刷新App应用微信第三方登录后，获取的 access_token

## 版本号：Release 1.3.5

发布时间：2019/09/05 02:10

* 修改记录：
    * 支付宝、微信Client 由私有改为公有

## 版本号：Release 1.3.4

发布时间：2019/09/03 19:26

* 修改记录：
    * 新增支付宝公共API方法：gopay.GetCertSN() => 获取证书SN号（app_cert_sn、alipay_root_cert_sn、alipay_cert_sn）
    * 新增支付宝Client方法：client.SetAliPayRootCertSN() => 设置支付宝根证书SN，通过 gopay.GetCertSN() 获取
    * 新增支付宝Client方法：client.SetAppCertSN() => 设置应用公钥证书SN，通过 gopay.GetCertSN() 获取
