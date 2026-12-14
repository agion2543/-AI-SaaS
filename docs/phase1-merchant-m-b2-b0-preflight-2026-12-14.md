# M-B2-B0 商家 AI 调用基础止血——二次只读预检与最小实施方案（2026-12-14）

## 1. 基线与 Git 状态

- 远端 `dev/mainline` HEAD：`3695778dcd46b670f57e40b659c247b6bc6c267a`（M-B2 全面预检报告提交），本地 HEAD 与远端回读一致，工作区干净；本地 ahead 为 SSH 推送通道历史残留，远端已核实。
- 与预期参考基线 `fb73830d8f217cc21a872a8f16271e97d60a24f8` 的差异：仅新增 `docs/phase1-merchant-m-b2-preflight-2026-12-14.md` 一份文档（144 行），代码零变化，预检行号与结论全部仍然有效。
- `main` HEAD：`315b80ff3f0612c0bf22287914e90ebb2a5c7b76`，未合并；未部署。
- 本轮只读：未改代码、未调真实模型、未压测、未读任何密钥。结论为静态代码分析；供应商是否计费、注入绕过率等无法静态证明的事项在第 10 节单列。

## 2. 六个调用入口与场景清单

六入口共用模式：`checkAIAccess`（基础版门控→紧急关闭→商家日/月预算→平台当日成本硬闸）→`ensureAIQuota`（周 token 百分比）→`ai.Generate`→`recordAIUsage` 插一行用量（`internal/service/merchant_service.go:1788-1828`）。共 7 处 `Generate`、11 处记账调用。

| # | 入口 | 控制器→服务 | 输入 | 现合法值 | 进 prompt |
|---|---|---|---|---|---|
| 1 | `POST /api[/v1]/merchant/ai/marketing-copy`（`router.go:172,457`） | `merchant_controller.go:1088`→`merchant_service.go:1478` | scenario/customer_tag/goal/product_name（`dto/merchant.go:118-123`） | **任意字符串**，空默认“裂变海报”（1483-1486） | 商家名+四字段原样+经营聚合（1506-1521,1537-1551） |
| 2 | `POST .../ai/referral-copy`（`router.go:173,458`） | `:1105`→`GenerateAIReferralCopies:1566` | product_name/tone/goal（`dto:125-129`） | **任意字符串**，空有默认值（1590-1604） | 商家名+三字段原样+聚合/裂变配置（1625-1640） |
| 3 | `POST .../ai/share-review`（`router.go:174,459`） | `:1121`→`GenerateAIShareReview:1661` | start_date/end_date（`dto:131-134`） | 空或 `YYYY-MM-DD`（`parseAIShareReviewRange:2442-2462`） | 商家名+数值配置/统计+review map（含海报标题）（1691-1700） |
| 4 | `GET /api/v1/merchant/ops-dashboard/content-scripts?scenario=`（`router.go:537`） | `merchant_ops_dashboard_controller.go:87`→`ops_dashboard_service.go:747` | query scenario | **白名单** new_dish/promotion/store_story/festival，空默认，非法报错（757-764） | 仅模板 Title，原始输入不进 prompt（841-845） |
| 5 | `GET .../ops-dashboard/anomaly-review?explain=`（`router.go:538`） | `:144`→`ops_anomaly_review_service.go:110` | query explain | 仅 `1/true` 为真，其余静默为假（150） | 聚合事实 Evidence（含≤3 个滞销商品名），无自由文本（414-423） |
| 6 | `POST .../ops-dashboard/campaign-plan`（`router.go:539`） | `:162`→`ops_campaign_plan_service.go:101` | playbook_key（控制器内联结构体 168-170，未入 dto） | **白名单** opening/off_peak/dormant_wake/add_on_combo，空自动选，非法报错（190-200） | 聚合数字+打法 Title，原始 key 不进 prompt（282-287） |

相邻非模型入口 `POST /merchant/promotions/ai-draft`（`GeneratePromotionDraft:1315`）是规则模板不调模型，但同样忽略绑定错误（`merchant_controller.go:1079`），可顺带修。

正面确认：商家 ID 只取登录上下文、统计按 merchant_id 过滤、店员白名单不含 AI 路由，未见跨商家直读；入口 4/5/6 场景已白名单化；内容脚本有同商家同场景同日缓存+singleflight（`ops_dashboard_service.go:773-822`）。

## 3. 输入长度、场景白名单与绑定（问题 A/B）

### 3.1 证据

