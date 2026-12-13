# 1-2E 平台总览行动排序：四项补充只读核查（2026-12-13）

基线 HEAD `087714d9e550139e647f293512a4056f007f2041`（1-2E 预检报告），工作区干净。只读核查，未改代码/数据库/接口/配置，未部署、未合并 main、未启动 A-3/1-2F/1-2G。结论先行：**原计划五类行动须缩小**——真正有待处理对象的只有「待付款结算单」与「高风险商家（限样本）」两类；区间退款、待付款巡检不得包装为立即处理；商家增长/订阅付费摘要仅超管可见，作普通信息。

## 一、行动项真实性（逐项）

数据源：`GET /admin/dashboard`（`internal/service/dashboard_service.go` SummaryWithRange，权限 read_only）+ `GET /admin/platform-report`（`ops_platform_report.go`，**后端超管专属**，permissions.go setSuper）。已证实：非超管打开总览时 platform-report 请求被拒、前端静默置空（DashboardView loadPlatformSales catch），平台销售区对运营/只读实际为空态——这是既有状态，1-2E 不得把依赖该接口的行动项展示给非超管并暗示有数据。

| 候选行动 | 字段/来源 | 时间口径 | 现有判定 | 真实性结论 |
|---|---|---|---|---|
| 高风险商家 | merchant_ops（商家 LEFT JOIN 区间 store_order，**按交易额降序 LIMIT 20**）+ 前端 riskLevel（DashboardView:563） | 所选区间（默认今日） | 冻结/退款率>35%/取消率>50%/净额为负→高风险 score3 | **部分真实**：对象真实可下钻，但计数仅为「交易额前 20 商家内」的子集，非全平台高风险总数；零交易冻结商家可能不在样本内。且前端 riskLevel 与后端 merchantRiskScore（admin_service.go:567，含支付失败≥3、收款缺码、阈值 ≥）定义不一致。行动卡必须标注「排行样本内」或只列名单不报总数 |
| 待人工结算 | pending_settlement_count/amount = merchant_settlements 中 status='pending' 的张数与 net_amount_cents 合计（dashboard_service.go:45-46） | 累计存量（无时间窗） | 结算单已生成、待平台人工打款后标记已付款（MarkMerchantSettlementPaid，商家详情「标记已付款」） | **真实待处理**：有明确对象与处理动作。注意与「未入结算订单」（settlement_id 为空的已支付订单）是两个不同对象，文案须写「待付款结算单」，不得笼统「待结算」 |
| 区间退款异常 | range_refund_count = 区间内 refund_records **全部状态**计数（变量名 pendingRefundCount 名不副实，dashboard_service.go:47）；range_refund_amount = 区间 status='success' 金额合计 | 所选区间 | 无任何异常判定 | **不成立**：退款发生≠异常。删除该行动项；退款信息并入普通信息或由退款率偏高商家承载 |
| 退款率偏高 | 前端 refund_rate = 区间 success 退款 / 区间有效交易额（paid_at 非空且金额>0），merchant_ops 前 20 样本 | 所选区间 | >20%（既有阈值 riskTags/riskSummaryCards） | **需关注成立但须标注样本**：无最小样本量，小额商家一单全退即 100%。保留既有阈值不新造，文案标注「交易额前 20 商家中、区间口径」，名单逐家下钻 |
| 待付款结算巡检 | settlement_patrol 最近 8 条中 status≠'paid' 的条数（前端 riskSummaryCards） | 最近 8 条 | 无 | **与待人工结算重复且口径更弱**（最近 8 条子集冒充巡检结果）。删除独立行动项，巡检表保留在折叠区作记录查看 |
| 商家增长 | platformSales.new_merchants（merchants.created_at 落入今日/本月）+ trend.new_merchants | 今日/本月（与总览日期区间选择器无关） | 无判定，纯信息 | 普通信息成立，**仅超管**（platform-report 超管专属）。非超管不展示该项 |
| 订阅付费摘要 | platformSales.subscription_paid_cents/count（merchant_subscription 订单 paid_at 落入期、金额>0，含人工确认） | 今日/本月 | 无判定 | 普通信息成立，**仅超管**；与首卡累计口径不同（见第三节），须标注期口径 |

