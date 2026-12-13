# 1-2F 平台金额口径对照：实施前只读审查（2026-12-13）

基线 HEAD `2a5b4c98bc18b64c02e2d3a5cd6685445421b4db`（1-2E 已验收）。只读审查，未改代码/数据库/接口/配置，未部署，未合并 main，未启动 A-3/1-2G。金额统一整数分，前端 /100 展示。证据分级：=代码直接证明；=仅页面文案；=代码无依据。核心结论：同一名称有 3–4 种口径（订阅付费、商家交易、净额、收入），时间归属在订单 `created_at`/`paid_at`/支付记录 `created_at`/手工登记日期之间混用；所有「已确认/已支付/实收」均为系统记录（含人工确认、线下登记），无一为渠道验收到账；净额两处截断、两处不截断，跨页无法勾稽。

## 一、指标字典（证实口径）

### 平台总览（DashboardView，`GET /admin/dashboard`→`dashboard_service.go:20`，区间北京时间闭区间秒精度；平台销售 `GET /admin/platform-report` 仅超管）

| 指标 | 字段/来源表与筛选 | 公式/时间/状态 | 人工确认/退款 | 可比性 |
|---|---|---|---|---|
| 区间流水参考 hero | `payment_records status=success, created_at∈区间` − `refund_records status=success, created_at∈区间`（:53,:47） | 区间；支付记录不分 order_type，含订阅+扫码+会员 | 含人工确认生成的 success 记录、线下登记退款 | 混合口径，非渠道到账；与环图分段不同源 |
| 累计订阅付费 | `orders status=paid AND paid_at NOT NULL AND order_type=merchant_subscription SUM(total_amount)`（:44） | 累计；无 total>0 | 含平台人工确认静态码；不含 manually_verified | 与平台销售口径不同（见冲突1） |
| 累计商家系统确认交易 | ValidTrade（paid_at NOT NULL AND total>0）+store_order（:45） | 累计；不限订单状态 | 含商家确认收款码 | 关闭/迟到待核对单也计入 |
| 累计系统记录退款 | `refund_records status=success SUM(amount)`（:46） | 累计 | 渠道退款与商家线下登记同等计入不拆证据 | 退款侧无系统/渠道标注 |
| 累计系统记录交易净额 | 交易−退款（:194） | 累计，不截断可负 | 同上 | 与订单页/结算净额不可勾稽 |
| 平台销售今日/本月订阅付费 | `merchant_subscription AND paid_at∈[start,end) AND total>0`（ops_platform_report.go:140） | 今日/本月半开区间；不限 status | 含人工确认 | 与套餐占比、日报同源可比 ✓ |
| 流水结构环图 | 分段 orders ValidTrade+created_at∈区间按 order_type（:107）；中心 range_revenue 支付记录口径 | 区间 | 同 hero | 分段合计≠中心数 |
| 流水趋势 | 订阅 status=paid+created_at（:115）；交易 ValidTrade+created_at（:123） | 区间逐日 | — | 两段筛选不对称，日合计≠hero；柱高最小填充视觉失真 |
| 商家排行/风险（前20样本） | 区间 created_at 的 store_order 交易和 − 子查询区间 success 退款（:90） | 交易按创建日、退款按退款日 | 含线下登记 | 净额可负不截断；退款率可>100%；仅样本 |
| 待付款结算单 | `merchant_settlements status=pending COUNT/SUM(net_amount_cents)`（:48） | 当前存量 | 净额生成时已截断 | 与未入结算订单是两概念 |
| 区间退款行动项 | 金额 success 区间和；数量全状态区间计数（:50） | 区间 | — | 金额/笔数口径不一致，页面已注明 |
| 巡检三表 | 最新8条（:163） | 与区间基本无关 | 退款巡检不限状态且不显示状态列 | 易误读为已退/区间内 |

### 交易与财务

