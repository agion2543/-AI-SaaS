# AI-SaaS UI 大改设计规范（草稿）v1.0

- 日期：2026-11-28
- 基线：开发主线 `dev/mainline`，HEAD `fee586b`（工作区 `本地工作区文件（未进仓库）`），只读盘点，未改任何代码。
- 依据：产品方向 v2（2026-11-27，含 §6 补充）、GPT《SaaS 平台端功能架构与权限规划 V1.0》（当目标地图用，不当施工单）、P1/P2/P3 执行小结、前端现状清点（PC `views/` 51 个 `.vue`，移动端 `mobile/` 20 个 `.vue`，行数与页签数均为 `wc -l` + `grep` 实测）。
- 性质：草稿，供用户审阅后才动手改页。**本轮只改布局与导航，不改功能、不改接口、不改权限逻辑。**

## 设计原则（先定规矩，再动手）

1. **沿用现有视觉语言，不另起一套。** 现有蓝系 token、深色侧栏、`.page-card` 卡片、Element Plus / Vant 组件都已跑通，规范是把它们写下来、统一起来，不是换风格。
2. **拆页不拆功能。** 页签变子页、区段变子页时，组件与接口原样搬过去，只改挂载位置与导航。一次只动一页，改一页测一页。
3. **导航按权限与订阅状态动态显示的机制不变。** 超管端四类权限（`read_only / operations / finance / system_admin`）+ 超管身份、商家端订阅守卫（过期只读、暂停锁屏、待审核仅放行指定页）全部保留，只加二级结构。
4. **手机优先的是商家移动端与顾客端，PC 端是效率优先。** 两端不互相抄布局。

---

## §1 页面清单

### 1.1 超管端（PC，`AdminLayout.vue`，`/admin/*`，21 条路由）

当前菜单是**平铺分组、无二级子菜单**（`el-menu-item` 直列，分组只是一个标题 div），按权限动态显示 4 个分组。

| # | 页面文件（行数） | 路由 | 菜单位置 | 功能一句话 | 内容是否过重 |
|---|---|---|---|---|---|
| A1 | `views/dashboard/DashboardView.vue`（724） | `/admin/dashboard` | 只读查询 / 运营总览 | 平台收入结构、趋势、商家排行、风险预警、结算退款巡检、审计总览 | **过重**：4 页签（最近结算/退款/商品/订单）+ 7 个 DataPanel |
| A2 | `views/system/FollowUpTodosView.vue`（322） | `/admin/todos` | 运营管理 / 待办中心 | 风险、退款、结算、复查待办列表，按优先级排序 | 中等，单表 |
| A3 | `views/merchants/MerchantsView.vue`（579） | `/admin/merchants` | 运营管理 / 商家运营（只读账号见“商家资料”） | 商家列表、筛选、状态管理与入驻入口 | 较重：多筛选 + 大表（26 列） |
| A4 | `views/merchants/MerchantDetailView.vue`（1296） | `/admin/merchants/:id` | 无菜单入口，从商家列表点进 | 单个商家全貌：运营概览、结算、门店订单、退款、订阅、审计、跟进 | **过重**：7 页签（运营概览/结算记录/门店订单/退款记录/订阅记录/操作审计/跟进记录） |
| A5 | `views/platform/GroupBuyLinksView.vue`（139） | `/admin/group-buy-links` | 运营管理 / 团购入口审核（只读账号见“团购入口”） | 审核商家提交的抖音/美团团购链接，暂停与恢复 | 轻 |
| A6 | `views/users/UsersView.vue`（361） | `/admin/users` | 运营管理 / 顾客运营（只读账号见“顾客数据”） | 顾客资料与消费沉淀列表、状态维护 | 中等 |
| A7 | `views/packages/PackagesView.vue`（420） | `/admin/packages` | 财务管理 / 平台套餐 | 商家月付/年付套餐方案配置 | 中等 |
| A8 | `views/orders/SubscriptionRevenueView.vue`（1016） | `/admin/subscriptions` | 财务管理 / 订阅营收 | 订阅收款待确认、收入、到期续费管理 | **过重**：无页签但多张大表（84 个列定义），待确认表操作列 250px |
| A9 | `views/orders/OrdersView.vue`（809） | `/admin/orders` | 财务管理 / 订单与支付 | 订阅收款待确认、异常中心、订单/支付/退款记录 | **过重**：5 页签（订阅收款待确认/异常中心/订单列表/支付记录/退款记录） |
| A10 | `views/platform/RefundReconciliationView.vue`（242） | `/admin/refund-reconciliations` | 财务管理 / 退款异常核对 | 逾期预留退款的人工核对、凭证与核验 | 轻 |
| A11 | `views/cards/CardsView.vue`（193） | `/admin/cards` | 财务管理 / 卡密工具 | 生成和查看订阅兑换卡密 | 轻 |
| A12 | `views/system/AuditLogsView.vue`（767） | `/admin/audit-logs` | 系统管理 / 操作审计 | 审核、退款与配置变更的操作留痕查询 | 较重：大表多筛选 |
| A13 | `views/system/SystemView.vue`（1427） | `/admin/system` | 系统管理 / 系统配置 | 运营健康巡检、配置检查、备份入口、AI 模块预留、系统配置 | **过重**：健康摘要 + 多巡检卡片 + 上线检查 + 备份 + AI 预留 + 配置，区段极多 |
| A14 | `views/system/PlatformCostView.vue`（2373） | `/admin/platform-costs` | 系统管理 / 平台成本核算（仅超管） | 平台全部成本核算 | **全站最重**：9 页签 + 期间核算 + 费用录入表单 + 费用表/冲正表/月度汇总表（见 1.5） |
| A15 | `views/system/AnnouncementsView.vue`（199） | `/admin/announcements` | 系统管理 / 平台公告（仅超管） | 发布系统更新、促销与价格变动公告 | 轻 |
| A16 | `views/system/MaintenancePlansView.vue`（186） | `/admin/maintenance-plans` | 系统管理 / 维护计划（仅超管） | 排期维护窗口与在途订单安全 | 轻 |
| A17 | `views/platform/RefundReviewView.vue`（284） | `/admin/refund-reviews` | 系统管理 / 退款复核（仅超管） | 超阈值退款的通过/拒绝复核与阈值管理 | 轻 |
| A18 | `views/platform/MerchantReviewView.vue`（208） | `/admin/merchant-reviews` | 系统管理 / 商家入驻审核（仅超管） | 待审核商家的通过/拒绝与拒绝原因 | 轻 |
| A19 | `views/platform/SupportTicketsView.vue`（333） | `/admin/support-tickets` | 系统管理 / 服务工单（仅超管） | 处理商家服务请求、状态流转与回复 | 轻 |
| A20 | `views/system/AdminAccessView.vue`（212） | `/admin/access` | 系统管理 / 账号与权限（仅超管） | 管理员账号、角色与权限组 | 轻 |
| A21 | `views/system/AdminAccessRestrictedView.vue`（19） | `/admin/limited-access` | 无菜单入口，无权限账号的落点页 | 提示当前账号尚未分配后台权限 | 极轻 |

另有登录页 `views/auth/LoginView.vue`（`/login`）与顶层重定向（`/`、`/dashboard`、`/users`、`/packages`、`/orders`、`/cards`、`/system` 均重定向到对应 `/admin/*`）。

### 1.2 商家 PC 端（`MerchantLayout.vue`，`/merchant/*`，18 条路由）

