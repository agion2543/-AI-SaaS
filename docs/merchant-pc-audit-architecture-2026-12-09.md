# 商擎商家 PC 架构与设计系统审查（2026-12-09）

基线 dev/mainline d140b41，只读审计。

# 商家 PC 架构与设计系统只读审计

- 仓库：`~/workspace/ai-saas-dev-work`，HEAD `d140b41`（与任务一致，工作区干净）
- 范围：商家 PC 路由页 24 个组件（`web/src/views/merchants/**` 中挂在 `/merchant/*` MerchantLayout 下者；不含同目录的超管页 `MerchantsView/MerchantDetailView`、登录/注册页，另行注明）、`layout/MerchantLayout.vue`、`router/index.js`、`utils/navigation.js`、`components/design/*`、`styles/main.css`、`DESIGN.md`、相关 store/utils；权限一致性抽查后端 `internal/middleware/auth.go` 兜底。
- 方法：静态 grep 引用计数 + 源码阅读，本架构报告未运行浏览器、未改代码。行数为文件总行数（含模板/脚本/样式）。实际浏览器截图验证见总体报告，范围为 1440×900 共 12 页、1280×800 与 1024×768 各 4 页；本报告的组件复用与规范结论为静态分析，不以截图为据。

## 结论摘要

骨架是健康的：路由懒加载、PageHeader 全覆盖、订阅状态有单一判定函数 `merchantSubscriptionAccessState`、后端有增长版/到期只读/店员白名单中间件兜底（前端不一致不构成越权）。主要债务不在“缺框架”，而在**同一事实多处手写**：菜单/路由 meta/面包屑/店员白名单/增长版徽标五处各维护一份；商家信息在守卫、Layout、页面三层重复请求且无缓存去重；设计组件只真正落地了 PageHeader，其余与页面手写卡片并行；3 个页面逼近 2000 行。**无 P0；P1 共 4 项（A-01~A-04）。**

## 量化盘点

### 设计组件实际复用率（商家 PC 24 个路由页，grep import + 模板标签）

| 组件 | 定义行数 | 商家 PC 引用文件 | 模板标签数 | 说明 |
|---|---|---|---|---|
| PageHeader | 191（无 `<style>`，样式在 main.css） | 24/24（100%） | 24 | 另 MonthlyReview 嵌入版条件渲染 1 处；全站 56 文件引用 |
| DataPanel | 80 | 7/24（29%） | 13 | Promotions/Calculator/Customers/Orders/OrderDetail/Finance/StoreProducts |
| PageHero | 79 | 0/24 | 0 | 全站零引用，死组件；DESIGN.md 仍推荐它 |
| MetricCard | 67 | 0/24 | 0 | 全站零引用（MerchantDetail 的 `riskMetricCards` 是变量名，手写 article） |
| ActionCard | 104 | 0/24 | 0 | 商家侧手写 `.action-card`（Promotions、ShareReview）；仅超管 Dashboard/SystemPatrol 用 |
| OpsTrendChart | 42 | 0 直引，1 嵌入 | 1 | 仅 MonthlyReview（经营分析月度页签内）；Dashboard 另手写 SVG 折线 |
| OpsCalendarHeat | 42 | 0 直引，1 嵌入 | 1 | 同上 |
| DiagnosisDisclaimer | 85 | 2/24 | 3 | AI、OpsDashboard，合理 |

并行体系（main.css 全局类 + 页面 scoped 重定义）：`summary-strip` 9 页、`page-card` 10 页（其中 9 页在 scoped 里重定义 `.page-card`）、`strip-main/strip-metrics` 4 页（Customers/Orders/StoreProducts/TableBoard）、Dashboard `core-card`、StoreProducts `ops-card`——指标卡至少 5 套长相、面板至少 3 套（DataPanel/page-card/手写 section）。

### 基础设施文件