| 指标 | 来源 | 口径要点 |
|---|---|---|
| 订单页四卡（订阅收入/顾客交易流水/售后退款/顾客交易净额） | 全量 `GET /admin/orders|refunds` 前端求和（useOrders.js:67-80） | 受页面筛选影响且卡面未声明；退款卡筛选集与交易卡不同；净额 `Math.max(交易−退款,0)` 负值截断；日期按 created_at 字符串截取与后端北京时间边界可错位 |
| 支付记录 | payment_records 逐笔 | duplicate/late/paid_review 异常不进 hero，但迟到单 paid_at 已置位已计入订单口径交易——同一笔钱支付口径不存在、订单口径存在 |
| 退款对账预留额度 | refund_reconciliation status unknown/processing 存量前端和 | 未成功不进退款总额 ✓；与订单 refunded_amount 口径不同无交叉提示 |
| 待复核总金额 | pending_review 存量前端和 | 渠道申请与线下登记汇总不拆 |
| 结算归集/待结算净额 | 商家 store_order、settlement_id 空、accepted/completed、paid_at 非空、total>0（admin_service.go:1548）；net=max(Σtotal−Σorders.refunded_amount,0) 预览与生成双重截断（:1410,:1449） | 无时间窗存量；超额退款被吞无结转；生成后后发退款无处抵扣；标记已付款不校验状态；生成无行锁并发可重复归集。标注「系统记录待结算净额，非渠道到账」✓ |
| 已确认订阅收入（订阅营收页） | 全量 orders 前端过滤，仅 status=paid（subscriptionRevenue.js:1） | 不查 paid_at/>0；受筛选影响；与总览四口径并存 |
| 待确认收款 | 筛选后 pending 订单金额和 | 过期未付只计笔数不计金额，待核对被低估 |
| 日报/月报商家交易 | tradeAgg 按 paid_at 区间（ops_platform_monthly.go:75） | 与总览同名指标按 created_at，同名不同归属日 |

### 成本与经营（六页均超管专属）

| 指标 | 来源/公式 | 口径要点 |
|---|---|---|
| 订阅净实收（成本中心） | platformRevenueSummary（platform_cost_service.go:701）：订阅订单 paid+paid_at+total>0+非 admin_manual_verified，JOIN success 支付记录求和为毛额，减 success 退款（单单封顶不超支付额，退款>毛额时截到毛额:734-754） | 这是全平台最严格口径：要求关联成功支付记录；仍含人工确认生成的支付记录，非渠道到账；与总览累计订阅付费（订单 total_amount、无支付记录要求、不扣退款）不可比。退款按订单归属而非退款发生期，跨期退款回冲到 paid_at 期 |
| 人工核验订阅金额 | manually_verified 单独按核验时间展示 | 管理员对外部凭证声明，非系统核实结算；页面已声明 ✓。与「人工确认」（计入收入）同词根反义，易误读 |
| 平台支出/实际费用 | platform_expenses 手工登记，区间 expense_date，减本期冲正 reversals | 登记口径非发票/银行流水；未登记成本未知，页面明示利润不可算 ✓ |
| 订阅净实收−已登记费用差额 | periodRevenue.Net − ActualExpenseTotal | 明示不等于利润 ✓；但收入按 paid_at、费用按登记日期，跨期可比性弱 |
| 收入台账 | platform_income_records 纯手工台账（platform_finance_service.go:241）：类型/状态流 ordered→confirmed→received→refunding→refunded，金额/发生日/收款日/退款额手工填 | 与订单系统订阅收入无自动勾稽（order_id 可选关联不校验金额）；同一笔订阅可同时出现在订单口径与台账口径，跨页相加重复计；received 为手工声明非渠道到账 |
| MRR | 台账中 confirmed/received、未取消、未退款、订阅期覆盖当月的订阅记录月化金额和，年付/12 向下取整（:718-787） | 数据源是手工台账而非真实订阅订单；台账漏登/误登直接改变 MRR；refunding 状态被排除（wrong_status）但公式文案只说剔除已退款；与平台销售订阅付费（现金口径）不可比，页面公式已返回说明 |
| 保本商家数 | 固定现金成本（expenses cost_type=固定+is_cash_cost 当月−当月冲正）÷（单商家月收入假设−变动成本假设）向上取整（:802起） | 分子是登记费用、冲正不分固定/变动全额扣除；分母为调用方假设参数不落库，assumption 已标注 ✓；时间成本经济价值单列不进分子 |
| 时间成本 | time_logs 小时×参考时薪四舍五入到分 | 经济估算非现金支出，与支出台账不可相加，页面需保持区分 |
| AI 估算成本 | merchant_ai_usage_logs.estimated_cost_cents 写入时费率求和（platform_cost_service.go:243-308；ai_cost_control_service.go:993） | 估算非供应商账单，页面多处明示 ✓；免费额度期估算成本≠实际支出（实际为0）；预算/硬闸以估算为准；与支出台账 ai_services 类别可能重复登记同一成本 |
| AI 用量/排行 | used_at 区间计数/token 和，前10商家 | 系统记录 ✓；失败/模板兜底调用是否计入成本以日志为准 |