菜单结构：4 个分组标题（订单 / 门店与商品 / 活动与效果报告 / 订阅）+ **1 个二级子菜单“更多功能”（8 项，全站唯一的二级菜单）**。除特别注明外，全部 `meta: { requiresMerchantAuth: true, allowExpiredReadOnly: true }`（订阅过期后只读）。

| # | 页面文件（行数） | 路由 | 菜单位置 | 功能一句话 | 内容是否过重 |
|---|---|---|---|---|---|
| B1 | `views/merchants/MerchantDashboardView.vue`（1444） | `/merchant/dashboard` | 活动与效果报告 / 经营概览 | 今日经营日报、优先动作、顾客资产、热销/低动销商品、最近订单与线索 | **过重**：无页签但 7 个区段 + 4 个指标卡 + 多表 |
| B2 | `views/merchants/MerchantOrdersView.vue`（1819） | `/merchant/orders` | 订单 / 订单管理 | 扫码订单列表、状态筛选、确认收款/接单/完成/退款处理 | **过重**：状态 tab + 多筛选 + 批量操作大表 |
| B3 | `views/merchants/MerchantOrderDetailView.vue`（1721） | `/merchant/orders/:id` | 无菜单入口，从订单列表点进 | 单订单详情、订单小票打印、售后退款 | **过重**：详情/小票/售后三合一长页 |
| B4 | `views/merchants/MerchantFinanceView.vue`（1021） | `/merchant/finance` | 订单 / 财务对账 | 收入明细、异常核对、退款售后、结算记录 | **过重**：4 页签（收入明细/异常核对/退款售后/结算记录） |
| B5 | `views/merchants/MerchantStoresView.vue`（707） | `/merchant/stores` | 门店与商品 / 门店管理 | 门店新增/编辑、营业设置、桌位扫码点餐二维码打印 | 较重：含桌码打印弹窗 |
| B6 | `views/merchants/MerchantStoreProductsView.vue`（1566） | `/merchant/stores/:storeId/products` | 无菜单入口，从门店管理点进 | 按门店管理商品（上下架、排序、图片、价格） | **过重**：单页商品全量管理 |
| B7 | `views/merchants/MerchantPromotionsView.vue`（1330） | `/merchant/promotions` | 活动与效果报告 / 优惠活动 | 满减与自定义折扣活动的创建、编辑、删除 | 较重：大表 + 680px 编辑弹窗 |
| B8 | `views/merchants/MerchantShareView.vue`（1299） | `/merchant/share` | 活动与效果报告 / 裂变效果报告 | 分享裂变计数、券核销概览、AI 复盘、裂变设置、海报预览、营销动作 | **过重**：8 个内容区段 + 1 条 AI 草稿提示横幅（实测 9 个 h2 标题） |
| B9 | `views/merchants/MerchantCouponsView.vue`（384） | `/merchant/coupons` | 活动与效果报告 / 券包 / 核销（无 `allowExpiredReadOnly`，过期即拦） | 券包创建管理与顾客核销 | 中等 |
| B10 | `views/merchants/MerchantSubscriptionView.vue`（722） | `/merchant/subscription` | 订阅 / 订阅状态 / 续费（`allowExpiredSubscription`） | 当前订阅、续费升级、卡密兑换、付款提醒、入驻审核状态 | 中等：3 个区段 |
| B11 | `views/merchants/MerchantGroupBuyView.vue`（345） | `/merchant/group-buy` | 更多功能 / 外部团购跳转入口 | 配置抖音/美团团购链接 | 轻 |
| B12 | `views/merchants/MerchantPromotionCalculatorView.vue`（556） | `/merchant/promotion-calculator` | 更多功能 / 促销测算 | 单场活动测算（满减/折扣效果预估） | 中等，单功能 |
| B13 | `views/merchants/MerchantAIView.vue`（1890） | `/merchant/ai` | 更多功能 / AI 经营分析（无 `allowExpiredReadOnly`，过期即拦） | AI 经营驾驶舱：今日行动清单、裂变海报闭环、短视频脚本与商品优化生成器、商品经营信号 | **过重**：无页签但 7 个面板，1890 行；与经营看板职能重叠（见 §2.2） |
| B14 | `views/merchants/MerchantOpsDashboardView.vue`（502） | `/merchant/ops-dashboard` | 更多功能 / 经营看板（无 `allowExpiredReadOnly`，过期即拦） | 每日总结、活动复盘、商品体检、沉睡顾客、内容脚本、建议执行 | **过重**：6 页签（见 1.5） |
| B15 | `views/merchants/MerchantAnnouncementsView.vue`（80） | `/merchant/announcements` | 更多功能 / 平台公告（另有 `allowNoSubscription`） | 查看平台公告列表 | 轻 |
| B16 | `views/merchants/MerchantTicketsView.vue`（178） | `/merchant/tickets` | 更多功能 / 我的工单（另有 `allowNoSubscription`） | 提交工单、查看处理进度与回复 | 轻 |
| B17 | `views/merchants/MerchantPaymentSettingsView.vue`（671） | `/merchant/payment-settings` | 更多功能 / 收款设置 | 微信支付配置、收款二维码等 | 中等 |
| B18 | `views/merchants/MerchantProfileView.vue`（221） | `/merchant/profile` | 更多功能 / 商家信息（暂停时仍可进，`subscriptionPaused` 才禁用） | 商家资料查看与编辑、入驻审核状态与拒绝原因 | 轻 |

另有登录页 `MerchantLoginView.vue`（`/merchant/login`）、注册页 `MerchantRegisterView.vue`（`/merchant/register`）。守卫规则：待审核（`pending`）商家仅可达 profile、subscription、announcements、tickets，其余跳回 profile；暂停商家在 `MerchantLayout.vue` 内被锁屏拦截（工单/公告除外）。

### 1.3 商家移动端（`mobile/merchant/`，`router/mobile.js`，`/m/merchant/*`，13 条路由 + 登录/注册）

底部 4 个 Tab（`MerchantLayout.vue` 的 `van-tabbar`，`fixed` + 安全区）：**首页 / 订单 / 商品 / 我的**。非 Tab 页靠首页九宫格、“我的”页 cell 与直接跳转进入。父路由 `meta: { requiresAuth: true }`；除注明外子路由均有 `allowExpiredReadOnly: true`。