| 文件 | 行数 | 引用 | 职责现状 |
|---|---|---|---|
| `utils/navigation.js` | 58 | PC 仅 MerchantLayout 1 处（+移动端 Layout） | 只做 active 路径归一（orders/stores/share 子路由），**不含菜单定义** |
| `router/index.js` | 323 | main.js 1 处 | 三端全部路由 + 约 110 行 beforeEach（商家订阅/店员/pending、超管权限、移动端回退混在一个守卫） |
| `styles/main.css` | 775 | main.js 1 处全局引入 | token + Element Plus 覆盖 + PageHeader 样式 + summary/kpi/stat 三套指标 + chip/filter + 动效 + 外壳弹出层 + 窄屏 + 约 110 行 `ops-*/report-*`（经营分析与超管运营报告共用，泄漏进全局） |
| `api/modules.js` | 330 | 95 文件 | 三端全部接口一字排开，无缓存/去重层 |
| `stores/merchantAuth.js` | 32 | 18 文件 | 仅 token/profile/merchant 的 localStorage 镜像，无派生状态（角色/订阅/门店） |

### 页面行数与职责（24 页共 15,720 行；模板/脚本/样式约分）

| 页面 | 总行 | 模板 | 脚本 | 样式 | 职责 |
|---|---|---|---|---|---|
| MerchantOrderDetailView | 1,926 | ~450 | 600 | 872 | 详情+小票打印+退款/核销/备注+支付时间线 |
| MerchantOrdersView | 1,917 | ~344 | 710 | 859 | 列表+筛选分页+抽屉详情+批量动作+轮询+打印 |
| MerchantStoreProductsView | 1,742 | ~440 | 661 | 637 | 商品 CRUD+分类+导入+图片+AI 体检入口 |
| MerchantPromotionsView | 1,282 | ~289 | 555 | 434 | 活动 CRUD+效果+场景模板 |
| MerchantOpsDashboardView | 1,097 | ~441 | 473 | 179 | 10 页签、18 个接口、内嵌 MonthlyReview |
| MerchantAIView | 1,094 | ~221 | 511 | 358 | 配额+文案/草稿/场景预填+跳转分发 |
| MerchantFinanceView | 879 | ~292 | 449 | 134 | 汇总/订单/退款/结算/对账 6 接口 |
| MerchantTableBoardView | 792 | ~332 | 354 | 102 | 桌台+订单动作+轮询+时钟 |
| MerchantPaymentSettingsView | 736 | ~163 | 261 | 308 | 收款码配置+上传 |
| MerchantStoresView | 728 | ~184 | 284 | 256 | 门店 CRUD+桌位配置+桌码打印 |
| 其余 14 页 | 35~487 | — | — | — | Dashboard 227、Subscription 419、Customers 423、Coupons 357、GroupBuy 342、Profile 304、Share 三页 127~228、Calculator 487（纯前端，样式占 244）、QuickOnboarding 187、Tickets 179、Announcements 77、Notifications 35 |

拆分合理的正面例子：Share 三页（看数/设置/复盘）+ `useMerchantShare.js`(410) + `share.css`(497)；MonthlyReview 嵌入经营分析而非独立路由；utils 层有大量带测试的纯函数（merchantSubscriptionState、merchantStaff、navigation 等）。反面：订单三页（列表/详情/桌台）各写一份接单/确认收款/完成/状态标签/打印样式，无共享订单组件或 composable；`views/merchants/` 混放超管页，靠命名区分。

### 菜单 / 路由 / 面包屑 / 权限现状矩阵（要点）

