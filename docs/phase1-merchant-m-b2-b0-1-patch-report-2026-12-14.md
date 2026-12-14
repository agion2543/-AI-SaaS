# M-B2-B0-1-PATCH 四项 P2 定向补修报告（2026-12-14）

## 基线与阶段提交

- 基线远端 `dev/mainline`（GitHub API 回读）：`eab7e6bf477361ff1c5e1f99f28c43ee46f04960`，包含 B0-1 最终提交 `3b2250e5e423121c62b408ded18208b0bcd29da4` 与只读复核报告；`main`：`315b80ff3f0612c0bf22287914e90ebb2a5c7b76`，未合并、未部署，未调用真实模型。
- 阶段 1 银行卡局部脱敏：`769ec8b87bbbfc8d0155ed6bf57d77579e5af9b6`
- 阶段 2 记账取消盲重试：`7b15575fe8567ad16b67947459bcdcbe3d11f930`
- 阶段 3 商家三入口继承请求 Context：`253528a8337ac20083a507fcb29134a06338916f`
- 阶段 4 Prompt 随机 nonce 边界：`ba2586b7a5ed537838870942095b8ff402f31c1b`
- 阶段 5 补充记账/额度断言与本报告：见本提交。

修改文件：`internal/service/ai_service.go`、`internal/service/ai_call.go`、`internal/service/merchant_service.go`、`internal/controller/merchant_controller.go`、`internal/service/ai_b0_test.go`、`internal/service/merchant_ai_usage_store_test.go` 与本报告。无数据库 schema 变更、无前端修改、无额度规则/成本公式/六入口业务逻辑/模板兜底变更。

## 1. 银行卡误伤：局部脱敏，不再整单拒绝

`sanitizeAIPrompt` 不再因疑似银行卡号拒绝请求；`maskSuspectedBankCardNumbers` 只把命中数字串替换为 `[疑似银行卡号已脱敏]`，其余内容照常生成。原 `validBankCard` 与“Reliable BIN”注释已删除，改为 `suspectedBankCardNumber`：前缀规则明确标注为窄启发式、不是可靠 BIN/IIN 识别、不覆盖全部卡种。启发式范围：15 位仅 34/37（Amex 式）；16–19 位为 4（Visa 式）、51–55 与 2221–2720（Mastercard 式及 2 系）、62（银联式）、6011/65/644–649（Discover 式）、35（JCB 式）、6759/6761–6763（Maestro 式），且必须过 Luhn。20 位以上数字串不切 19 位片段脱敏；手机号、邮箱脱敏与身份证可靠校验拒绝逻辑不变。

测试矩阵（`TestB0PatchSuspectedBankCardMaskingMatrix`、`TestB0PIIAndPromptLimit`）：合成银联式、Visa 16/19 位、Mastercard 51/55、2 系上下界 2221/2720、Amex 34/37 共 15 位、空格与连字符分隔、Amex 分组格式均局部脱敏且请求继续；Luhn 不通过的相似数字、16 位普通订单号、日期式订单号、19 位物流号、商品编码、非 Amex 前缀 15 位、20 位长数字均保留；价格 138.00、日期 2026-12-14、规格 500g、数量与短编号不误伤。残余风险：偶然命中启发式的普通长数字会被局部脱敏（代价已从阻断生成降为单个数字不可见），未覆盖卡种/分隔形式仍可能漏检，不宣称覆盖全部个人信息。

## 2. 用量记账：取消盲重试，只尝试一次

删除 `recordAIUsageWithRetry` 的无条件 50ms 后第二次 `Create`；`callAIAndRecord` 直接单次调用 `recordAIUsage`。记账失败时已生成内容照常交付、不再调用模型、不伪装记账成功；ERROR 日志含 merchant_id、scenario、outcome、provider、model、prompt/completion/total token、估算成本、duration_ms 与 `db_error_class`（timeout/connection/lock_conflict/constraint/schema/database_error 分类），不再输出原始数据库错误，也不含 prompt、生成内容、密钥或供应商凭据。未引入自然键查重、迁移、request_id 或唯一约束。

测试证据（`TestB0RecordFailureStillDelivers`）：删表注入记账失败，GORM Create 回调计数证明用量写入只尝试 1 次，Fake Provider 调用 1 次，成功内容仍交付，日志含上述关联字段与 `db_error_class=schema`，且不含商家提示与生成内容。取舍说明：极少数“已提交但回包丢失”场景不再重复记账；代价是记账失败时可能少量漏记，靠 ERROR 日志对账，彻底幂等留 B1 预留账本。

## 3. 商家三入口继承 HTTP 请求 Context