| # | 页面文件（行数） | 路由 | 菜单位置 | 功能一句话 | 内容是否过重 |
|---|---|---|---|---|---|
| C1 | `mobile/merchant/MerchantHome.vue`（707） | `/m/merchant/home` | 底部 Tab：首页 | 首页总览：AI 助手卡片、经营与活动概览、订单收款速览、日常管理九宫格、待处理订单、本月订单收款、团购链接点击 | **移动端最重**：7 个区段 + 待处理订单列表 + 团购统计 |
| C2 | `mobile/merchant/MerchantOrders.vue`（539） | `/m/merchant/orders` | 底部 Tab：订单 | 订单列表，按状态筛选，接单/退款处理 | 较重：6 个状态 tab（全部/待付款/待处理/进行中/已完成/已退款） |
| C3 | `mobile/merchant/MerchantOrderDetail.vue`（516） | `/m/merchant/orders/:id` | 无 Tab，从订单列表点进 | 单订单详情与处理 | 中等 |
| C4 | `mobile/merchant/MerchantProducts.vue`（604） | `/m/merchant/products` | 底部 Tab：商品 | 按门店切换的商品管理 | 较重：多门店时顶部为门店 tab |
| C5 | `mobile/merchant/MerchantMine.vue`（76） | `/m/merchant/mine` | 底部 Tab：我的 | 我的页：入驻审核状态、我的工单、账户与设置、订阅与业务状态 4 个入口 | 轻，纯入口页 |
| C6 | `mobile/merchant/MerchantStores.vue`（324） | `/m/merchant/stores` | 无 Tab、无九宫格入口，仅直接路由/代码跳转可达 | 门店管理 | 中等 |
| C7 | `mobile/merchant/MerchantFinance.vue`（379） | `/m/merchant/finance` | 无 Tab；`navigation.js` 将其归到“订单”Tab 高亮 | 订单汇总（标题为“订单汇总”，即移动端对账页） | 中等 |
| C8 | `mobile/merchant/MerchantGroupBuy.vue`（541） | `/m/merchant/group-buy` | 无 Tab，从首页“管理外部团购跳转”按钮进入 | 团购渠道链接配置 | 中等 |
| C9 | `mobile/merchant/MerchantCoupons.vue`（441） | `/m/merchant/coupons` | 无 Tab，从首页九宫格“优惠券”进入（无 `allowExpiredReadOnly`，过期即拦） | 优惠券管理 | 中等：4 个状态 tab |
| C10 | `mobile/merchant/MerchantAI.vue`（500） | `/m/merchant/ai` | 无 Tab，从首页 AI 助手卡片进入（无 `allowExpiredReadOnly`，过期即拦） | 商擎 AI 运营助手（标题自述“未接入”） | 中等 |
| C11 | `mobile/merchant/MerchantSettings.vue`（379） | `/m/merchant/settings` | 无 Tab，从首页设置图标/九宫格“商家设置”/我的页“账户与设置”进入（无 `allowExpiredReadOnly`，过期即拦） | 商家资料、账号安全、支付设置、通知设置（暂未接入）、关于/帮助/清缓存 | 中等：4 个 cell 分组 |
| C12 | `mobile/merchant/MerchantTickets.vue`（230） | `/m/merchant/tickets` | 无 Tab，从我的页“我的工单”进入（另有 `allowNoSubscription`） | 提交与查看工单 | 轻 |
| C13 | `mobile/merchant/MerchantSubscription.vue`（416） | `/m/merchant/subscription` | 无 Tab，从首页订阅按钮/我的页进入（`allowSubscriptionLanding`） | 订阅与业务状态、续费 | 中等 |

另有登录页 `MerchantLogin.vue`、注册页 `MerchantRegister.vue`。已知小缺陷：工单页（tickets）在 `utils/navigation.js` 的 `getMerchantMobileActiveTab` 里没有任何分支，落到默认 `return 0`，打开工单页时底部错误高亮“首页”。移动端**没有经营看板、裂变分享、促销测算、收款设置、公告页**的对应页面（PC 独有）。

### 1.4 顾客端（扫码点单 H5，无导航菜单，扫码直达）

分两套：PC 路由下的桌面端“手机框”页（无需登录）与移动端 Vant 原生流程（`/m/store/*`，无需登录）。

| # | 页面文件（行数） | 路由 | 功能一句话 | 内容是否过重 |
|---|---|---|---|---|
| D1 | `views/customer/CustomerStoreView.vue`（2590） | `/customer/store/:storeId`（PC 路由） | 桌面端渲染的手机框扫码点单页：门店信息、同桌共享购物车、促销、团购入口、推荐、选购下单 | **过重**：单文件 2590 行，全站最大单文件 |
| D2 | `views/customer/CustomerOrderSuccessView.vue`（2058） | `/customer/order-success`、`/customer/orders/:orderNo`（PC 路由，共用同一组件） | 下单成功与订单状态查看页 | **过重**：单文件 2058 行 |
| D3 | `mobile/customer/CustomerStore.vue`（570） | `/m/store/:storeId` | 移动端门店浏览与选购 | 中等 |
| D4 | `mobile/customer/CustomerCart.vue`（496） | `/m/cart/:storeId` | 购物车确认 | 中等，单功能 |
| D5 | `mobile/customer/CustomerOrderConfirm.vue`（483） | `/m/order/confirm` | 确认订单与支付 | 中等，单功能 |
| D6 | `mobile/customer/CustomerOrderStatus.vue`（622） | `/m/order/:orderNo` | 订单详情与状态跟踪 | 中等 |

附：用户付费中心（portal，不属四端但同属 PC 路由）——`layout/UserLayout.vue` 顶栏 3 个链接（套餐购买/我的订单/个人中心）：`UserPackagesView.vue`（`/portal/packages`）、`UserPayView.vue`（`/portal/pay`，需登录）、`UserOrdersView.vue`（`/portal/orders`，需登录）、`UserProfileView.vue`（`/portal/profile`，需登录）、`UserLoginView.vue`（`/portal/login`）、`ForgotPasswordView.vue`（`/portal/forgot-password`）、`PaymentReturnView.vue`（`/payment/return`，需登录）。均为轻量单功能页。

### 1.5 P1–P3 新增/大改页面核对

| 任务所指页面 | 实际文件 | 路由 | 菜单位置 | 核对结果 |
|---|---|---|---|---|
| 成本中心页 | `views/system/PlatformCostView.vue`（2373 行） | `/admin/platform-costs`（仅超管） | 超管端 / 系统管理 / 平台成本核算 | **纠正前提：不是六个页签，是 9 个**——用量统计、模型价格表、供应商账单、商家预算、预算预警、紧急关闭、时间成本、收入台账、MRR 与保本；页签上方还有总览统计、期间核算（6 项）、费用录入表单、费用表、冲正表、月度汇总表。**全站最重，首选拆分对象** |
| 经营看板页 | `views/merchants/MerchantOpsDashboardView.vue`（502 行） | `/merchant/ops-dashboard`（无过期只读） | 商家 PC 端 / 更多功能 / 经营看板 | 6 个页签属实：每日总结、活动复盘、商品体检、沉睡顾客、内容脚本、建议执行 |
| 退款复核页 | `views/platform/RefundReviewView.vue`（284 行） | `/admin/refund-reviews`（仅超管） | 超管端 / 系统管理 / 退款复核 | 轻量，单表 + 详情抽屉 + 拒绝弹窗 |
| 入驻审核页 | `views/platform/MerchantReviewView.vue`（208 行） | `/admin/merchant-reviews`（仅超管） | 超管端 / 系统管理 / 商家入驻审核 | 轻量 |
| 工单页（超管） | `views/platform/SupportTicketsView.vue`（333 行） | `/admin/support-tickets`（仅超管） | 超管端 / 系统管理 / 服务工单 | 轻量 |
| 工单页（商家 PC） | `views/merchants/MerchantTicketsView.vue`（178 行） | `/merchant/tickets` | 商家 PC 端 / 更多功能 / 我的工单 | 轻量 |
| 工单页（商家移动） | `mobile/merchant/MerchantTickets.vue`（230 行） | `/m/merchant/tickets` | 移动端无 Tab，我的页“我的工单”进入 | 轻量 |
| 商家列表页 | `views/merchants/MerchantsView.vue`（579 行） | `/admin/merchants` | 超管端 / 运营管理 / 商家运营 | 详情页 `MerchantDetailView.vue`（1296 行，7 页签）无菜单入口 |
| 营收页 | `views/orders/SubscriptionRevenueView.vue`（1016 行） | `/admin/subscriptions` | 超管端 / 财务管理 / 订阅营收 | 无页签但多张大表，**过重** |