- 菜单 19 项硬编码在 MerchantLayout 模板，文案在同文件 `text` 对象；路由 meta（title/allowBasicFree/allowExpiredReadOnly/allowNoSubscription）在 router；面包屑 `ROUTE_CRUMBS` 在 PageHeader 内；店员白名单在 `utils/merchantStaff.js`；增长版徽标逐项手写在菜单模板；设置抽屉再手写一份跳转链接。**同一“某页谁可见”事实共 6 个维护点。**
- meta.title 仅 13/24 路由有；11 页仍传静态 `title` prop（Dashboard 甚至与 meta 重复）；面包屑仅覆盖 11/24 路由（9 条映射 + 订单详情/门店商品 2 条动态），其余无面包屑。标签三处不一致：菜单“顾客列表”vs meta“顾客运营”、菜单“外部团购跳转入口”vs 标题“团购渠道”、菜单“促销测算”vs 标题“单场活动测算”、菜单“券包/核销”vs 标题“券包/核销管理”。
- 订阅五态（active/free/expired/paused/unavailable + pending 账号）判定集中在 merchantSubscriptionState，路由守卫与后端中间件口径一致；但菜单 disabled/徽标逻辑只处理 free/expired/paused/pending，**unavailable 态菜单全部可点、点完被守卫弹回订阅页**，且无横幅解释。
- 基础免费版 PC 菜单显示全部增长入口+“增长版”徽标（可点后弹订阅页），与移动端“基础版不显示非基础入口”的既定口径不一致（PC 或为有意钩子，但 disabled 规则自相矛盾：expired 时 ops/ai/share 禁用、free 时同三项却可点）。
- 店员：菜单可见桌台/订单/券包，路由白名单一致；但基础免费商家的店员点券包会被后端增长版中间件 403，http 拦截器跳订阅页、守卫再弹回订单页——入口可见却不可用。到期只读态 TableBoard 未做 canWrite 隐藏（其余 12 页有），写按钮可见、靠后端拒绝。

### 重复请求与数据耦合

- `fetchMerchantInfo`：路由守卫每次导航 1 次（订阅页除外）+ Layout `watch(route.fullPath)` 1 次 + 首次 onMounted 再 1 次 + Profile/TableBoard 页面自取 = **每次切页至少 2 次、个别页 3 次**；`fetchMerchantNotifications` 每次切页 1 次（通知页再自取 1 次）。http/modules 层无缓存、无 in-flight 去重（订单提醒 composable 有去重，是正面例子）。
- `<router-view :key="route.fullPath">` 使 query 变化也整页重挂载、重发全部接口（如经营分析切 tab 写 query 的场景需逐页核对）。
- `fetchMerchantStores({page:1,page_size:100})` 在 10 个页面各取一份，门店选择状态不共享（每页默认“全部/第一家”口径靠各自实现）；14 页直接读 `authStore.merchant` 算 canWrite/isBasicFree，Layout 却用本地 `merchant` ref 驱动菜单——**两份商家状态源**，Layout 请求失败时菜单按 `{}` 渲染（全可点）而页面按 store 旧值渲染。
- OpsDashboard 首屏 = 门店 + 体检（同环比+异常）+ 当前页签接口，页签懒加载已做、刷新已避免异常接口重复（注释明示），是较克制的；Share 三个子页共用 composable，每次进入都同时拉 stats+config 两接口，设置页/复盘页也拉 stats。

### 设计规范统一性

- `DESIGN.md` 已过期：写 18–28px 大圆角、渐变 Hero、eyebrow 小标题、推荐 PageHero/MetricCard；实际 UI V1 是 12px 圆角、白底面板、无渐变、PageHeader+summary-strip。main.css 注释自称“UI 规范 §3.x”，但规范本体不在仓库内可查（DESIGN.md 与之矛盾）。
- token 定义了色板/间距/动效，但商家页 scoped 样式中硬编码 hex 844 处 vs `var(--*)` 91 处、116 种不同 hex；`--space-*` 全仓零引用。圆角基本收敛 12px（129 处），字号 11–30px 共 15 档。
- 图表无第三方库（package.json 仅 vue/element-plus/vant/axios/qrcode，合理）；但实现三套：OpsTrendChart（归一化多线）、Dashboard 手写单线 SVG、OpsDashboard 手写横条/渠道条、Share 手写漏斗。OpsCalendarHeat 直接耦合 `trade_cents/promotions/group_buy_manual_*/new_merchants/subscription_paid_cents` 字段，商家/超管共用靠字段可选，组件边界不清；趋势图每线按自身峰值归一化（已在图例注明，口径诚实），但无坐标轴刻度、键盘/读屏仅靠 `<title>`。

## 问题清单（P0–P3）

### P0
无。前端可见性不一致均有后端中间件（增长版/到期只读/店员白名单）兜底，未发现越权路径。

### P1