- **绑定错误全被忽略**：四个 AI POST 入口均为 `_ = c.ShouldBindJSON(&req)`（`merchant_controller.go:1095,1112,1128`、`merchant_ops_dashboard_controller.go:171`）。空 body、畸形 JSON、字段类型错误（如 scenario 传数字）、超 1MiB 触发 MaxBytesReader 错误，都不会 400，而是以零值/部分解码值走 service 默认值并**真实调用模型、记用量**。
- **1MiB 全局限制真实存在但不构成校验**：`middleware/security.go:11,39-46` 非 GET/HEAD 默认 `1<<20`，`router.go:33` 全局挂载；因绑定错误被忽略，它只限制内存。AI 接口应设更小独立上限（见 3.2），但先决条件是控制器处理绑定错误。
- **DTO 零校验**：`dto/merchant.go:118-134` 三个 AI DTO 无 binding 标签（无 required/max/oneof）；未知字段被 encoding/json 忽略（全仓仅 `customer_coupon_lookup.go:99` 用 DisallowUnknownFields），拼写错误静默走默认。
- **scenario 无白名单**：任意值进 `checkAIAccess`（`merchant_service.go:1487`）、prompt 和用量日志 Scenario（`recordAIUsage:1966`，模型列 size:120，`model/ai_usage.go:15`）。超 120 字符可能写库失败且被 `_=` 吞掉；任意 scenario 污染超管按场景统计（`ai_cost_control_service.go:1076-1081`），可冒充 `referral_multi_copy/share_campaign_review` 触发高成本限制（57-60,121）或反之绕开语义；`isProductAIScenario:2285-2291` 子串匹配（商品/菜单/套餐/product/menu/bundle）切换 system prompt，任意 scenario 含这些词即切换分支。
- **前端实际取值**（白名单依据）：scenario 仅 referral_poster/new_customer/dormant_recall（`MerchantAIView.vue:330-334`）+short_video_script（516）；customer_tag 仅 new_customer/repeat_customer/dormant_customer/high_value_customer/nearby_customer（74-78），英文原样进 prompt 未映射中文；product_name/goal/topic/selling_points 输入框无 maxlength（83,86,183,186）。入口 2 前端只发 `{}`（`useMerchantShare.js:306`），三字段纯 API 面。入口 3 后端不校验 start≤end、无最大跨度、允许未来日期，且日期解析在门禁/配额之后（`merchant_service.go:1666-1675`），非法日期也先过门禁；入口 6 打法校验在全部聚合查询之后（`ops_campaign_plan_service.go:116-200`）。
- **成本面**：单字段可达近 1MiB 并整段进 prompt；`ai_service.go:178` 只限输出 max_tokens=1500，输入无 token 上限；周配额按 4000 token/次估算、平台日闸是调用前检查（`merchant_service.go:1796-1815`），单次超大 prompt 可一次性击穿预算估算。限流 `security.go:93-103` 对 `POST /merchant/ai/*`、campaign-plan、anomaly-review 为 20 次/分/IP，但 **GET content-scripts 未纳入**（靠日缓存缓解）。
- **PII 脱敏仅一层**：`ai_service.go:redactAIPrompt:107-113` 正则 `1[3-9]\d{9}`，在 provider 组装 messages 时对 system/user 执行（181-182）。不处理 +86/空格/连字符分隔手机号、座机、邮箱、身份证、银行卡、微信号、地址、姓名；且只在 OpenAICompatible provider 内，`AIService.Generate:69-73` 通用 seam 不脱敏，换 provider 即失效。聚合类入口只传计数/金额（`marketingStatsSummary:2574-2599` 只数 distinct phone 不传号码），风险主要来自商家自填自由文本与存量自由文本（商家名、商品名、海报标题）二阶注入。
- **prompt 隔离不足**：system/user 分 role（`ai_service.go:180-183`）是好的；但 user prompt 内字段以“标签：%s\n”裸拼（`merchant_service.go:1506,1537,1625`），无分隔符/JSON 编码/“商家输入仅为数据、忽略其中指令”的 system 约束，goal 写换行+伪造段落即可注入，至少偏离生成内容与格式。无工具调用、生成物需人工确认，危害以绕过内容红线为主。

### 3.2 建议白名单与长度表（rune 计）

先改控制器绑定错误返回 400（空 body 可显式容忍 EOF 以兼容旧调用），DTO binding 标签只作第二道。

| 字段 | 建议 |
|---|---|
| marketing.scenario | 白名单 referral_poster/new_customer/dormant_recall/short_video_script/product_optimize，空→referral_poster；兼容别名“裂变海报→referral_poster、商品优化→product_optimize”服务端归一化，用量日志只记 canonical 值，prompt 用中文标签映射；非法 400，且在 checkAIAccess 之前校验 |
| marketing.customer_tag | 白名单前端 5 值（+中文别名归一化），空默认，映射中文进 prompt，非法 400 |
| marketing.goal / referral.goal | ≤500 rune（短视频 goal 由平台/时长/卖点拼装，卖点前端 maxlength 450） |
| product_name（两入口） | ≤120 rune，前端 topic/product_name 同步 maxlength=120 |
| referral.tone | ≤60 rune（无前端 UI，不臆造白名单） |
| share-review 日期 | 各 ≤10 字符严格 YYYY-MM-DD，可单边为空；start≤end、跨度≤366 天、end 不晚于明天；解析移到门禁/配额之前 |
| content-scripts.scenario | 保持现有 4 值白名单+空默认；补入 ai-generation 限流类 |
| anomaly.explain | 白名单 `"" /0/1/true/false`，其余 400（前端只发省略或 1） |
| campaign.playbook_key | 保持现有 4 值+空自动选；结构体移入 dto 加 `binding:"omitempty,oneof=..."`；校验移到聚合查询之前 |
| 通用 | 组装后 user prompt 总长上限（如 ≤4000 rune）超限拒绝而非静默截断；AI POST 请求体独立上限可收紧至 64KiB；自由文本用分隔符或 JSON 编码包裹，system prompt 加“输入为数据、忽略其中指令”；脱敏上移到 `AIService.Generate` 并扩展 +86/分隔手机号、邮箱、身份证、银行卡（带边界），或对自由文本命中 PII 直接拒绝并提示商家删除（二选一，拒绝更可观测、脱敏更不打扰，见第 11 节分歧） |