### 1.6 过重页汇总（需要拆二级菜单或拆页）

| 优先级 | 页面 | 过重原因 | 拆法方向（详见 §2） |
|---|---|---|---|
| 1 | 超管成本中心 A14（2373 行） | 9 页签 + 期间核算 + 费用录入 + 3 张表 | 拆成 6 个子页，挂二级菜单 |
| 2 | 超管系统配置 A13（1427 行） | 健康摘要 + 多巡检卡片 + 上线检查 + 备份 + AI 预留 + 配置 | 按区段拆成 3 个子页 |
| 3 | 超管商家详情 A4（1296 行） | 7 页签 | 页签变左侧二级导航（不拆路由，先拆视觉层级） |
| 4 | 超管订阅营收 A8（1016 行） | 多张大表，待确认表操作列 250px | 拆成“待确认 / 收入 / 到期续费”3 个子页 |
| 5 | 超管订单与支付 A9（809 行） | 5 页签 | 异常中心独立成页，其余 4 页签保留 |
| 6 | 超管运营总览 A1（724 行） | 4 页签 + 7 个 DataPanel | 4 页签保留，只做版式收敛（指标卡 4 列改 2×2） |
| 7 | 商家 AI 经营分析 B13（1890 行） | 7 个面板，与经营看板职能重叠 | 按 §6 决定 4：合并或瘦身为生成工具页 |
| 8 | 商家经营概览 B1（1444 行） | 7 个区段 + 4 指标卡 + 多表 | 区段分组折叠，首屏只留日报 + 优先动作 |
| 9 | 商家订单管理 B2（1819 行） | 状态 tab + 多筛选 + 批量操作大表 | 保留单页，只做筛选区折叠与列宽收敛 |
| 10 | 商家订单详情 B3（1721 行） | 详情/小票/售后三合一长页 | 拆成详情主区 + 售后抽屉（小票打印保留） |
| 11 | 商家商品管理 B6（1566 行） | 单页商品全量管理 | 保留单页，工具栏与筛选区收敛 |
| 12 | 商家裂变效果 B8（1299 行） | 8 个区段 + 1 横幅 | 按“看数 / 设置 / 复盘”拆成 3 个子页 |
| 13 | 商家财务对账 B4（1021 行） | 4 页签 | 4 页签保留，只做版式收敛 |
| 14 | 移动端首页 C1（707 行） | 7 个区段 + 待处理订单列表 + 团购统计 | 首页瘦身（见 §2.3） |
| 15 | 顾客端 PC 两页 D1/D2（2590/2058 行） | 单文件过大 | **冻结不动**（见 §2.4），移动端 4 步流程只做视觉打磨 |

---

## §2 导航结构

现状问题一句话：超管端 4 个分组是平铺的，系统管理一组塞了 9 项（其中 7 项仅超管）；商家 PC 端唯一的二级菜单“更多功能”装了 8 项，P1–P3 的 AI、经营看板、工单、公告全藏在里面；移动端首页 7 个区段，工单页底部高亮还是错的。

新导航的共同规则：

- 一级分组不超过 6 个；一个二级子菜单不超过 6 项；超过就再拆一级，不要往一个子菜单里硬塞。
- 菜单项一律“标题 + 一句话说明”（沿用 `AdminLayout.vue` 现有的 `title + description` 写法），不要只剩标题。
- 菜单不带图标（现有 PC 端菜单就是纯文字，沿用；移动端底部 Tab 沿用 Vant 自带图标 `home-o / orders-o / shop-o / manager-o`）。
- 权限与订阅守卫逻辑不变：超管端仍按 `read_only / operations / finance / system_admin` 四类权限 + 超管身份动态拼装（无权限的分组整组隐藏）；商家端仍按订阅状态守卫（过期只读、暂停锁屏、待审核仅放行指定页）。
- 路由 path 不变（只改菜单挂载位置）；页签变子页时，新子页用平铺子路由（如 `/admin/platform-costs/usage`），旧页签路由保留重定向一期，避免书签与截图链接失效。

### 2.1 超管端新导航树（PC，`AdminLayout.vue`）

现有 4 个分组改为 6 个分组，其中 2 个分组带二级子菜单。`el-sub-menu` 已在商家端验证过可用，直接复用同一写法。

```
平台总览
├── 运营总览            /admin/dashboard          （read_only）
└── 待办中心            /admin/todos              （operations）
商家管理
├── 商家运营            /admin/merchants          （operations；只读账号见“商家资料”）
├── 团购入口审核        /admin/group-buy-links    （operations；只读账号见“团购入口”）
└── 顾客运营            /admin/users              （operations；只读账号见“顾客数据”）
财务
├── 平台套餐            /admin/packages           （finance）
├── 订阅营收            /admin/subscriptions      （finance；拆 3 子页，见下）
├── 订单与支付          /admin/orders             （finance；异常中心独立成页）
├── 退款异常核对        /admin/refund-reconciliations （finance）
├── 退款复核            /admin/refund-reviews     （仅超管；从系统管理移入——它是财务流程）
└── 卡密工具            /admin/cards             （finance）
成本与经营（新增一级分组，仅超管；原“平台成本核算”单页拆开）
├── 平台支出            /admin/platform-costs/expenses   （费用录入表单 + 费用表 + 冲正表 + 月度汇总表）
├── AI 用量与账单       /admin/platform-costs/ai-usage   （用量统计 / 模型价格表 / 供应商账单）
├── AI 预算与风控       /admin/platform-costs/ai-budget  （商家预算 / 预算预警 / 紧急关闭）
├── 时间成本            /admin/platform-costs/time-logs
├── 收入台账            /admin/platform-costs/income
└── MRR 与保本          /admin/platform-costs/mrr
审核与服务（新增一级分组，仅超管）
├── 商家入驻审核        /admin/merchant-reviews
└── 服务工单            /admin/support-tickets
系统管理
├── 操作审计            /admin/audit-logs         （system_admin）
├── 系统配置            /admin/system             （system_admin；拆 3 子页，见下）
├── 平台公告            /admin/announcements      （仅超管）
├── 维护计划            /admin/maintenance-plans  （仅超管）
└── 账号与权限          /admin/access             （仅超管）
```

拆法说明（只列需要拆的）：