订阅到期/AI 成本异常更正预检表述：字段并非不存在——platform-report 已有 expiring_in_14_days、ai_estimated_cost_cents、ai_failed_calls；但该接口超管专属、无异常阈值与对象名单、AI 成本为估算。按既定边界继续登记缺口，本批不新增后端聚合、不包装为行动项。

缩小后行动区建议：立即处理＝待付款结算单（>0 时）、高风险商家名单（样本内 score3，逐家入口）；需关注＝退款率偏高商家（样本标注）；普通信息＝商家增长、订阅付费摘要（仅超管）、区间退款记录数/额（信息口径）。无事项整区收起。

## 二、下钻路径

| 行动 | 实际路由 | 精准定位 | 权限 |
|---|---|---|---|
| 高风险/退款率商家（逐家） | `/admin/merchants/:id`（风险表已有「跟进」） | 是，定位具体商家 | read_only/operations 可达（导航注册表 merchantDetail）；纯财务不可达（既有决策，不在本批放开） |
| 高风险聚合入口 | `/admin/merchants?risk=high`（MerchantsView 读 route.query.risk，后端 merchantMatchesRiskFilter 全量筛选） | 列表级，且后端高风险定义与总览前端 riskLevel 不一致，两处家数可能不同 | read_only/operations |
| 待付款结算单 | 无直达：settlement_patrol 只回 merchant_name、**无 merchant_id**；商家列表 `?risk=settlement` 筛的是「有待付款结算单**或**有未入结算订单」，范围更宽；处理动作在商家详情结算区 | 否，只能到宽口径列表再逐家进详情 | 列表 read_only/operations；详情内结算接口 finance——只读/运营进详情看不到结算处理区（1-2D 已门控），纯财务又进不了详情。**已证实存在权限断点**：能处理的人（finance）与能进详情的人（read_only/operations）不重合，超管除外。本批只如实标注入口能力，不新增接口、不改权限 |
| 区间退款 | 现按钮跳 `/admin/orders`（无参数）；订单页支持 `?exception=refund`（useOrders.js:381,144，前端筛选 refunded_amount>0 或退款状态）与 `?keyword=` | 列表级筛选，非具体退款记录；且订单页数据为前端全量加载后筛选 | **finance 专属**：read_only/operations 点击将被路由守卫拦截——现行动卡对所有总览角色显示此按钮，属既有下钻 403/弹回问题，1-2E 须按权限隐藏或禁用并说明 |
| 审计卡 | `/admin/audit-logs` | 列表 | system_admin 专属，同上，非系统角色按钮应隐藏 |
| 商家增长/订阅付费 | 无下钻（平台销售区本身即摘要）；订阅明细在 `/admin/subscriptions/income` | 否 | finance；且数据本身仅超管取得，普通信息项不设下钻按钮或仅超管显示 |

结论：精准下钻只有逐家商家详情一类；其余为列表级或无入口，报告与实施均不得宣称「已完成下钻」。行动按钮必须与导航注册表权限一致门控，避免新增弹回。

## 三、指标口径对照