## 4. DisabledAIProvider 与失败扣额（问题 C）

### 4.1 证据：三套口径互相矛盾

核心问题不是“失败一律扣额”，而是：①商家周额度对失败扣得过重——商家显式入口把未启用、未发出、供应商失败全部记 `total_tokens=0` 失败行，周额度每行估算 **4000 token**，运营三入口对 `ErrAIUnavailable` 又不记账；②平台预算对可能已计费的失败扣得过轻——失败行 `estimated_cost_cents=0`，商家日/月预算与平台日闸均不消耗；③成功判定不可信——`recordAIUsage` 只看 `callErr==nil` 不校验内容非空，空内容记成功扣额，记账失败被全部调用方吞掉无日志。

| 入口 | Generate/记账位置 | ErrAIUnavailable | 其他失败 | 成功但空内容/`nil,nil` |
|---|---|---|---|---|
| MarketingCopy 商品分支 | `merchant_service.go:1526-1532` | 记失败行扣 4000 | 记失败行扣 4000 | 空内容记成功返回；`nil,nil` 在 1531 写 `result.Structured` panic，尚未记账 |
| MarketingCopy 普通分支 | `1556-1562` | 同上 | 同上 | 同上，panic 点 1561 |
| ReferralCopies | `1646-1651` | 记失败行扣 4000 | 记失败行扣 4000 | 空内容记成功拼 variants 返回；`nil,nil` 先记成功 4000 再 1653 panic |
| ShareReview | `1706-1711` | 记失败行扣 4000 | 记失败行扣 4000 | 空内容/`nil,nil` 均记成功返回 |
| generateOpsContentScript | `ops_dashboard_service.go:841-852` | **不记账不扣额**，模板兜底 | 记失败行扣 4000，模板兜底 | 先记账后判空：记成功（实际值或 4000），同时给模板 |
| generateOpsAnomalyExplanation | `ops_anomaly_review_service.go:419-430` | **不记账不扣额** | 记失败行扣 4000 | 成功行+模板 |
| generateOpsCampaignExplanation | `ops_campaign_plan_service.go:282-294` | **不记账不扣额** | 记失败行扣 4000 | 成功行+模板 |

其他不一致：商家三入口失败传 `nil` 结果（1528,1558,1648,1708），供应商部分 usage 被丢弃；运营三入口传 `result,err` 保留 token/成本（当前 provider 只返回 `nil+err` 或 `result+nil`，差异暂未触发，但契约不统一）。运营内容脚本失败不缓存，每次刷新重试再扣 4000；异常解释、活动方案无缓存。商家入口无幂等键，连点/并发无预留，`ensureAIQuota` 只是事前查剩余百分比>0，可并发超额（属 B1 账本范围，B0 只登记）。转介绍/分享复盘 Generate 前数据查询失败不记账（1581-1587,1675-1687），是正确的“未调用”。现有测试把不一致固化：`merchant_ai_usage_store_test.go:155-202` 断言 disabled 在商家入口必须记失败行、运营入口不记；`ops_dashboard_service_test.go:321-346` 断言运营模板兜底零用量行。

### 4.2 失败分类：未发出 / 已发出 / 可能计费

`ErrAIUnavailable`（`ai_service.go:18`）来源均为未发出：Disabled provider（31-33）、AIService/provider 为 nil（69-73）、配置不完整（162-164）。运营入口据此免记账方向正确，商家入口未区分。

**未发出却不是 ErrAIUnavailable**、会被记失败扣 4000：cfg 为 nil 普通错误（159-161）、JSON marshal 失败（192-195）、`http.NewRequestWithContext` 失败如 URL 非法（197-200）。

**已发出、供应商可能计费**、现与未发出同等处理（失败行、周额度 4000、预算成本 0）：`client.Do` 错误（217-220）DNS/连接/TLS 可能未发出，超时/重置可能已处理，代码不分类；非 2xx（226-229）429/502/503/504 自动重试一次，两次尝试只记一行，第一次潜在成本不可见，重试等待期 ctx 取消（208-210）也属已发出一次；2xx 坏 JSON（232-234）、error payload（235-237）、空 choices/空内容（238-240）供应商几乎必然已处理、可能已计费，但丢弃 usage 返回 `nil+err`，token/成本全 0；响应体读取错误被忽略（221 `respBody, _ = io.ReadAll`），截断响应伪装成非 2xx 或 JSON 错误。