- **成本中心（A14，9 页签 → 6 子页）**：原页上方还有总览统计与期间核算（6 项），拆法是把“期间核算 + 总览统计”做成 6 个子页各自的页头指标卡（每个子页只留自己相关的 2–3 个数字），不再全页共用一套；费用录入表单只留在“平台支出”子页；9 个页签按业务归属分进 6 个子页（AI 的 6 个页签按“看账”和“控费”分成两页，是因为预算、预警、紧急关闭是一组风控操作，和用量、价格、账单的只读查看不是同一动线）。原路由 `/admin/platform-costs` 保留，重定向到 `/admin/platform-costs/expenses`。
- **系统配置（A13，1427 行 → 3 子页）**：`系统配置 / 巡检与备份 / AI 模块`。健康摘要与运营健康巡检归“巡检与备份”（含备份入口与上线检查）；站点与策略配置归“系统配置”；AI 模块预留单独一页（现状只有预留内容，页内写明“未接入”即可，不展开）。
- **订阅营收（A8，1016 行 → 3 子页）**：`待确认收款 / 收入记录 / 到期与续费`。待确认表操作列 250px 是全站最宽的操作列，拆页后该页只留待确认一张表，操作列收敛到 160px 以内。
- **订单与支付（A9，5 页签）**：只把“异常中心”独立成页（`/admin/orders/anomalies`），其余 4 页签（订阅收款待确认/订单列表/支付记录/退款记录）保留在原页——这 4 个本就是同一张流水的四种视角，拆开反而要来回跳。
- **商家详情（A4，7 页签）与运营总览（A1，4 页签 + 7 个 DataPanel）**：本轮不拆路由，只做视觉层级收敛——7 页签改成左侧二级导航（`el-menu` 竖排，沿用侧栏样式缩小一号），DataPanel 从 7 个减到 4 个指标卡 + 其余进“更多指标”折叠区。改完仍是单页，下一批再视情况拆路由。
- **只读账号的“只读查询”分组保留**：仅 `read_only` 的账号仍看到“只读查询”分组（运营总览、商家资料、团购入口、顾客数据 4 项）；有 `operations` 权限时商家/团购/顾客改由“商家管理”分组展示，不重复出现（现状逻辑不变）。

### 2.2 商家 PC 端新导航树（`MerchantLayout.vue`）

现状：4 个分组标题 + “更多功能”二级子菜单装 8 项。改法是**把“更多功能”拆成两个二级子菜单，并把经营看板与 AI 经营分析提升到一级分组**，其余不动。

```
订单
├── 订单管理            /merchant/orders
└── 财务对账            /merchant/finance          （4 页签保留，只做版式收敛）
门店与商品
└── 门店管理            /merchant/stores
活动与效果报告
├── 经营概览            /merchant/dashboard        （首屏只留日报 + 优先动作，其余区段折叠）
├── 经营看板            /merchant/ops-dashboard    （从“更多功能”提升；6 页签保留）
├── AI 经营分析         /merchant/ai              （从“更多功能”提升；按 §6 决定 4，合并或瘦身）
├── 优惠活动            /merchant/promotions
├── 裂变效果报告        /merchant/share            （按“看数 / 设置 / 复盘”拆 3 子页）
└── 券包 / 核销         /merchant/coupons
经营工具（二级子菜单，替代“更多功能”的一半）
├── 促销测算            /merchant/promotion-calculator
└── 外部团购跳转入口    /merchant/group-buy
服务与设置（二级子菜单，替代“更多功能”的另一半）
├── 平台公告            /merchant/announcements
├── 我的工单            /merchant/tickets
├── 收款设置            /merchant/payment-settings
└── 商家信息            /merchant/profile
订阅
└── 订阅状态 / 续费     /merchant/subscription
```

改法说明：

- **AI 页与经营看板的关系（方向 v2 §6 的要求）**：方向 v2 定了“商家端 AI 不做对话入口，改成效果看板/效果报表式展示”。现状是两个并存的页面：`MerchantAIView.vue`（1890 行，场景工作室式，含短视频脚本生成器、海报闭环等 7 个面板）与 `MerchantOpsDashboardView.vue`（502 行，6 页签的效果报表）。本规范不替用户定合并方案，只定两条硬规则：① 两页不得各讲一套数——每日总结、商品体检、建议执行以经营看板为准，AI 页不得另算一份；② 生成类工具（短视频脚本、海报草稿）只留在一个入口。合并或瘦身见 §6 决定 4，定了再动手。
- **裂变效果报告（B8，8 区段 + 1 横幅 → 3 子页）**：`看数`（分享活动计数概览 / 优惠券核销概览 / 分享活动计数排行 / 最近奖励券）/`设置`（裂变活动设置 / 顾客端海报预览）/`复盘`（AI 活动效果复盘 / 一键可用营销动作）；AI 海报草稿已填入的提示横幅只留在“设置”页。
- **经营概览（B1，1444 行）**：不拆路由，首屏只留“今日经营日报 + 优先动作 + 4 个指标卡”，顾客资产、热销/低动销商品、最近订单与线索收进“更多”折叠区。
- **订单详情（B3，1721 行）**：详情主区保留，售后退款拆成右侧抽屉（`el-drawer`，沿用退款复核页的抽屉写法），小票打印按钮保留在详情主区。
- **订单管理（B2，1819 行）与商品管理（B6，1566 行）**：不拆页，只做筛选区折叠（默认收起高级筛选）与列宽收敛（操作列不超 180px）。

### 2.3 商家移动端新导航（`mobile/merchant/MerchantLayout.vue`，Vant）

底部 4 个 Tab 不变（首页 / 订单 / 商品 / 我的），不加第五个 Tab、不做分组菜单。改的是首页内部与两个小缺陷：

```
底部 Tab（不变）
├── 首页    /m/merchant/home       （瘦身，见下）
├── 订单    /m/merchant/orders     （6 个状态 tab 保留）
├── 商品    /m/merchant/products   （按门店切换保留）
└── 我的    /m/merchant/mine       （4 个入口保留：入驻审核状态、我的工单、账户与设置、订阅与业务状态）
```

- **首页瘦身（C1，707 行 7 区段 → 4 区）**：保留 AI 助手卡片、订单收款速览、待处理订单、本月订单收款；“经营与活动概览”与“团购链接点击”合并进订单收款速览下方的一行小字链接（点进团购页看详情）；“日常管理”九宫格保留，但把**门店管理补进九宫格**（现状门店页无可见入口，待核实——见附录）。
- **修两个导航缺陷**：① `utils/navigation.js` 的 `getMerchantMobileActiveTab` 加 tickets 分支，工单页打开时底部高亮“我的”（工单入口在我的页）；② `MerchantFinance.vue`（订单汇总）目前归到“订单”Tab 高亮，保留（合理）。
- **移动端没有的页面，本轮不补**：经营看板、裂变分享、促销测算、收款设置、公告页仍是 PC 独有。经营看板移动端只读版放 Phase 3 可选项（只读每日总结 + 建议执行，不做 6 页签全量），是否做见 §6 决定之外的补充说明——默认不做，等商家试点反馈再定。
- **订阅过期与暂停的入口规则不变**：优惠券、AI、设置三页无 `allowExpiredReadOnly`（过期即拦），工单与公告有 `allowNoSubscription`（未订阅可达），首页九宫格入口被拦时保持现有跳转订阅页行为。

### 2.4 顾客端与付费中心

- **顾客端无导航菜单**，扫码直达，4 步流程（门店浏览 → 购物车 → 确认订单 → 订单状态）不变。移动端 4 个页面只做视觉打磨（间距、按钮、空态，见 §3），不动流程、不动字段。
- **PC 端顾客页 D1/D2（2590/2058 行）冻结不动**：它们是桌面端渲染的手机框遗留页，单文件过大，但真实顾客走移动端 H5。本轮不重构、不拆分，只修阻塞性 bug（如有）。是否废弃 PC 端顾客页、统一走移动端 H5，等部署后看真实流量再定（见附录待核实）。
- **付费中心（portal）不动**：顶栏 3 个链接（套餐购买/我的订单/个人中心）+ 7 个轻量单功能页，本轮只统一顶栏样式（与 §3 的顶栏规范对齐），不改结构。

---

## §3 视觉规范

