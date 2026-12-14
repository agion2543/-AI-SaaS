# M-B2 商家 AI 可信度与成本控制——只读预检与分批实施规划（2026-12-14）

## 1. 基线与 Git 状态

- 远端 `dev/mainline` HEAD：`fb73830d8f217cc21a872a8f16271e97d60a24f8`（M-B1 pending 补修），本地 HEAD 与远端回读一致，工作区干净；本地 ahead 为 SSH 推送通道历史残留，远端已核实。
- `main` HEAD：`315b80ff3f0612c0bf22287914e90ebb2a5c7b76`，未合并；未部署。
- 本轮只读：未改代码、未调真实模型、未压测、未读任何密钥。结论为静态代码分析，超额量化为按代码路径推算，非实测。
- 架构现状：Go（`go.mod` 以仓库为准）+ Gin + GORM + MySQL 8；Vue3 + Element Plus；AI 为 OpenAI-compatible adapter（`internal/service/ai_service.go`），未完整配置时 DisabledAIProvider fail-closed（`ai_service.go:30-61`）。

## 2. AI 业务调用链

六个商家 AI 生成入口共用同一模式：`checkAIAccess`（基础版门控 → 紧急关闭 → 商家日/月预算 → 平台当日成本硬闸）→ `ensureAIQuota`（周 token 百分比）→ `ai.Generate` → `recordAIUsage` 插一行用量。

| 入口 | 位置 | 场景 |
|---|---|---|
| 营销/商品文案 | `merchant_service.go:1478` GenerateAIMarketingCopy | scenario 自由文本 |
| 裂变三套文案 | `merchant_service.go:1566` GenerateAIReferralCopies | referral_multi_copy |
| 裂变复盘 | `merchant_service.go:1661` GenerateAIShareReview | share_campaign_review |
| 内容脚本 | `ops_dashboard_service.go:830` | ops_content_script（有日缓存+singleflight） |
| 异常解释 | `ops_anomaly_review_service.go:403` | 规则结论+模型解释，模板兜底 |
| 活动方案 | `ops_campaign_plan_service.go:270` | playbook 白名单+模型解释 |

另有规则型 `/ai/insights`（`admin_service.go:1579` GenerateMerchantInsights，`engine: order_rule_based_v2`，非模型调用）与规则建议生成 `GenerateOpsSuggestions`（`ops_dashboard_service.go:878`），商家端均以 AI 名义呈现。

做得好的部分先确认：`OpsAnalytics`（`ops_analytics_unified.go:118`）L1/L2/L0、R1/R1-M/R1-U 证据分级且 L3/R2 未接入返回 null 不写 0；同环比上一周期为 0 不算百分比（`ops_dashboard_service.go:236`）；异常复盘逐项标“系统记录/规则统计”、可能原因标规则推断、模板兜底有标注字段（`ops_anomaly_review_service.go:110,403`）；`AIResult` 的 provider/model/token/成本/fallback 全 `json:"-"` 不暴露商家（`ai_service.go:86-98`），商家只见周用量百分比；实际供应商账单与估算成本分开（超管手工 `AIVendorBill`）；模型不可由商家指定；生成类 merchantID 全取 JWT 上下文、统计全按 merchant_id 过滤，店员白名单不含 AI 路由（`middleware/auth.go:98-104`），未见跨商家直读。

## 3. M-B2-A：AI 可信度与数据质量

### P1-A1 统计失败当 0，多处吞 error

- `marketingStatsSummary`（`merchant_service.go:2574`）四条查询全不查 `.Error`，失败即 0 后照常喂模型生成方案。
- `StatsByMerchant`（`share_service.go:463`）477–481 行五条聚合不查 error；`merchantOrderStats`（`admin_service.go:1756`）忽略 Scan error、`hotProducts`（`admin_service.go:1785`）失败返回空数组；`monthlyDetail`（`ops_monthly_detail.go:70`）全部查询忽略 error，失败呈现整月 0；`MonthlyReview`（`ops_platform_monthly.go:271`）298–302 行计数忽略 error。
- `GenerateOpsSuggestions`（`ops_dashboard_service.go:878`）商品体检/沉睡/复盘查询失败一律静默跳过，全失败时误报“数据不足：未生成建议”（960 行），把系统故障说成商家没数据。

### P1-A2 传模型口径缺失/错位，输出无数字回校验