**A-01 菜单可见性与路由/后端权限不一致（店员券包、unavailable 态、基础版钩子、桌台写按钮）**
- 模块位置：`layout/MerchantLayout.vue` 菜单 disabled/徽标、`router/index.js` 守卫、`utils/merchantStaff.js`、`MerchantTableBoardView.vue`
- 现状：基础版店员可见券包但后端 403 并经拦截器/守卫两次跳转；unavailable 态菜单全可点后弹回；free 态增长入口可点、expired 态部分禁用，规则不一；到期只读桌台页写按钮不隐藏。
- 原因：可见性由菜单模板逐项手写，未由“角色×订阅态×路由 meta”单一函数派生。
- 影响：商家/店员点到死路、误以为功能坏了；每次加页面易再漏一态。
- 建议：抽 `merchantNavVisibility(role, accessState, meta)` 纯函数，菜单 disabled/徽标/隐藏与守卫共用；明确 PC 基础版是“显示钩子”还是“隐藏”并与移动端口径对齐记录；桌台补 canWrite。
- 工作量：M（1–2 天含矩阵测试）。依赖：产品确认基础版 PC 口径。验收：五态×两角色逐项点菜单无死路跳转；新增矩阵单测覆盖 19 菜单项。

**A-02 商家信息/通知重复请求，无缓存去重，整页重挂载**
- 模块位置：`router/index.js:229`、`MerchantLayout.vue:391-397`、Profile/TableBoard/Notifications 页、`api/http.js|modules.js`
- 现状：每次切页 fetchMerchantInfo ≥2 次、通知 1 次；router-view 以 fullPath 为 key。
- 原因：守卫、Layout、页面三层各自保鲜，无共享缓存/in-flight 合并；key 策略图省事。
- 影响：弱网下切页迟缓、订阅状态闪烁、后端无谓负载；query 变化丢页面状态。
- 建议：merchantAuth store 增加 `ensureMerchant({maxAge})` 单飞缓存，守卫与 Layout 共用，订阅变更时失效；通知同理；router-view key 改 route.path（query 敏感页自 watch）。
- 工作量：M（1 天）。依赖：无。验收：切页网络面板 merchant/info ≤1 次且有节流窗口；订阅状态变更后菜单即时更新。

**A-03 MerchantLayout 职责过载（694 行，两段 style）**
- 模块位置：`layout/MerchantLayout.vue`
- 现状：一文件含外壳/菜单/订阅横幅与暂停锁/订单提醒横幅/维护公告轮询/通知徽标/续费钩子埋点/设置抽屉/店员 CRUD/法务重同意/窄屏抽屉。
- 原因：历次功能都往外壳里加，未拆子组件。
- 影响：改菜单怕碰店员管理、改横幅怕碰提醒；isStaff 是 setup 时 localStorage 快照（非常量响应式），角色变化不刷新。
- 建议：拆 `MerchantSidebar / MerchantBanners / MerchantSettingsDrawer（含店员）`，Layout 只留外壳与状态装配；isStaff 改读 store 派生。
- 工作量：M（1–2 天，纯搬运+回归）。依赖：A-01 的可见性函数先行更顺。验收：Layout <300 行；菜单/横幅/设置/店员四组真机回归通过。

**A-04 超大页面与订单三页重复实现**
- 模块位置：OrderDetail 1,926 / Orders 1,917 / StoreProducts 1,742 / Promotions 1,282 / AI 1,094 / OpsDashboard 1,097
- 现状：样式占近半；订单列表/详情/桌台各写接单、确认收款、完成、状态标签、打印入口与大段相似 scoped 样式；`formatMoney` 7 页、`statusLabel` 9 页、`loadStores` 6 页各自定义。
- 原因：按页交付、未抽订单域共享层。
- 影响：改一个订单状态文案/按钮规则要改三处，易不一致（A-01 桌台 canWrite 即例）。
- 建议：抽 `useMerchantOrderActions` + `OrderStatusTag` + 共享订单样式片段；大页按“筛选/表格/抽屉/弹窗”拆子组件，目标单文件 <800 行；金额/日期格式化收敛到 utils（已有 formatCents）。
- 工作量：L（分批，每页 0.5–1 天）。依赖：无，可与业务迭代顺带。验收：订单动作逻辑单点；三页状态文案 grep 只剩一处定义。