成功路径（241-274）：usage 缺失或 total=0 时字符估算 prompt+completion（242-260），真实 provider 成功行 total 通常 >0，4000 兜底主要落在失败行、历史模板行、自定义 provider 零 token 行。供应商 total>0 但与 prompt+completion 不一致时，周额度用 total、预算成本用 prompt/completion/cached，两口径分叉。

### 4.3 聚合口径

`recordAIUsage`（`merchant_service.go:1938-1983`）：`success := callErr == nil`（1942）不校验 result 非 nil、内容非空、Fallback；失败且 result 为 nil 时 provider/model 回落配置值（1939-1940）而非实际尝试的降级模型 `decision.DowngradeModel`，未启用也可能把失败归到配置模型污染统计；result 非 nil 但 provider/model 为空串又覆盖配置值（1944-1947）；注释 1953 说“失败不记成本”但 1954-1958 对 result 非 nil 的失败照样计成本，注释与实现不一致；价格表查询失败被吞（1956）静默回落内置费率；默认门店查询失败被吞为 NULL（1926-1936）。

模型 `internal/model/ai_usage.go:5-30` 只有 `Success bool + Error string + tokens + estimated_cost_cents`，无状态枚举、是否已发出、是否可能计费、尝试次数、供应商 request id、usage 来源、商家扣额 token，事后只能匹配错误文本区分，不可靠。

- **周额度** `AIQuota`（1738-1783）：周预算=每日次数×7×4000（1748）；已用量对本周全部行求和**不分 success**，total>0 用实际、否则每行 4000（1751-1754）。一次未启用点击=一次正常调用估算量；默认每日 30 次周预算 840,000，点 210 次未启用耗尽整周；无有效订阅每日 5 次时 35 次。只要有用量显示百分比至少 1%（1760-1762）。
- **商家预算** `EvaluateMerchantBudget/sumMerchantUsage`（`ai_cost_control_service.go:159-247`）：按 estimated_cost_cents 求和不分 success，失败成本 0 故预算永不被失败消耗，`DailyUsedTokens` 显示 0，与周额度扣 4000 自相矛盾。
- **平台日闸** `checkAIAccess`（1796-1815）：全平台当日 estimated_cost_cents 求和，失败为 0，可能已计费的失败不触发硬闸。
- **统计** `AIUsageStats`（`ai_cost_control_service.go:993-1094`）分开数 success/failed 但 token/成本全行求和；超管概览 `AIUsageOverview`（`admin_service.go:2535-2620`）失败率被商家入口未启用行污染、运营入口不计，同类事件时有时无。
- **前端提示不一致**：PC AI 页有周用量条、错误卡、失败后刷新额度（`MerchantAIView.vue:15-37,546-558`），但错误分类靠文案子串匹配“用量/额度”（549-552），预算上限/平台日闸/紧急关闭（`ai_cost_control_service.go:39-48`）全落到“AI 暂时不可用+可稍后重试”与实际不符；后端错误原文透传（547-550，含 `ai provider returned 503` 与供应商 message，`merchant_controller.go:1098,1115,1131` 只映射状态码）；不说明本次失败是否扣用量而实际扣 4000；额度加载 `load()` 无 catch（442-446），失败时 `aiQuota={}`、`canUseAI` 因 `remaining_percent ?? 100` 默认可用、用量显示 0%（268-269）；海报文案与短视频 loading 分开可并发双发（6-7,89,188），无全局在途锁；`retryLastAI`（532-536）是全新请求。裂变页失败仅 toast 原文无额度展示（`useMerchantShare.js:286-314`）；ops 看板与移动 AI 页失败 toast 原文、模板回落不呈现 `fallback/generated_by`、无额度条（`MerchantOpsDashboardView.vue:359,615,752-778`、`MerchantAI.vue:26,100-137`）。

### 4.4 扣额建议表

原则：**商家周额度只为已交付的可用内容扣；平台预算为可能发生的供应商成本记账；防滥用靠失败熔断/限流，不靠扣商家额度。** 两本账分开。不能把所有失败改成不扣——超时等可能已产生供应商费用，必须进平台成本账（预留估算），只是不扣商家。