## 二、口径冲突清单（风险等级）

P1（误导经营判断）：
1. 订阅付费四口径：累计卡（paid+paid_at）、平台销售/日报（paid_at+>0 不限状态）、订单页（paid+paid_at+筛选）、收入页（仅 paid）、成本中心净实收（paid+支付记录−退款封顶）实际五口径。迟到付款订阅单只进其中两处。
2. 净额三算法：总览不截断、订单页 Math.max 截断、结算生成截断且后发退款不抵扣；成本中心退款封顶。负值被静默吞掉处无提示。
3. 商家交易两归属日：总览区间类 created_at vs 日报/平台销售 paid_at，同名不可比。
4. 收入台账与订单订阅收入双轨无勾稽，MRR 建在手工台账上；跨页相加重复、漏登失真。
5. hero 混合流水居首屏：订阅+交易+会员支付记录减全部退款，虽标注参考仍易当总收入；环图中心同值分段不同源。

P2（局部误读）：
6. 退款证据混算：success 含渠道与线下登记不拆，manual_record 字段已下发未用；退款侧无系统/渠道标注。
7. 筛选污染汇总卡：订单页/订阅页汇总随筛选变、卡面未声明；净额可被筛成假0。
8. 全表前端求和无分页上限，数据增长后先慢后错；前端日期截取与北京时间边界不一致。
9. 巡检误读：退款巡检不限状态不显示状态；巡检与区间无关位于区间页内。
10. 结算后端防线：标记已付款不校验状态、生成无行锁。
11. 「人工确认」（计入）vs「人工核验」（不计入）同词根反义；「待付款结算单」vs「待结算订单」近名异义。
12. AI 估算成本与支出台账 ai_services 可能重复计同一成本；免费期估算≠支出。
13. 保本分子冲正不分成本类型；分母假设与真实套餐价/MRR 无联动校验。

P3：趋势柱最小填充、package_revenue 用 orders.amount 且无 order_type 筛选（dashboard_service.go:83-90，与 total_amount 口径并存）、pendingRefundCount 变量误名、退款记录四页重复呈现跨页相加重复。

无法确认：各 AI 场景日志落账一致性；收入台账与订单实际重复登记程度（需查数据，本次只读代码）；payment_records 中会员/其他类型占比。

## 三、建议修正方案与最小文件范围（待授权，不在本批实施）

原则：先统一命名与标注（纯前端文案/展示），再统一算法（后端小批），不改支付/退款/结算业务逻辑本身。

最小第一批（纯前端，3 文件）：`DashboardView.vue`（hero 改名区间支付记录流水参考并下移或加注分段不同源、巡检状态列）、`useOrders.js`+`OrdersView.vue`（净额去截断、汇总卡加当前筛选标注、退款拆 manual_record）、对应测试。订阅营收页口径对齐（仅 paid→paid+paid_at+>0）同批或紧随：`subscriptionRevenue.js`+测试。