- 营销/裂变文案把 `map[string]interface{}` 用 `%v` 原样塞 prompt（`merchant_service.go:1478,1566`）：`trade_amount/refund_amount` 是分、无单位、无周期（全历史累计）、无 L2/L0 与 R1-M/R1-U 分级；`customer_count` 还含未付款订单手机号（2589–2592 行无有效交易条件）。模型易把分读成元、累计读成近期。
- 裂变复盘 prompt 不含起止日期，金额 `formatFen` 无单位，`review` map 内 `avg_conversion_amount` 又是原始分、比率 0–1 小数，同一 prompt 两种单位（`merchant_service.go:1661`）。
- 活动方案把全时段未用/已用券数、当前沉睡人数统一冠以“本店近30天”（`ops_campaign_plan_service.go:270`）；异常解释把“当前待核对积压”放进“近30天汇总”（`ops_anomaly_review_service.go:403`）。
- 模型输出无任何数字回校验（`ai_service.go:158`，temperature 0.7），编造数字可直接到商家。

### P1-A3 无数据/小样本仍生成强结论

- 营销/裂变/复盘/活动方案均无数据量门槛：0 订单也生成方案；活动方案客单为 0 时仍按地板值给“满¥30减¥5”且称“按近30天客单推算”（`ops_campaign_plan_service.go:193-209,241`）。
- 裂变决策（`merchant_service.go:2464`）转化率≥15% 且核销率≥20% 即“建议加大投放”，无最小样本（扫码1/转化1/发券1/用券1 即触发）；过期率、核销率阈值同样无下限。
- 商品体检（`ops_dashboard_service.go:412`）：全店只卖 1 件该商品即“畅销、重点主推”；新上架 1 天 0 销量即“未动销、考虑下架”（不看上架时长/曝光）；30 天卖 3 件标“销量平稳”。
- AI 洞察（`admin_service.go:1579`）：1 条线索成交即转化率 100%“表现不错”，1 单关闭即“取消率偏高”，同一商品可同时进 hot 与 slow 两榜、同时收到相反建议。异常复盘退款率≥10% 即 high（`ops_anomaly_review_service.go:213`），1 笔小额退款可触发。前端体检 Top3（`web/src/utils/opsDashboard.js:279`）订单 2→1 即 -50% 标 high，同源问题计“发现 3 项”。建议效果复盘（`ops_anomaly_review_service.go:324`）净额多 1 分即“improved”。

### P1-A4 结论与真实数据不对应

- 洞察 `customer_summary` 只统计按金额排序前 8 名顾客（`admin_service.go:1599,1734`），却以全量口径触发召回/高价值建议；订单统计全时段，文案却说“近期取消订单占比较高”（1679 行）。
- 月度复盘把当前沉睡人数、待确认单数、活动数混入任意历史月份结论（`ops_platform_monthly.go:298-302,330-338`）；本月未过完即与上月整月比环比且不标注；活动数按 `status='active'` 统计而实际状态是 `published`（`repository/promotion_repository.go:48`），恒为 0、恒触发“暂无进行中活动”，`monthlyDetail` 日历同错（`ops_monthly_detail.go:140`）。
- 活动方案订单≥30 即选“淡时引流”但无时段数据支撑（`ops_campaign_plan_service.go:185`）；裂变统计按海报创建时间筛 cohort 却汇总终身计数器、与券 cohort 混算转化率，转化金额退款不回冲（`share_service.go:392,470-492`）；商品体检金额为明细毛额、退款不回冲且未披露。

### P2-A5 证据标注不一致、历史建议不过期

- `/ai/insights` 实为规则引擎，返回无 source/周期/样本量/生成时间；营销结构化分段无事实/推断标记；通用免责不替代逐条证据。
- 文案类响应只有 content/structured/quota，无数据来源、周期、样本量、生成时间、规则/模型标识；referral 解析不足 3 段时静默换模板文案（`merchant_service.go:2307-2310`）仍报“AI 文案已生成”，模板冒充模型。
- ops 类后端标注齐全（`generated_by/fallback/source`、`as_of_date/window_days/facts.source`），但 PC/移动 UI 一处未呈现（`MerchantOpsDashboardView.vue:324-335,359,383-386`、`MerchantAI.vue:27,68-72`），模板兜底与模型解释商家分不清。
- 建议表无过期字段（`model/announcements_maintenance.go:151`），pending 永久可执行，证据周期是相对表述“近30天/当前分层”（`ops_dashboard_service.go:922,936`），无过期徽标；沉睡建议标题含人数、去重按标题，人数变化即重复生成多条 pending；活动复盘取“最新一条”无时效上限（946 行）。体检刷新失败保留旧数据继续出结论（`MerchantOpsDashboardView.vue:764-792`）。
- AI 页改表单后旧结果仍挂着且 `structuredOutput` 按当前 scenario 重算标签（`MerchantAIView.vue:294-296`），可张冠李戴；无生成时间戳。