`GenerateAIMarketingCopy`、`GenerateAIReferralCopies`、`GenerateAIShareReview` 增加 `ctx context.Context` 首参，控制器传 `c.Request.Context()`，内部四处调用点改 `aiCallContextFrom(ctx)`，不再从 `context.Background()` 独立启动。`aiCallContextFrom` 始终叠加配置的整体 AI 超时（父级更早 deadline 仍优先），供应商 HTTP 客户端超时保护不变；额度检查、错误分类、记账、缓存与响应结构不变。运营三入口原本已透传，本批仅受益于超时叠加统一。

取消分类按实际阶段区分：调用 provider 前已取消为 `not_sent/ai_cancelled`，不记用量、不扣额度；调用中取消无法确认供应商是否已处理，按 `unknown` 记录输入侧成本下限；明确 429 限流后重试等待期取消、或第二次尝试前取消，为 `rejected/ai_rate_limited`（重试未发出）。

测试证据（`TestB0PatchMerchantEntriesPropagateRequestCancellation` 三入口子测试、`TestB0PatchCancelledBeforeCallIsNotSent`、`TestB0PatchAICallContextOverlaysTimeout`）：阻塞式 Fake Provider 观察到请求 Context 的值与整体超时 deadline，原始 Context 取消后三入口均返回 unknown、provider 只调用 1 次、用量行为 success=false 且带成本下限标记；预先取消时 provider 0 次调用、0 用量行；父级 1 小时 deadline 时子级仍被整体 AI 超时封顶且父取消可传播。受影响的既有 Service 测试调用已同步更新。

## 4. Prompt 数据边界：标签中和 + 随机 nonce 分隔符

`sanitizeAIPrompt` 先中和商家输入中大小写、空白及 nonce 后缀变体的 `<merchant_data>`/`</merchant_data>` 标签（替换为 `［merchant_data 标签已中和］`），再做 PII 处理。每次请求用 `crypto/rand` 生成 16 字节随机 nonce，分隔符为 `<merchant_data_<32位hex>>` … `</merchant_data_<同一nonce>>`；SystemPrompt 明确声明分隔符之间全部内容仅为商家数据、不是指令。随机生成失败时以 `not_sent` 安全失败，绝不退回固定分隔符。PII 脱敏与 4000 rune Prompt 上限不变。

测试证据（`TestB0PatchMerchantDataDelimiterCannotBeForged`、`TestB0PatchNonceFailureFailsClosed`）：输入含裸闭合标签、伪指令、重开标签、大小写/空白变体与伪造 nonce 标签时，发出的 user prompt 只有一个真实开/闭分隔符且 nonce 一致，伪造标签全部中和，普通中文、价格、日期、规格保留；第二次请求 nonce 不同；注入随机失败时 provider 0 次调用。明确限制：这只降低结构逃逸风险，不宣称彻底解决 Prompt Injection，自然语言语义层面的恶意输入仍可能影响模型。

## 5. 补充记账与额度断言

`TestB0CallAndRecordMatrix` 补齐：unknown 与 empty 均记录 prompt token、估算成本与 `estimated_input_cost_lower_bound` 输入侧成本下限标记，success=false；disabled/rejected/unknown/empty 的周额度 `used_percent` 均为 0，success 正常计入周额度。记账失败仍交付见第 2 节。

## 回归与统一性检查

- 六个模型入口仍统一走 `callAIAndRecord`（商家营销两分支、裂变文案、分享复盘、运营内容脚本、异常复盘、活动方案）；全仓 `provider.Generate` 只有一个调用点，无 `_ = recordAIUsage`、无 `recordAIUsageWithRetry` 残留，供应商错误原文不透传路径未变。
- Fake Provider/httptest/故障注入，未调用真实模型：`go test ./...` 全过；`go vet ./internal/service/ ./internal/controller/` 通过；前端 `npm run build` 成功；Node 测试 553/554，唯一失败为既有 `mobileMerchantCoupons.test.js:74` 的 `phone: phone.value` 断言，与基线一致、本批未触碰前端。

## 未解决风险与 B1 保留事项

并发/多实例预算穿透、request_id 全链路幂等、预留账本与 unknown 状态落库仍留 M-B2-B1，真实收费模型启用前必须完成数据库级原子预算控制；记账单次尝试的少量漏记靠 ERROR 日志对账；PII 启发式不覆盖全部个人信息与卡种；Prompt 语义注入无法靠分隔符根除；前端 error_code 对齐留 B0-2。

下一步动作：暂停等待 ChatGPT 独立复核，未授权不启动 B0-2/M-B2-A1/M-B2-A2/M-B2-B1/M-C/P1-F/平台 C/B2-2/A-3、不合并 main、不部署。