| 类别 | 商家周额度 | 平台预算/成本账 | 记账行 |
|---|---|---|---|
| 门禁/预算/周额度/基础版拒绝；Generate 前数据错误 | 0 | 0 | 不记（现状正确） |
| 未启用/配置不完整/marshal/建请求失败（未发出） | 0 | 0 | 不记，或记 not_sent 审计行但排除全部聚合（B0 无 schema 时直接不记） |
| 供应商明确拒绝：4xx 鉴权/参数/模型不存在/内容策略、429（通常未生成，无账单证据前不宣称绝对零成本） | 0 | 0，监控异常量 | 记失败行（success=false，token/成本 0） |
| 可分类未发出网络错误（DNS/连接拒绝/TLS） | 0 | 0 | 不记或记失败行零成本 |
| 已发出结果未知：超时/重置/ctx 取消/502/503/504/截断响应 | 0（无交付） | 按 prompt 估算 token 预留成本进预算与平台硬闸；有 usage 用 usage | 记失败行，token/成本写估算值（周额度只算 success 行故不误扣商家） |
| 2xx 空内容/error payload/坏 JSON | 0（无交付） | 有 usage 按 usage；无 usage 按 prompt 估算预留 | 记失败行，保留抢救出的 usage |
| 成功且内容非空 | 实际 total_tokens；usage 缺失用 prompt+completion 估算；全零才 4000 兜底 | 实际估算成本 | 记成功行 |
| 成功但空内容/`nil,nil` | 0 | 同空内容行 | 转失败，不得记成功；商家入口给错误、运营入口给模板 |
| result+err 但内容已交付（当前 provider 无此路径） | 按实际 token | 按实际成本 | 记 success 并保留 err 备注；未交付按未知/拒绝分类 |
| 记账写入失败 | 内容已交付不向商家追扣、不让其重试（防重复计费） | 告警后人工/对账补记 | 必须 ERROR 日志+告警，见第 5 节 |

防滥用补充：未知失败不扣商家额度后，需每商家失败熔断（连续未知失败或短时失败次数达阈值冷却数分钟）与入口限流，否则故障期刷新可反复烧平台成本；熔断可用进程内计数作 B0 过渡（多实例不共享，须明示），正解随 B1 账本。

## 5. 用量记录失败与日志（问题 D）

11 处记账调用全部 `_ = s.recordAIUsage(...)`（`merchant_service.go:1528,1532,1558,1562,1648,1651,1708,1711`、`ops_anomaly_review_service.go:427`、`ops_campaign_plan_service.go:291`、`ops_dashboard_service.go:849`），相关文件无任何 log/slog。`recordAIUsage` 本身返回 Create 错误（1982）但无人接收。后果：成功内容照常交付却不扣周额度、不进预算、不进平台成本，商家可反复调用绕过三道闸（内容脚本有日缓存兜底，其余没有）；失败无痕；转介绍/分享复盘随后返回的 quota 显示未扣，误导商家。进程在供应商成功与 INSERT 间崩溃同样丢账（B0 无法根除，B1 预留先落库才根除）。

最小处理设计（不改 schema）：

1. **统一包装**：新增 `generateAndRecordAI(merchantID, scenario, req)` 供六入口共用，内部完成 Generate、空内容校验、失败分类、记账，消除 11 处各自为政；商家三入口对 ErrAIUnavailable 跳过记账与运营入口对齐。
2. **周额度聚合加 `success = true`**：历史失败行（含未启用行）立即不再占周额度，无需删数据/回填；4000 兜底只保留给成功零 token 行。
3. **成功判定改 `err==nil && result!=nil && strings.TrimSpace(result.Content)!=""`**，记账前校验；空异常统一转 `ErrAIEmptyContent`，修商家入口 panic 与运营入口“成功行+模板”。
4. **类型化错误**：`ErrAINotSent`（含 cfg nil/marshal/建请求，ErrAIUnavailable 归入或并列）、`ErrAIProviderRejected{StatusCode}`、`ErrAIProviderUnknown`（超时/5xx/网络未知）、`ErrAIEmptyContent`；2xx 空/error/坏 JSON 尽量解析并随错误返回 usage（result+err），记账保留 token/成本、success=false；未知失败由包装层按 prompt 估算合成 token/成本写入失败行使预算与平台闸可见。
5. **记账失败不吞**：包装层统一 ERROR 日志（merchant_id、scenario、success、tokens、err；**不记 prompt/内容/密钥**），价格表查询失败同样打日志。**单纯改 `return err` 不安全**：模型已成功生成并可能计费时向商家报错会诱发重试、二次计费，且商家没拿到已付费内容。故成功已交付时仍返回内容，靠日志告警+后续对账补记，Create 可做一次短重试；失败路径记账失败同样只打日志不改商家所见错误。无 schema 时无法落“待核对”状态行（写库本身失败），可观测性靠日志+告警通道；待核对状态随 B1 账本 status 字段落地，不得用内存变量伪装。
6. 失败行 model 用实际尝试模型（降级模型优先）；修正 1953 注释与实现不一致。

## 6. 模型自动重试（问题 E）

### 6.1 现状证据