第二批（后端只读聚合统一，需单独授权）：dashboard 区间交易改 paid_at 归属或双标注、package_revenue 口径、结算标记状态校验与生成行锁（属业务防线，单独评估）。

登记不做：收入台账与订单自动勾稽、MRR 改数据源、AI 实际账单自动对账——等真实收费与台账使用数据后再定；本批仅在页面标注台账为手工登记、与订单口径不可相加（前端文案，`PlatformCostIncomeView.vue`/`PlatformCostMrrView.vue`）。

验收标准建议：每指标页面标注时间口径+状态口径+系统记录/手工登记/估算；负净额三处展示一致不截断（结算生成截断保留但须提示超额部分）；同名指标跨页同值或明示差异；自动化测试覆盖口径文案与去截断。

下一步动作：暂停等待 ChatGPT 独立审查与正式授权，未授权不实施 1-2F、不合并 main、不部署、不启动 A-3/1-2G。

## 四、成本与经营补充证据（同日复核）

- 费用净额不筛付款状态/现金/经济属性（platform_cost_service.go:313-390）：未付、部分付、纯经济成本全额抵减现金型订阅净实收；预付/经常性费用不摊销，与 MRR 摊销不对称。人工核验收入后端单独汇总但支出页不展示，差额缺该部分。
- AI 账单核对非同期间同供应商：实际账单与期间任意重叠全额计入、不按 vendor 筛选（ai_cost_control_service.go:570-642）；错账无作废/冲正，重录双计；账单列表静默截断 500 笔；缓存 token 可能重复计价（:323-325）；provider 未返 usage 时 token 按字符/2 近似但页面只标成本估算；门店归属为最早在用门店约定非实际调用门店；unpriced 回落字段恒 0 无法区分内置费率占比。
- AI 预算非硬上限：调用前只看历史已用不预留本次，并发可超限；降级/限制策略超限仍放行部分调用；「人工审核」无队列实为拒绝；平台当日硬闸预算页不展示；预算日/月用服务器本地时区与商家周配额北京时间不一致；预警总数带隐藏近30天筛选；已设预算商家数含全局默认行，商家行 0/0 覆盖全局变不限额未突出。
- 时间成本前端未用后端 month/work_type 筛选只传 limit:50（usePlatformCost.js:345），合计为全历史、超 500 条截断无提示；无更正机制；参考时薪逐笔自填跨期不可比。
- 收入台账前端未用筛选（usePlatformCost.js:412），顶部全历史合计；状态合计毛额且含已取消（platform_finance_service.go:636-654），待收款含已取消、已退款显原金额；可绕过流转直接建已收款/已退款；关联 ID 不校验存在性/金额；部分退款状态仍已退款致 MRR 整笔剔除；订阅期与计费周期不校验一致。
- MRR：退款中整笔剔除与模型注释矛盾（:756 vs model:81）；订阅期任意重叠计全月非覆盖当月；按记录数非商家数；历史 MRR 被当前状态改写无 as-of；剔除数全历史分类优先级非当月漏斗；年付余数丢失。
- 保本：冲正不 JOIN 原费用不筛固定/现金，变动/非现金冲正也扣固定现金成本（:833-859）；固定成本不筛付款状态/经常性不摊销；实际变动/AI 成本不进入只用假设；与 MRR 不联动，情景测算固定成本可手填与账本可完全不同；改月份保本结果不重算且不显示月份；负固定成本说明不准确。
- 时间基准不统一：成本/预算多用服务器 time.Local、前端浏览器本地、商家周配额北京时间，服务器非 Asia/Shanghai 时跨期归属不一致。审计多只记动作/目标不记金额与前后值，事后难复原 MRR/预算/账单变化。