总原则：**规范只写下来现有已跑通的东西，再补少量缺失的约定；不引入新色板、新字体、新图标库、不引入 Tailwind。** 下面所有色值与尺寸均取自 `web/src/styles/main.css`、两套 Layout 的 `<style>` 与 `web/src/styles/mobile.css` 的实测值；新增的只有字号层级中的 h2/h3（现状各页裸写 `h2` 无统一尺寸，本规范定下来）和内容区最大宽度（提案，见 §6 决定 2）。

### 3.1 色板（以 `main.css` 的 `:root` 为准，一字不改）

| 用途 | Token | 色值 | 说明 |
|---|---|---|---|
| 主色 | `--brand` | `#2563eb` | 主按钮、选中态、链接、激活菜单渐变起点 |
| 主色深 | `--brand-strong` | `#0f4da8` | 主按钮 hover |
| 主色浅 | `--brand-soft` | `#dbeafe` | 浅底高亮、空权限提示 |
| 辅助青 | `--brand-cyan` | `#06b6d4` | 激活菜单渐变终点、装饰渐变 |
| 正文 | `--text` | `#0f172a` | 标题与正文 |
| 次要文字 | `--muted` | `#64748b` | 副标题、说明、统计 label |
| 成功 | `--success` | `#22c55e` | 成功、已通过、已完成 |
| 警示 | `--warning` | `#f97316` | 注意：这里是橙色，不是 Element Plus 默认的 `#e6a23c`；沿用本值，不改回默认 |
| 危险 | `--danger` | `#ef4444` | 拒绝、删除、已停用、错误 |
| 边框 | `--border` | `#dce8f5` | 卡片边框、表格描边 |
| 页面底 | `--bg` | `#f4f8fc` | 页面背景（另有顶部径向渐变装饰，见 3.2） |
| 卡片底 | `--panel` | `#ffffff` | 卡片底（实际多为 `rgba(255,255,255,.94)`） |
| 侧栏 | — | `#07182e → #0f2747`（纵向渐变） | 超管与商家 PC 端侧栏底；菜单文字 `#c7d2e5` / `#cfe4ef`，分组标题 `#8fb1d9`（超管）/ `#79aabd`（商家） |
| 移动端底 | — | `#f7f8fa` | Vant 默认底色，沿用 |

状态色使用规则：成功/警示/危险只用于状态与结果（tag、徽标、提示），不用作装饰色；金额正负不用红绿区分（收入与支出都用正文色，前面加 +/- 号与文字说明，避免色盲误读与“红色=亏损”的歧义）；证据等级标签（系统记录/商家自填/外部未接入/模型估算）沿用现有 `el-tag` 类型区分，不新设颜色。

### 3.2 布局栅格与留白

| 位置 | 现状实测值 | 规范 |
|---|---|---|
| 超管侧栏 | 272px，`position: sticky`，全高滚动 | 保留 272px；≤960px 时侧栏变顶栏（现状媒体查询保留） |
| 商家侧栏 | 248px | 保留 248px；≤768px 时变横向滚动菜单（现状保留） |
| 内容区 padding | `20px 24px 30px`（两端一致） | 统一为该值；移动端 `10px 12px 24px` |
| 内容区 gap | 18–20px（两端一致） | 统一 20px（卡片之间、区块之间） |
| 内容区最大宽度 | 无上限，全屏拉伸 | **提案**：1440px 居中（见 §6 决定 2）；不同意则保持全屏 |
| 间距刻度 | 4 / 8 / 12 / 16 / 20 / 24 / 32 | 全站只用这档间距，不再出现 5px、10px、18px 等零散值（改页时顺手收敛） |
| 页面背景 | 顶部径向蓝 + 底部径向青 + 135° 线性渐变 `#f8fbff → #eef4fb` | 保留（两端共用）；移动端用 Vant 默认 `#f7f8fa`，不套 PC 渐变 |

### 3.3 字号层级

| 层级 | 尺寸/字重 | 用途 | 来源 |
|---|---|---|---|
| 品牌字 | 30px / 900，字距 -0.04em | 侧栏品牌（SaaS Admin / Merchant） | 现状 |
| 页头标题 | 28px / 900 | 两端顶栏标题（本地生活商家 AI 运营 SaaS / 商家工作台） | 现状 |
| 页面标题 | 24px / 700（`.page-title`，下边距 16px） | 各页主标题 | 现状（`main.css`） |
| 卡片/区段标题 | **18px / 700（新增约定）** | 卡片标题、区段标题（现状各页裸写 `h2` 无统一尺寸，改页时统一收敛到该值） | 新增 |
| 小标题 | **16px / 700（新增约定）** | 卡片内分组标题 | 新增 |
| 正文 | 15px（菜单项）/ 14px（移动端基准） | 正文、表格内容、表单 | 现状 |
| 辅助文字 | 13px | 副标题、菜单说明、卡片副文 | 现状 |
| 分组标签 | 12px / 900，字距 0.14em | 侧栏分组标题（只读查询/运营管理等） | 现状 |
| 统计数值 | 28px / 700（`.stat-value`） | 指标卡数值 | 现状（`main.css`） |
| 统计 label | 14px，`--muted` | 指标卡 label | 现状 |

字体：PC 端 `"Segoe UI", "PingFang SC", sans-serif`（`main.css`）；移动端 `-apple-system, BlinkMacSystemFont, 'Segoe UI', 'PingFang SC', 'Hiragino Sans GB', 'Microsoft YaHei', sans-serif`（`mobile.css`）。不引入新字体。

### 3.4 卡片与表格规范

| 元素 | 规范（现状实测值，统一后全站一致） |
|---|---|
| 页面卡片 `.page-card` | 底 `rgba(255,255,255,.94)`，边框 1px `var(--border)`，圆角 24px，内边距 20px，阴影 `0 18px 48px rgba(15,39,71,.08)` |
| 指标卡 `.stat-card` | 底 `#ffffff → #eef6ff` 145° 渐变，边框 1px `var(--border)`，圆角 22px，内边距 20px，阴影 `0 14px 34px rgba(15,39,71,.06)`；栅格 `.stat-grid`：`repeat(auto-fit, minmax(220px, 1fr))`，gap 16px；一行超过 4 个指标卡时改 2×2 排布，不横向拉满 7 个 |
| 工具栏 `.toolbar` | flex 两端对齐，gap 12px，下边距 16px；左侧放标题/筛选，右侧放主操作按钮；筛选区默认收起高级项（只留 2–3 个常用筛选 + “更多筛选”折叠） |
| 表格 `el-table` | 圆角 18px，描边 1px `var(--border)`；表头底 `#f1f6fd`、文字 `#334155`、字重 800；操作列不超 180px（订阅营收待确认表现状 250px，拆页时收敛）；分页统一放表格下方右对齐（改页时逐页核对，现状个别页位置不一） |
| 表单 | `el-input / el-select / el-textarea` 圆角 12px，描边 `#d8e5f5`；聚焦时描边 `--brand` + 4px `rgba(37,99,235,.1)` 外环；必填项标星号，错误提示用 `el-form` 自带校验，不用自定义红字 |
| 按钮 | 主按钮 `--brand`（hover `--brand-strong`）；次要操作用 `plain` 主按钮（沿用两端顶栏“退出登录”的写法）；危险操作（删除、关闭、拒绝）用 `type="danger"`；同一行最多 1 个实底主按钮，其余用 plain 或 text |
| 菜单项 | 超管 58px 高、商家 48px 高，圆角 14px，上下间距 5px；hover 底 `rgba(37,99,235,.18)`；激活态渐变 `90deg #2563eb → #06b6d4` + 阴影 `0 14px 30px rgba(37,99,235,.3)`；禁用态透明度 0.38 |
| 页签 `el-tabs` | 只用于“同一张数据的不同视角”（如订单列表/支付记录/退款记录），不用于装不相关的功能；超过 4 个页签必须拆子页（成本中心 9 页签、商家详情 7 页签是反例，见 §2） |
| 抽屉/弹窗 | 详情用 `el-drawer`（沿用退款复核页写法），确认操作用 `el-dialog`（拒绝原因、回复工单），删除/不可逆操作用 `el-message-box` 二次确认 |