### P3

裂变复盘日期用 `time.Local` 非北京时间、不校验起止顺序与范围（`merchant_service.go:2442`）；`ratioFloat` 分母 0 返回 0 而非“数据不足”；洞察 `conversion_rate` 无样本为 0 与真实 0% 不可区分；同一生成多入口（AI 页四处触发同一 marketing-copy、短视频两套生成器、活动方案 PC/移动各一份），`runCurrentScenario` 不把 route scenario 写回表单（`MerchantAIView.vue:562-568`），从入口进来实际按旧场景生成。

## 4. M-B2-B：AI 额度、成本与并发安全

核心问题：**没有“预留/扣减”实体**。全是事前 SUM 检查 → 调模型（最长约 45s）→ 事后插一行用量，检查与记账不原子、无行锁、无幂等键，在途调用对所有额度不可见。

### 口径现状

| 维度 | 实际口径 | 证据 |
|---|---|---|
| 请求数 | 用量表行数；门禁拒绝不记行；供应商内重试 2 次记 1 行；商家三入口 AI 未启用也记失败行，ops 三入口不记 | `merchant_service.go:1528` vs `ops_dashboard_service.go:846-849` |
| 成功 | `callErr==nil` 即成功，不校验内容；ops 空内容也先记 success=true 再回落模板 | `merchant_service.go:1942`；`ops_dashboard_service.go:849-851` |
| token 实际/估算 | 供应商 usage 有值用实际，缺失/0/负按 `runes/2` 估算；**库里无来源标记不可区分**，部分缺失实际+估算混存；total 有值覆盖 prompt+completion（周额度用 total、成本用 prompt/completion，可不一致） | `ai_service.go:242-263,330-337`；`model/ai_usage.go:5-30` 无 token_source |
| 成本 | 永远估算（价格表当时价优先、否则内置费率，写入冻结）；实际账单手工录入分开（正确）；无 cost_source，价格表查询报错静默回落内置 | `merchant_service.go:1952-1959` |
| 取整/cached | 三项各自向上取整整分，小调用至少记 2 分系统性高估；价格表路径 cached 在全量 input 价上再加（子集则双计），内置路径忽略 cached，两路径不一致 | `ai_service.go:346-360`；`ai_cost_control_service.go:323-325` |

四道限额：①商家周 token%（预算=`aiDailyLimit×7×4000`，已用=本周 `SUM(total>0?total:4000)`，日次数不按日执行可一天烧完整周，`merchant_service.go:1738-1828`）；②商家日/月钱预算（SUM 估算成本，0=不限，无行用全局默认、都无不限，downgrade/restrict 策略超限仍放行非硬顶，`ai_cost_control_service.go:159-204`）；③平台日成本硬闸（默认 5000 分，0=不限，`merchant_service.go:1796-1816`）；④IP 限流 20 次/分钟（进程内，非按商家，`middleware/security.go:93-103`）。时区不一致：周窗口北京时区，日/月用服务器 `time.Local`，裸二进制跑 UTC 时日界错位。

### P1-B1 检查与扣减不原子，并发必超额

全路径无事务、无 `SELECT … FOR UPDATE`、无计数器、无预留：检查读 SUM（`merchant_service.go:1751-1756,1803-1807`；`ai_cost_control_service.go:238-247`），记账在模型返回后单行 INSERT（`merchant_service.go:1982`）。N 并发在任一完成前全看到同一已用值全放行。推算：周额度剩 1%（月卡约 8400 token）时 20 并发成功各约 4000 token 即超约 7.2 万（≈8.6% 周预算）；平台日闸跨商家并发超额随商家数放大。多实例下 DB SUM 共享但在途不可见不变，内容脚本 singleflight/日缓存与限流为进程内、多实例翻倍。唯一并发安全是预算预警唯一键+OnConflict DoNothing（`ai_cost_control_service.go:249-272`）。另检查只判 `used>=limit` 不预估本次成本，顺序单次也可整笔跨线；`ensureAIQuota` 用整数百分比判 remaining>0，已用 99.9% 仍放行（`merchant_service.go:1757-1767,1824`）。