### P2

**A-05 导航事实六处维护，navigation.js 名不副实**
- 位置：MerchantLayout 模板+text、router meta、PageHeader ROUTE_CRUMBS、merchantStaff 白名单、增长徽标、设置抽屉链接；`utils/navigation.js` 仅 active 归一。
- 现状/原因/影响：加一页要改 4–6 处，漏改即 A-01/A-06 类不一致；navigation.test 靠字符串匹配钉住写法，脆。
- 建议：以路由 meta 为单一事实源（title/section/icon/roles/access/growth），菜单与面包屑由 meta 生成，navigation.js 承载生成逻辑。
- 工作量：M–L（2–3 天）。依赖：A-01。验收：新增测试页只改路由一处即菜单/面包屑/权限齐全。

**A-06 面包屑与标题覆盖不全、标签不一致**
- 位置：`components/design/PageHeader.vue` ROUTE_CRUMBS、`router/index.js` meta、11 页 title prop、Layout 顶栏静态“商家工作台”与 PageHeader 标题并存。
- 现状：面包屑 11/24、meta.title 13/24、菜单/标题/面包屑三名不一（见矩阵）。
- 影响：定位感弱、显得不专业；顶栏与页头双标题占高。
- 建议：随 A-05 把 crumbs 进 meta 并全覆盖；静态 title prop 清零（动态的订阅页保留）；顶栏只留折叠/通知/退出。
- 工作量：S（0.5 天，随 A-05）。依赖：A-05。验收：24 页均有面包屑且与菜单同名。

**A-07 设计组件落地一半：死组件与并行卡片体系**
- 位置：`components/design/{PageHero,MetricCard,ActionCard,DataPanel}.vue`、main.css summary/kpi/stat、9 页 scoped 重定义 page-card/summary-strip。
- 现状：PageHero/MetricCard 全站零引用、ActionCard 商家零引用、DataPanel 29%；指标卡 5 套、面板 3 套。
- 原因：UI V1 收敛时选了 summary-strip 路线，旧组件未删、DESIGN.md 未更新。
- 影响：新人不知用哪套，页面长相漂移。
- 建议：二选一并写进规范：删 PageHero/MetricCard（或改造为 summary-strip 组件化），ActionCard 要么推广到 AI/Share 要么删；page-card/summary-strip 禁止 scoped 重定义，差异走 modifier 类。
- 工作量：M（删改 0.5 天，推广另计）。依赖：A-08 规范先行。验收：design 目录无零引用组件；grep scoped `.page-card{` 为 0。

**A-08 设计规范文档与实现脱节，token 未被使用**
- 位置：`DESIGN.md`、`styles/main.css:1-27`、各页 scoped 样式。
- 现状：DESIGN.md 写大圆角/渐变/eyebrow，与 UI V1 相反；hex 硬编码 844 vs var 91、116 色、--space-* 零引用、字号 15 档。
- 影响：规范不可执行，靠口头收敛，改色/改密度要全仓搜。
- 建议：以现行 UI V1 重写 DESIGN.md（色/圆角/字号/密度/组件选用表）；新代码强制 token，存量随改页替换 top 色值（#64748b/#2563eb/#0f2747 已是 token 值）。
- 工作量：S（文档 0.5 天）+ 渐进替换。依赖：无。验收：DESIGN.md 与 main.css token 一一对应；新增代码 hex 计数不增。

**A-09 main.css 全局大杂烩与 PageHeader 样式外置**
- 位置：`styles/main.css` 775 行；`PageHeader.vue` 无 style 块。
- 现状：token/EP 覆盖/页头/三套指标/动效/外壳/窄屏/ops-report 混排；stat-*/kpi-*/chip-strip 商家侧零用（超管在用）；ops-*/report-* 约 110 行全局泄漏。
- 影响：改全局怕误伤三端；组件不可独立迁移。
- 建议：拆 `tokens.css / element-overrides.css / page-primitives.css`，ops/report 移回对应页或共享 css 文件（已有 share.css 先例）；PageHeader 样式收回组件 scoped（弹出层类除外）。
- 工作量：M（1 天，机械搬运+截图回归）。依赖：无。验收：main.css <300 行且只含 token 与基础覆盖。