| 指标 | 现有出处 | 定义/时间口径 | 处置建议 |
|---|---|---|---|
| 商家总数 | 首卡 merchant_count 与平台销售 total_merchants（hint） | 两者同为 merchants 全表计数，**同义重复** | 保留首卡一处主定义，删平台销售 hint 中的总数 |
| 订阅付费 | 首卡 platform_subscription_revenue；平台销售 subscription_paid_cents；流水结构 revenue_mix.merchant_subscription | 首卡：累计，status='paid' 且 paid_at 非空；平台销售：今日/本月，paid_at 落入期且金额>0；流水结构：所选区间有效交易口径。**同名三义**（累计/期/区间，判定条件亦不同） | 首卡改名「累计订阅付费（含人工确认）」作主定义；平台销售保留但标注今日/本月；流水结构标注区间。三处均非渠道到账 |
| 订单净额 | hero 时间段流水净额；首卡 customer_trade_net；流水结构 range_net_revenue/「净额参考」；排行 net_amount | hero＝区间 PaymentRecord success 合计 − 区间 success 退款（**支付记录口径，含订阅与商家交易混合**，前端 rangeNetRevenue 重算，后端 range_net_revenue 同值）；customer_trade_net＝累计有效 store_order 交易 − 累计 success 退款（退款含全部类型）；流水结构净额与 hero 同值重复展示；排行＝单商家区间交易−区间退款（前端算、被截断，见第四节）。hero 注释称与顾客交易净额「同一口径」**不属实**（区间 vs 累计、支付记录 vs 订单） | hero 降级移出首屏或改名「区间流水参考（支付记录口径）」并删错误注释；customer_trade_net 改名「累计系统记录交易净额」作主定义；流水结构删「净额参考」重复行；排行改名「系统记录净额（区间）」 |
| 退款金额 | 首卡 total_refund_amount；行动卡 range_refund_amount/count；流水结构退款行；巡检 refund_patrol | 累计 success／区间 success 金额+区间全状态计数／同区间金额重复／最近 8 条记录 | 首卡「累计系统记录退款」主定义；区间值只在普通信息出现一次并标注金额 success 口径、计数全状态口径或只报金额；删流水结构重复行 |
| 商家增长 | platformSales.new_merchants + trend | 今日/本月新增注册商家（created_at），与总览区间选择器无关，仅超管可见 | 保留平台销售区一处，标注口径与「仅超管」事实；不进非超管行动区 |

另：全平台商家系统确认交易 customer_trade_revenue 为累计有效交易，与流水结构 store_order 区间值同名近义，须分别标注累计/区间。

## 四、净额负值截断位置

本批范围内仅一处：`DashboardView.vue:542` merchantOpsRows 中 `net_amount: Math.max(netAmount, 0)`，排行「净收入」列展示被截断值；net_negative 标志保留了真实符号，故风险判定未被掩盖，但展示金额造假（负净额显示 ¥0.00）。可纯前端修正：net_amount 直接赋 netAmount、列名改「系统记录净额」，不改后端计算/API/退款结算逻辑。formatMoney 对负数输出 ¥-x.xx，可正常显示（已证实函数无截断）。

范围外同类逻辑（只登记、不在本批改）：`useOrders.js:76` customerTradeNet 截断；`MerchantDetailView.vue:979` orderNetAmount、`MerchantFinanceView.vue:544`、`MerchantOrdersView.vue:638`、`MerchantOrderDetailView.vue:522/526` 单订单退款后净额截断（单单退款超实付属数据异常场景，是否展示负值需单独决策）；后端 PrepareMerchantSettlement 净额下限 0 属结算生成逻辑，明确不触碰。图表高度/百分比类 Math.max 与金额无关，不计。

## 五、建议实施边界与测试

修改文件：`web/src/views/dashboard/DashboardView.vue` + `web/src/utils/adminUiV1Dashboard.test.js`（既有总览测试，扩展断言；不新增文件）。不改后端、导航注册表、权限、计算与 API。

实施清单：行动区按缩小后三层组装（待付款结算单、高风险名单、退款率偏高、普通信息），样本/口径标注写进文案；行动按钮按注册表权限门控（orders 需 finance、audit 需 system_admin、平台销售信息仅超管）；指标去重与改名按第三节；排行净额去截断并改名；删 hero 错误口径注释、漏斗注明非同批。明确不做：订阅到期/AI 异常行动项、新增聚合字段、放开纯财务详情、改 riskLevel 阈值、统一前后端风险定义（登记后续）。

测试：角色矩阵（超管/运营+只读/只读/财务/系统）打开总览无新增 403 请求、按钮可见性与注册表一致；桩数据截图对照行动区三层与空状态收起；负净额商家排行显示负值；同指标同义抽查；adminUiV1Dashboard+adminNavigation、全量 Node（既有优惠券失败基线对照）、构建、go test 无新增回归。回滚单提交 revert。

风险：高风险/退款率计数为前 20 样本，文案标注不到位会误导为全平台结论（本核查最主要风险）；去重删卡须逐项核对口径防误删主定义；权限门控须复用注册表判断，不得在页面另写一套权限表。

下一步动作：暂停等待 ChatGPT 独立审查与正式实施授权，未授权不实施 1-2E、不合并 main、不部署、不启动 A-3。