### P1-B2 记账失败静默吞掉

全部 11 处 `_ = s.recordAIUsage(...)`。INSERT 失败时商家拿到结果、周额度/预算/平台闸全不扣、无日志无告警无重试；进程在供应商成功与 INSERT 间崩溃同样丢账。可重复利用即免费刷 AI 且超管统计无痕。

### P1-B3 失败扣周额度、不扣钱，入口不一致

失败行 total=0/cost=0，周额度按 ELSE 4000 计、钱预算按 0 计：超时/429/5xx/空内容烧商家周额度不烧预算，无订阅商家 35 次失败耗尽整周。商家三入口 AI 未启用也记失败行烧额度、ops 三入口不记；`ai_policy_enabled` 只展示不参与门禁（`merchant_service.go:1780,1857-1861`），关了照样生成再失败记账。前端失败提示与实际扣减不一致（商家以为没扣、周百分比已涨）。

### P1-B4 重试可能重复计费只记一次

429/502/503/504 自动重试一次、无供应商幂等键（`ai_service.go:205-232`）。504 是网关超时、502/503 也可能已处理计费：两次真实计费只记第二次 usage，第二次也失败记 0 成本。网络错误/客户端超时不重试（正确），但供应商已处理时成本同样记 0。

### P1-B5 自由文本无上限直拼 prompt（输入安全/成本/PII/注入）

- DTO 零校验：`dto/merchant.go:118-135` scenario/customer_tag/goal/product_name/tone 无 max/oneof，控制器忽略 `ShouldBindJSON` 错误（`merchant_controller.go:1088-1138`），唯一上限全局请求体 1MiB，前端无 maxlength。单次可塞近 1MiB goal 直达模型，只限输出 max_tokens=1500 不限输入。
- scenario 非白名单：任意字符串进 prompt、进用量日志（size:120 超长截断/报错）、含“商品/菜单/套餐/product”即切换商品 prompt（`merchant_service.go:2285-2291`）；高成本限制只认写死两场景，marketing-copy 不在内，任意 scenario 污染超管统计。正面样本：内容脚本与活动 playbook 有白名单。
- PII 脱敏只挡连续 11 位手机号（`ai_service.go:108-113`）：带空格/横线/+86、身份证、邮箱、地址、姓名名单原样出境；首次提示未提醒勿填顾客个人信息。系统自带数据为聚合，风险主要来自商家自填。
- prompt 注入：用户字段与指令同处 user 消息无分隔，system 未声明用户字段仅为数据；营销/裂变 system 未明文禁写顾客评价、禁编销量（ops 三处有红线）。无工具调用、生成物需人工确认，危害以绕过内容红线为主；输出插值渲染无 v-html，XSS 面小。

### P2

- 异常格式丢 usage：200 坏 JSON/含 error/空 content/超 1MiB 截断均在解析 usage 前返回（`ai_service.go:233-241`），已计费 token 全丢；非 2xx 响应体丢弃只留状态码；`io.ReadAll` 错误忽略。
- 无幂等/连点防护（后端）：无 Idempotency-Key，用量表无 request_id/唯一约束；前端 loading 挡不住多按钮/多端/刷新重提；商家三入口用 `context.Background()` 断开仍跑完记账、重试第二笔，ops 用请求 ctx 断开记失败烧 4000。
- usage 无合理性上限：超大 token 直接入账，乘法溢出为负钳到 0 成本（`ai_cost_control_service.go:326-328`）。
- 配置读失败静默回落默认（平台日闸 5000 分，超管调低后读失败期间按更高默认放行，`merchant_service.go:1841-1847`）；`AI_TIMEOUT_SECONDS=0` 商家入口 ctx 立即过期次次失败烧额度。
- 建议 `related_order_id/related_coupon_id` 不校验归属商家（`p3_data_service.go:500-505`），可挂他人 ID 污染追踪；超管录入建议 store_id 不验归属。无跨商家数据直读，故非 P0。
- 文案/活动/异常解释采纳不回写建议表、无 generation_id 关联；建议表无模型/规则版本、无样本量字段，事后无法复现依据；列表只取最新 20 条无状态筛选。
- 文案三入口无模板兜底、错误原文透传商家（含供应商信息与内部话术）；share-review 规则结论已算出却因模型失败整单失败。

### P3

取整 min 2 分、cached 双计/漏计；用量表单列索引，量大后需复合索引 `(merchant_id, used_at)`；`ai_enabled/policy_enabled` 布尔外漏。