**A-10 门店上下文与商家状态无共享层**
- 位置：10 页自取 stores、14 页读 authStore.merchant、Layout 本地 merchant ref、6 页直读 localStorage。
- 现状/影响：切页门店选择丢失、各页“全部门店/第一家”口径自理；状态双源致菜单与页面判断不一致（A-02）。
- 建议：store 增加 `stores/currentStoreId/accessState/canWrite/isStaff` 派生与缓存，页面只消费。
- 工作量：M（1–2 天）。依赖：A-02。验收：任一页选门店后切页保持；canWrite 定义只剩 store 一处。

**A-11 OpsDashboard/AI/Share 数据装配偏重**
- 位置：OpsDashboard 18 接口、AIView 1,094 行、useMerchantShare 全量 load。
- 现状：Ops 页签懒加载已做，但首屏体检+页签+门店并发多请求且无取消/竞态保护（切门店快速连点）；Share 设置/复盘页也拉 stats；AI 页场景预填与生成逻辑同文件。
- 影响：慢网白屏感、旧响应覆盖新筛选的风险。
- 建议：请求加 AbortController/序号守卫（订单页已有 coordinator 先例可复用）；Share 按页拆 loadStats/loadConfig；AI 拆场景 composable。
- 工作量：M。依赖：A-10。验收：快速切门店/页签无旧数据回闪；Share 设置页只发 config 请求。

**A-12 图表三套手写实现，组件耦合业务字段**
- 位置：OpsTrendChart/OpsCalendarHeat、Dashboard 内联 SVG、OpsDashboard 横条、Share 漏斗。
- 现状：无图表库（体积上合理）；但折线两套、条形两套；CalendarHeat 字段写死商家+超管两域；无刻度轴、读屏弱。
- 影响：口径标注（归一化/手工录入）靠各页自觉，易漏注。
- 建议：Dashboard 折线改用 OpsTrendChart 单线模式；抽 BarRow/Funnel 组件并内置口径注脚插槽；CalendarHeat 改 props 映射（value/label/badges）去业务字段。
- 工作量：M（1 天）。依赖：无。验收：商家侧折线实现只剩一套；图表均有 aria-label 与口径注。

### P3

**A-13 权限派生散落各页**：canWrite 在 12 页重复 `merchantCanWriteBusiness(authStore.merchant)`，isBasicFree 另有两种写法。建议随 A-10 收进 store getter。工作量 S（随 A-10）。验收：grep 页面内 merchantCanWriteBusiness 为 0。

**A-14 小工具重复定义**：formatMoney 7 页、statusLabel 9 页、statusType 5 页、loadStores 6 页、formatDate 4 页。建议收敛 utils 并删本地版。工作量 S–M。验收：同名本地定义清零。

**A-15 目录与命名混放**：`views/merchants/` 含超管页 MerchantsView/MerchantDetailView（1,462 行）；MerchantMonthlyReviewView 已非路由页仍在根目录。建议超管页移 `views/platform/` 或加 admin 前缀，嵌入组件移 components。工作量 S（改 import+测试字符串）。验收：目录即端别。

**A-16 测试以源码字符串匹配为主**：navigation.test 等大量 `includes/doesNotMatch` 钉写法，改名即红、行为覆盖弱；main.js 手工维护 Element Plus 注册表（约 50 组件三处清单）。建议：权限矩阵/菜单生成改行为单测（A-01/A-05 产物），EP 注册表加脚本校验或改按需插件。工作量 M。验收：菜单矩阵有行为测试；漏注册组件构建期可发现。

## 建议顺序

1. A-01 + A-02 + A-10（权限可见性与状态/请求单点化，先止血不一致）
2. A-05 + A-06（导航单一事实源，顺带面包屑全覆盖）
3. A-08 + A-07 + A-09（规范重写、删死组件、拆 main.css）
4. A-03 + A-04 分批（Layout 与大页拆分，随业务迭代）
5. A-11/A-12/A-13~A-16 渐进