### 3.5 空状态与加载态

- **空状态**：统一用 `el-empty`（现状 16 个文件在用），一律配一句话原因 + 一个主操作按钮（如“去创建活动”“去添加商品”），不要只有“暂无数据”四个字。移动端用 Vant `van-empty`，同样配操作按钮。
- **加载态**：列表首次加载用 `el-skeleton`（骨架屏）；提交类操作（保存、通过、拒绝、支付确认）用 `ElLoading` 或按钮 `loading` 状态，禁止重复点击；页面切换不做全局 loading。
- **错误态**：接口失败用 `el-alert` 或 `el-message` 提示原因，不用空白页；维护窗口用现有黄色提示条（商家端顶栏下方、顾客端流程内已有，样式不变）。

### 3.6 与现有组件的对应关系（不另起视觉语言）

| 视觉需求 | PC 端用 | 移动端用 | 备注 |
|---|---|---|---|
| 导航菜单 | `el-menu` + `el-menu-item` + `el-sub-menu`（二级菜单已在商家端验证） | `van-tabbar` + `van-tabbar-item`（4 项固定） | 不引入新菜单组件 |
| 页签 | `el-tabs` + `el-tab-pane`（`main.js` 已按需注册） | `van-tabs` | 超过 4 个页签拆子页 |
| 表格/分页 | `el-table` + `el-table-column` + `el-pagination` | `van-list` + `van-pull-refresh`（现状移动端列表写法） | 不混用 |
| 表单 | `el-form` + `el-input` + `el-select` + `el-date-picker` | `van-field` + `van-cell-group` | 各用各端组件 |
| 卡片 | `.page-card` / `.stat-card`（自定义 class，24 个文件在用） | `van-cell-group` + `van-grid`（2 列） | PC 端不用 `el-card`（仅 4 个文件在用，以 `.page-card` 为准统一） |
| 反馈 | `el-message` / `el-message-box` / `el-alert` / `el-dialog` / `el-drawer` | `van-toast` / `van-dialog` / `van-popup` | 各用各端组件 |
| 语言 | `ElConfigProvider` + `zh-cn`（`main.js` 已接） | Vant 默认中文 | 不动 |
| 主题 | `main.css` 的 `:root` 变量（已定义 13 个 token） | **Vant 目前全用默认主题**，未覆盖任何 `--van-*` 变量 | 移动端主色是否统一为 `#2563eb`（只改 `--van-primary-color` 一个变量）见 §6 决定 3 |

---

## §4 分阶段改页计划

总顺序：**先超管端内容最重的几页，再商家 PC 端，最后商家移动端与顾客端。** 每阶段独立成批（小步提交、可单独回滚），每批做完截图对照 + 关键流程走通。**每页只改布局与导航，不改功能、不改接口、不改权限逻辑。**

### Phase 0 — 规范落地（1 批，先做，不动任何页面）

改什么：

- 把 §3 的 token、间距刻度、字号层级写进 `web/src/styles/main.css`（已有的 13 个 token 一字不动，只补注释与缺失的 h2/h3 尺寸约定）；移动端 `--van-primary-color` 按 §6 决定 3 的结果处理（定了再改）。
- 抽一个页头模式：各页主标题 24px/700 + 副标题 13px muted + 右侧主操作按钮（`.toolbar` 已有，只需统一用法，不新增组件）。
- 空状态与加载态的文案规则写进文档（本规范 §3.5），不改代码。

不改什么：任何页面的结构、路由、接口、权限。

验证：`npm run build`（`vite build`）通过 + `go test` + JS 测试全过；截 3 个代表页（超管运营总览、商家经营概览、移动端首页）改前改后对照，视觉应无变化（只做了规范 codify）。

### Phase 1 — 超管端（2–3 批，最重先做）

| 批次 | 改的页 | 改什么 | 不改什么 |
|---|---|---|---|
| 1-1 | 超管导航树 | `AdminLayout.vue` 改成 §2.1 的 6 分组 + 二级子菜单；退款复核从系统管理移入财务分组；新增“成本与经营”“审核与服务”两个分组；只读账号的“只读查询”分组保留 | 分组按权限动态显示的逻辑、路由 path、守卫规则 |
| 1-2 | 成本中心 A14 | 9 页签拆成 6 子页（§2.1 拆法）；期间核算与总览统计拆成各子页页头指标卡；费用录入表单只留平台支出页；原路由重定向到 `/admin/platform-costs/expenses` | 6 个页签内的组件、接口、计算逻辑、权限（仅超管） |
| 1-3 | 系统配置 A13、订阅营收 A8、订单与支付 A9、商家详情 A4、运营总览 A1 | 系统配置拆 3 子页；订阅营收拆 3 子页（待确认表操作列收敛到 160px 内）；订单与支付只把异常中心独立成页；商家详情 7 页签改左侧二级导航（不拆路由）；运营总览 4 页签保留、DataPanel 从 7 个减到 4 指标卡 + 折叠区 | 各页内的数据、接口、筛选逻辑、权限 |

验证（每批）：改前改后截图对照（存 `本地工作区文件（未进仓库）`，新图覆盖旧图时注明）；关键流程走通——超管登录 → 退款复核通过/拒绝 → 发布一条公告 → 成本中心录一笔费用 → 商家详情 7 个分区可达；`go test` + JS 测试 + `vite build` 全过。

### Phase 2 — 商家 PC 端（2 批）

| 批次 | 改的页 | 改什么 | 不改什么 |
|---|---|---|---|
| 2-1 | 商家导航树 | `MerchantLayout.vue` 按 §2.2 重组：经营看板与 AI 经营分析提升到“活动与效果报告”；“更多功能”拆成“经营工具”与“服务与设置”两个二级子菜单；`navigation.js` 的 `getMerchantPcActivePath` 补新子页映射 | 订阅守卫、暂停锁屏、待审核放行规则、路由 path |
| 2-2 | 重页瘦身 | AI 页按 §6 决定 4 执行（合并或瘦身）；经营概览 B1 首屏只留日报 + 优先动作 + 4 指标卡；裂变效果 B8 拆 3 子页；订单详情 B3 售后拆抽屉；订单管理 B2 与商品管理 B6 只做筛选折叠与列宽收敛；财务对账 B4 只做版式收敛 | 各页功能、接口、数据口径、AI 生成逻辑 |

验证（每批）：改前改后截图对照；关键流程走通——商家登录 → 经营看板 6 页签可达 → 创建一个优惠活动 → 下单→接单→确认收款（用演示种子数据走通）；`go test` + JS 测试 + `vite build` 全过。

### Phase 3 — 商家移动端与顾客端（1–2 批）