## 5. 分批实施建议（两方向独立，不合并大批）

### M-B2-A 可信度与数据质量（后端为主、无需迁移）

范围：统计查 error 并区分失败/数据不足（merchant_service、share_service、admin_service、ops_dashboard、ops_platform_monthly、ops_monthly_detail）；prompt 改 typed facts 带 ¥ 单位/周期/样本量/L2/L0/R 分级、裂变与各阈值加最小样本、0 数据不出券建议与强结论、prompt 周期修正、published 状态修正、历史月不用当前快照、本月未完标注、证据绝对日期+按 created_at 派生 stale 标记（确需 expires_at 才迁移）；前端 opsDashboard.js 最小分母与同源去重，ops 三处补来源标签，referral 模板兜底标 fallback。文件约 8 后端 + 2 前端。生产数据风险低（只改生成与展示，不改历史记录）。前置：先定最小样本阈值口径（如转化类分母≥10/30）与“数据不足”统一文案。

### M-B2-B 额度成本并发（分止血与正解两步）

止血版（无迁移、单实例有效）：ErrAIUnavailable 不记行与 ops 对齐；recordAIUsage 失败记日志+告警、成功路径记账失败返回错误或打点；重试只保留 429；周额度改 token 数值比较；DTO 长度上限+scenario oneof+控制器 bind 400+prompt 总长硬顶+脱敏扩围+用户字段分隔与 system 红线；进程内互斥锁包住检查→生成→记账仅作过渡（多实例无效，须明示）。

正解（需后端迁移 schema v28）：预留账本。用量表加 request_id（唯一，幂等键+merchant）、status（reserved/settled/failed/expired）、token_source、cost_source、attempt_count、reserved_tokens/cents、expires_at；新增计数器表 `ai_quota_counters(scope, period_start, used, reserved)` 唯一键。事务内对商家周/日月/平台日计数器行锁或原子条件更新预留（预估上限=prompt 估算+max_tokens 成本），预留成功才调模型，返回后结算释放差额，失败按策略结算（未触达全释放、超时未知保留至过期/对账），预留先落库根除记账丢失。历史行视为 settled 不回填。六入口统一 `executeAICall`。文件：merchant_service、ai_service、ai_cost_control_service、ops 三文件、model/ai_usage、schema v28、dto+controller 幂等透传、前端三页带 UUID。生产风险：迁移与计数器初始化须与历史 SUM 对账，预留过期清理需定时任务，属第三阶段生产安全相关但额度正确性本身建议试点前完成止血版、正解版在真实商家试点前落地。

顺序建议：先 B 止血（成本与失败扣额直接影响试点账单与商家信任），再 A（结论可信度），B 正解单独立项评审迁移。两方向不合并。

## 6. 测试计划

- A：fake provider 捕获 prompt 断言单位/周期/样本/分级齐全；注入查询失败断言返回 error 而非 0/“数据不足”；阈值表驱动 0/1/9/10/29/30 样本边界；31 天前 pending 标过期；历史月不含当前快照；前端 node test 覆盖 2→1 不报 high。
- B：fake provider 表驱动 usage 完整/缺失/部分/零/负/超大、空 content、坏 JSON、429/502/503/504、超时、ctx 取消，断言行数/success/token/成本/周额度；barrier fake provider 并发断言仅预留成功者调模型（-race，MySQL 集成双实例复跑）；幂等同 key 只生成记账一次；记账/结算失败注入不静默；边界恰达限额/99.9%/跨周跨日/cached/取整/预留过期。
- 现有覆盖缺口：无并发、幂等、记账失败、usage 异常、失败扣额口径测试。

## 7. 尚无法静态证明的风险与试点影响

供应商 usage 真实性、超时后是否计费、价格表与账单偏差需真实账单对账才能证明；并发超额为路径推算未实测；prompt 注入实际绕过率未测。试点影响：失败烧周额度与记账丢失会直接造成商家投诉与平台成本无痕，0 数据强结论与单位误读会损害 AI 付费价值信任——止血版与 A 的样本/口径修复建议在真实商家试点前完成；预留账本正解可在试点规模小、单实例+互斥锁过渡期后、放量前落地。

下一步动作：暂停等待 ChatGPT 独立审查，未授权不实施 M-B2-A/M-B2-B、不合并 main、不部署、不启动 M-C/P1-F/平台 C/B2-2/A-3。