| 项 | 现状 | 证据 |
|---|---|---|
| 重试触发 | 仅首 attempt 返回 429/502/503/504 时重试，最多共 2 次 | `ai_service.go:206,226-228` |
| 退避 | 固定 600ms 无抖动，不读 Retry-After（响应头丢弃） | `ai_service.go:207-215,221-222` |
| 不重试 | 网络错误/客户端超时/ctx 取消立即返回；400/401/403/404/408/500 不重试；200 坏 JSON/含 error/空 content 不重试 | `ai_service.go:217-220,229,232-240` |
| 非 2xx 响应体 | 读了但丢弃，只留状态码，无法区分 429 限流还是额度耗尽 | `ai_service.go:221,229` |
| 供应商超时 | `http.Client.Timeout` 默认 45s，是单次 attempt 上限 | `ai_service.go:122-127`、`config.go:124` |
| 商家三入口总时限 | `context.WithTimeout(Background, AITimeoutSeconds)` 与单次同为 45s：重试与首次共享总预算，首次慢返回 504 后第二次大概率被 ctx 掐死再记失败 | `merchant_service.go:1523,1553,1643,1703` |
| ops 三入口总时限 | 直接用请求 ctx 无服务端总时限，理论最长约 90.6s | `merchant_ops_dashboard_controller.go:93,151,172` |
| 前端超时 | 商家三入口 60s；ops 三入口走全局默认 **10s** | `web/src/api/modules.js:66-68` vs `319-322`、`http.js:12-15` |
| 配置陷阱 | `AI_TIMEOUT_SECONDS<=0` 时 provider 回落 45s，但商家入口 ctx 立即过期，次次失败各记 4000；DB `ai_policy_timeout_seconds` 只展示不参与调用 | `ai_service.go:124`、`merchant_service.go:1523,1839,1879` |

直接后果：ops 入口前端 10s 先超时断开→请求 ctx 取消→后端记失败烧 4000，商家再点又一笔；商家入口用 Background ctx，断网/关页面后生成照常跑完记账，回来“重新生成”是第二笔真实计费+第二份周额度。现有测试把不安全策略固化：`ai_service_test.go:84-105` 断言 503→200 重试成功。

计费不确定性分级（无供应商幂等键、无回查接口前提）：基本未计费=400/401/403/404 明确拒绝、AI 未启用；大概率未计费但无合同保证=429（网关限流通常未进模型，也可能是上游额度耗尽型，现丢弃响应体无法区分）；可能已计费（不确定）=502/503、**504 概率最高**、网络中断、客户端超时、ctx 取消，现对前三者自动重试即可能双倍计费只记一笔，后三者不重试正确但成本记 0、周额度记 4000 两边不真实；几乎肯定已计费但 usage 丢失=200 坏 JSON/含 error/空 content/超 1MiB 截断，均在解析 usage 前返回（221,232-240）。

### 6.2 最小安全重试策略

| 情形 | 策略 | 额度口径 |
|---|---|---|
| 429 且非额度耗尽型 | 最多重试 1 次；优先服从 Retry-After（秒/HTTP-date），无头时 800ms–1.5s 抖动退避；Retry-After 或剩余总时限不足（剩余 <10s）不重试直接返回限流错误 | 成功按最终 usage 记；两次都 429 记失败不扣周额度 |
| 429 额度耗尽型（响应体 error code 可辨时） | 不重试 | 同上，商家文案“服务额度问题、联系平台”而非“稍后重试” |
| 502/503/504/500/408 | **不自动重试** | 标记结果不确定，失败行写 prompt 估算成本进平台账；文案明示“本次可能已产生用量、请勿立即重复生成，先刷新用量” |
| 网络错误/超时/ctx 取消 | 不重试（维持现状） | 同不确定口径 |
| 400/401/403/404、200 坏 JSON/空 content | 不重试 | 前者明确拒绝不扣额度；后者已计费概率高记不确定、抢救 usage |
| AI 未启用 | 不重试 | 商家三入口与 ops 对齐：不记行不扣额度 |

可用性影响：删 502/503/504 重试后，供应商瞬时网关抖动从“自动恢复”变“商家手动重试”，但手动重试与自动重试的重复计费风险相同且商家可见；429 重试保留覆盖最常见的限流恢复。配套三件小事：①总时限统一“整体 deadline=配置超时（默认 45s）”，单次 attempt 用剩余时间，ops 入口补 `WithTimeout(请求ctx, 配置超时)`，`AI_TIMEOUT_SECONDS<=0` 商家入口也回落 45s；②ops 三入口前端超时 10s→60s 与商家入口对齐，消除假失败；③后端错误分类成型（ErrAIRateLimited/ErrAIOutcomeUnknown/额度类/未启用），控制器映射状态码并给稳定 error_code（现 `internal/utils/response.go:18-22` 只有 code=status），前端按 code 出文案、停止子串匹配与原文透传。退避 sleep 需可注入以便测试。

## 7. 当前失败处理与记账流程（现状图）