| 批次 | 改的页 | 改什么 | 不改什么 |
|---|---|---|---|
| 3-1 | 移动端首页 C1、导航缺陷 | 首页 7 区段瘦成 4 区（§2.3）；门店管理补进九宫格（先核实入口，见附录）；`navigation.js` 加 tickets 分支（工单页高亮“我的”）；我的页 4 入口不动 | 底部 4 Tab、订阅守卫、各页功能 |
| 3-2 | 顾客端（可选） | 移动端 4 步流程只做视觉打磨（间距、按钮、空态按 §3.5）；PC 端顾客页 D1/D2 冻结不动 | 下单流程、支付确认、字段、接口 |

验证：手机截图（Playwright 移动端视口或真机截图）改前改后对照；扫码下单全流程走通（进店 → 加购 → 确认订单 → 标记已付 → 商家确认收款）；`go test` + JS 测试 + `vite build` 全过。经营看板移动端只读版本默认不做，等商家试点反馈再定。

---

## §5 明确不做

对照 GPT《SaaS 平台端功能架构与权限规划 V1.0》的 12 个一级菜单与 P0–P4 优先级，本项目现阶段**不做**的项（GPT 的那份当目标地图用，不当施工单）：

| GPT 里的项 | 现状 | 本轮不做的原因 |
|---|---|---|
| 角色拆分（8 个预设角色 + 权限矩阵，§四、§五） | 只有超管一个人在用；权限键已分离（`finance` / `platform_finance` / `setSuper`），页面守卫 + 后端映射已够用 | 等第二个人加入再拆；现在拆是给一个人做 8 套衣服。角色表与矩阵留作目标地图 |
| 非 CNY 币种 | 后端只认 CNY；本地小店无跨境需求 | 有跨境需求再做；币种是后端口径改动，不属于 UI 大改 |
| 招募漏斗 / 商家转化跟进（GPT §8.1、§8.4，P2） | 无招募模块；试点商家靠本地上门 + 群体渠道 | 漏斗无数据可算；先跑通入驻审核 + 工单，等试点量上来再做 |
| 内容管理（GPT §8.3：教程、帮助文档、活动页面） | 公告系统已有（系统更新/活动促销/价格变动三类） | 教程与帮助文档等有了真实商家反馈再补；现在写了没人看 |
| 数据分析套件（GPT §9：增长/活跃/留存/漏斗/功能使用率） | 超管运营总览 + 商家经营看板已覆盖当前问题 | 全套分析等商家量上来再做；现在做是给 0 家商家算留存 |
| 备份恢复 UI（GPT §12.6） | 备份脚本 + 系统配置页巡检入口已有 | 备份是运维流程不是页面；恢复演练等运维需求明确再做 |
| 多部门 / 多层级管理员（GPT P4） | 单人，无部门 | 无需求；组织架构不超前建设 |
| 微信小程序（方向 v2：收益好再做） | 顾客页 H5 现状可用 | 不在本次 UI 大改内；小程序是顾客页重写，后端接口复用，另立项 |
| 顾客端 PC 页重构（D1/D2，2590/2058 行） | 桌面端手机框遗留页，真实顾客走移动端 H5 | 冻结不动；是否废弃等部署后看真实流量再定 |

GPT 的 12 个一级菜单对照（现状是否已有）：平台总览 ✓ / 商家管理 ✓ / 用户管理 ✓（顾客数据）/ 产品与套餐 ✓ / 订阅与订单 ✓ / 平台财务 ✓（财务管理）/ 成本管理 ✓（平台成本核算）/ 平台运营 ✗（招募/转化/内容，不做）/ 数据分析 △（只有总览与看板，无套件，不做）/ 客服与服务 ✓（工单）/ 员工与权限 △（账号与权限页存在，角色拆分不做）/ 系统管理 ✓。

---

## §6 已定的决定（2026-11-28，用户确认：按规范建议来）

以下 5 个决定已定，Phase 0 按此落地；决定 4 的动手工作在 Phase 2，本批只记录决定、不改 AI 页。

1. **主色沿用 `#2563eb`。** 不换色。`main.css` 的 `--brand` / `--brand-strong` 保持原值，Phase 0 只补注释。
2. **内容区加 1440px 最大宽度居中。** PC 两端布局的内容容器（`AdminLayout.vue` 的 `.layout-content`、`MerchantLayout.vue` 的 `.merchant-content`）加 `max-width: 1440px; margin: 0 auto`；只改 PC 端，不动移动端。宽屏下内容不再拉满。
3. **移动端主色跟 PC 统一为 `#2563eb`。** 只改 `--van-primary-color` 一个变量（写进 `mobile.css` 的 `:root`）；其余 Vant 默认主题不动，`mobile.css` 里 `.text-primary` 的 `#1989fa` 不动，移动登录页的 `#667eea→#764ba2` 渐变不动。
4. **商家 AI 页与经营看板：选 A（Phase 2 的工作，本批不动 AI 页）。** AI 页瘦身为“生成工具”单页（只留短视频脚本、海报草稿两个生成器），效果入口（行动清单、商品信号、每日总结、复盘）全部指到经营看板；两页不得各讲一套数，以经营看板为准。
5. **商家端顶栏保留现有样式。** 标题（28px/900）+ 副标题（商家名/说明）+ 右侧 plain 主按钮“退出登录”，不改成面包屑 + 商家名 + 退出。

---

## 附录：核对说明与待核实项

- **基线**：`dev/mainline` HEAD `fee586b`（2026-11-28；P3 补丁批刚推完，`df9965a..fee586b`，0 ahead）。页面行数、页签数、路由、菜单位置均按该基线实测；后续提交如改动页面结构，本规范需同步更新。
- **数字来源**：页面行数 `wc -l`；页签数 `grep el-tab-pane` + 逐页核对；路由 `web/src/router/index.js`（258 行）与 `web/src/router/mobile.js`（111 行）；布局 `web/src/layout/AdminLayout.vue`、`MerchantLayout.vue`、`web/src/mobile/merchant/MerchantLayout.vue`；导航工具 `web/src/utils/navigation.js`（50 行）；色值与尺寸 `web/src/styles/main.css`、`web/src/styles/mobile.css`。
- **与任务前提不同的两处纠正**：① 成本中心不是六个页签，是 9 个（P1 的六个 + v14 的时间成本、收入台账、MRR 与保本）；② 超管端商家详情是 7 页签、订单与支付是 5 页签（不是之前口头说的 2 个/4 个，以逐页核对为准）。
- **待核实项（改页时逐项核对，不在本规范里编答案）**：
  1. 移动端门店页（`MerchantStores.vue`）在首页九宫格与“我的”页均无可见入口，仅直接路由可达——补入口前先核实是故意隐藏还是遗漏。
  2. 商家经营概览（B1，1444 行）7 个区段的具体名称——清点只记了区段数，改页时逐项列出再定折叠方案。
  3. 各页分页位置是否统一右对齐——现状个别页位置不一，改页时逐页核对后统一。
  4. 顾客端 PC 页（D1/D2）是否还有真实流量——决定“冻结”还是“废弃”的前提，部署后看访问量再定。
  5. 系统配置（A13，1427 行）各区段的完整清单——改页时逐项列出再分 3 子页。
  6. 超管运营总览（A1）7 个 DataPanel 的具体内容——改页时逐项核对再减到 4 指标卡 + 折叠区。