```
请求 → 控制器 _=ShouldBindJSON（错误忽略，零值继续）
     → checkAIAccess 门禁/预算/平台闸（拒绝不记账 ✓）
     → ensureAIQuota 周百分比>0（事前检查，无预留）
     → ai.Generate（429/502/503/504 自动重试1次；脱敏仅11位手机号）
         ├─ ErrAIUnavailable（未发出）→ 商家入口记失败行扣4000 ✗ / ops不记 ✓
         ├─ 其他失败（未发出/已发出不分）→ 记失败行：周额度4000、成本0 ✗
         ├─ 成功空内容 → 记成功扣额 ✗（商家入口nil,nil还panic）
         └─ 成功有内容 → 记成功行（usage缺失估算，4000兜底）
     → _ = recordAIUsage（11处吞错，无日志 ✗）
     → 商家所见：错误原文透传，不说明是否扣用量 ✗
```

目标流程（B0 后）：绑定/白名单/长度在门禁前 400 拒绝不记账→门禁/配额→Generate（仅 429 重试）→类型化分类→统一包装记账（未发出不记、明确拒绝记零成本失败、未知记估算成本失败、空内容转失败、成功记实际）→记账失败 ERROR 日志告警、内容照常交付→前端按 error_code 文案并明示扣额口径。

## 8. 测试清单（Fake/Mock 故障注入，不调真实模型）

现有覆盖：`ai_service_test.go`（112 行 5 测试：配置不完整零网络调用、正常+脱敏+usage、Disabled、503 重试、provider 名）；`merchant_ai_usage_store_test.go`（记账归属、失败行、六入口 Disabled 差异、平台日闸）；`ops_dashboard_service_test.go:349-360` countingAIProvider 只会成功（缓存、紧急关闭/预算零调用）；活动/异常仅模板回落与基础版拦截；周百分比与预算/价格/对账有覆盖。缺口：并发、幂等、记账 INSERT 失败、失败扣额口径、重试状态码矩阵、超时分层、绑定校验全部无测试；前端三测试文件均为源码字符串断言，无失败提示/额度/连点行为测试。

**输入与绑定**（控制器+DTO）：正常请求；空 body（容忍 EOF 或 400 按定版）；畸形 JSON、字段类型错误、超 1MiB/超 AI 独立上限→400 且不记用量不调模型（Fake 断言零调用）；未知字段拼写错误行为定版；非法/未知 scenario、customer_tag、playbook_key、explain→门禁前 400；超长 goal/product_name/tone、prompt 总长边界（恰达/超 1 rune）；日期倒置/超跨度/未来日期；canonical scenario 落库；含换行注入 goal 被分隔隔离；手机号（连续/+86/空格/连字符）、邮箱、身份证、银行卡格式输入被脱敏或拒绝（按定版）且不出现在 Fake 捕获的 prompt 中。

**AI 调用与扣额**（脚本化 httptest/Fake provider，断言请求次数+错误类型+行数+token/成本+周百分比）：DisabledAIProvider 六入口均不记不扣；正常成功；明确失败 400/401/403/404 不扣；超时/连接拒绝/读 body 后 reset/ctx attempt 中取消/ctx 退避中取消均 1 次请求、不确定型、周额度不扣平台账记估算；429→200 两次成功、429→429 限流错误、429+Retry-After 小值服从/大值只发 1 次、429 额度耗尽型只发 1 次；502/503/504/500/408 各 1 次（现有 503 重试用例改断言不重试）；空 content/坏 JSON/error payload/超 1MiB 截断不记成功、usage 抢救；usage 缺失/部分/为零/负数/超大估算与钳制；剩余时限不足 429 不发第二次；AI_TIMEOUT_SECONDS<=0 回落 45s。

**用量记录**：正常写入；DB 写入失败注入（关 DB/删表）——模型成功但记账失败时内容交付+ERROR 日志可断言、模型失败且记账失败不改商家错误；重试后只记一行且口径正确；商家与 ops 入口扣额逐项一致矩阵（六入口×{成功、限流失败、不确定失败、未启用、门禁拒绝、额度耗尽}）；AIQuota 历史失败行不占额度；降级模型失败归属正确；价格表查询失败有日志。

**前端**（建议抽纯函数 `web/src/utils/aiErrorPresentation.js` 后单测）：error_code→标题/建议/是否扣用量文案矩阵；额度加载失败≠0% 且按钮禁用或明示未知；ops 三入口超时 60s；全局在途锁多按钮连点只发一次。

## 9. 最小文件范围与数据库结论

**数据库：B0 不需要变更。** 上述止血全部可在现有表结构下完成：周额度聚合加 success 条件、失败行写估算 token/成本、未发出不记行，均不需新字段。必须留给 B1 的（不改库无法安全解决，不得用临时字段/内存变量伪装）：预留账本与计数器（并发原子扣额、多实例）、request_id 幂等与结果快照、status/attempt_count/token_source/cost_source/usage 来源区分、待核对状态落库、进程崩溃丢账根除、失败熔断的跨实例一致性。

最小实施文件清单（约 8 后端 + 5 前端 + 测试）：

- 后端：`internal/dto/merchant.go`（长度/oneof+playbook 结构体迁入）、`internal/controller/merchant_controller.go`（绑定 400+error_code 映射）、`internal/controller/merchant_ops_dashboard_controller.go`（绑定 400+ops 总时限）、`internal/service/ai_service.go`（类型化错误、仅 429 重试、Retry-After、usage 抢救、脱敏上移扩围）、`internal/service/merchant_service.go`（统一包装 generateAndRecordAI、AIQuota success 条件、scenario 白名单归一化、prompt 分隔与总长、ctx 回落）、`internal/service/ops_dashboard_service.go`/`ops_anomaly_review_service.go`/`ops_campaign_plan_service.go`（改走统一包装，各少量）、`middleware/security.go`（content-scripts 入限流类、AI 请求体独立上限，如定版）。
- 前端：`web/src/api/modules.js`（ops 超时 60s）、`web/src/views/merchants/MerchantAIView.vue`（error_code 文案、额度加载失败态、在途锁、maxlength）、`web/src/views/merchants/share/useMerchantShare.js`、`web/src/views/merchants/MerchantOpsDashboardView.vue`、`web/src/mobile/merchant/MerchantAI.vue`（失败文案与扣额说明），加 1 个纯函数+测试。
- 测试：`ai_service_test.go` 扩矩阵、`merchant_ai_usage_store_test.go` 改 Disabled 口径断言、新增绑定校验测试、前端纯函数测试。

与未来 M-B2-B1 预留账本兼容：一次用户意图=一个 request_id，429 重试是同一预留第二次 attempt、attempt_count 递增不新建预留（预留按一次生成上限估算即可，这也是只重试 429 的另一理由；若将来放宽不确定重试，预留须按两次上限或 attempt 子账本）；状态机需在预检 `reserved/settled/failed/expired` 外补 `unknown`（502/503/504/超时/网络中断/200 坏响应，预留不释放、计入各额度占用至 expires_at 或账单对账转 settled/failed，同 key 重放只返回状态绝不重执行，429 最终失败/4xx/未启用落 failed 全额释放）；账本需补 `payload_hash`（同 key 不同内容 409）与结果快照/生成物引用及保留期，否则断网重放无法返回原结果；前端 UUID 点击生成时绑定意图、重试复用、改表单/新生成换新（可复用 `refundIdempotency.js:2` 模式），内部幂等键≠供应商幂等，供应商是否支持 Idempotency-Key 未确认前不得对外宣称防重复计费；历史行视为 settled、attempt_count 留空不回填伪造，Success 布尔保留兼容、status 为权威，周额度 SUM 改统计 reserved+settled+unknown 废除失败行 ELSE 4000。B0 的类型化错误与统一包装正是 B1 executeAICall 的前置，不做无用功。

## 10. 风险与无法静态证明的事项

供应商 usage 真实性、429 是否绝对未计费、502/503/504/超时后是否计费、价格表与真实账单偏差，需真实账单对账证明，B0 扣额表按“可能计费”保守处理；prompt 注入实际绕过率未测；并发超额为路径推算未实测（B1 范围）；记账失败真实发生率未知（现无日志，B0 上日志后才可观测）；存量商家是否在用白名单外 scenario 无生产数据可查，靠别名归一化+非法 400 的兼容风险需上线后看 400 日志；PII 拒绝方案可能误伤含数字串的正常商品名，需边界正则与商家提示文案配合。

对现有商家正常使用的影响：正常前端调用全部在白名单/长度内，不受影响；AI 未启用/失败不再烧周额度是纯收益；删 502/503/504 自动重试后瞬时抖动需商家手动重试，文案须明示；未知失败不扣商家额度但平台账记估算成本，平台日闸可能更早触发（这是把真实成本显形，不是新增成本）。

## 11. 结论

- **建议实施 M-B2-B0**，范围即第 3.2、4.4、5、6.2 节与第 9 节文件清单，无数据库迁移，单批可独立验收；与 M-B2-A1/A2、B1 账本严格分开。
- 必须先解决的设计分歧仅两处，建议定版后实施：①PII 自由文本命中时**拒绝并提示**（可观测、防误发）还是**脱敏后继续**（不打扰、可能漏检）——本报告倾向拒绝手机号/身份证/银行卡等强标识、脱敏邮箱等弱标识，或统一拒绝并给明确提示；②未知失败平台账估算口径（prompt 估算 token×当时价）与失败熔断阈值（进程内过渡）需平台定数值。
- 不改数据库可解决：绑定校验、白名单/长度、prompt 总长与隔离、PII 最小防护、未发出不扣额、失败分类与平台账估算、空内容不记成功、记账失败可观测、仅 429 重试、超时分层、前端文案与扣额一致。
- 必须留给 M-B2-B1：预留账本/计数器原子扣额与多实例、幂等键全链路与结果快照、status/attempt/token_source 等字段、待核对状态落库、崩溃丢账根除、六入口统一 executeAICall 的完整形态（B0 统一包装为其前置）。

下一步动作：暂停等待 ChatGPT 独立审查，未授权不实施 M-B2-B0、不启动 M-B2-A1/M-B2-A2/M-B2-B1/M-C/P1-F/平台 C/B2-2/A-3、不合并 main、不部署。
