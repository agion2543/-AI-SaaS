import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import {
  getMerchantMobileActiveTab,
  getMerchantPcActivePath,
  merchantPcActiveBanner,
  merchantPcNavEntries,
  merchantPcSidebarGroups
} from './navigation.js'

const mobileRoutes = await readFile(new URL('../router/mobile.js', import.meta.url), 'utf8')
const pcRoutes = await readFile(new URL('../router/index.js', import.meta.url), 'utf8')
const mobileLayout = await readFile(new URL('../mobile/merchant/MerchantLayout.vue', import.meta.url), 'utf8')
const pcMerchantLayout = await readFile(new URL('../layout/MerchantLayout.vue', import.meta.url), 'utf8')
const merchantHome = await readFile(new URL('../mobile/merchant/MerchantHome.vue', import.meta.url), 'utf8')
const merchantAI = await readFile(new URL('../mobile/merchant/MerchantAI.vue', import.meta.url), 'utf8')
const merchantSettings = await readFile(new URL('../mobile/merchant/MerchantSettings.vue', import.meta.url), 'utf8')
const merchantProducts = await readFile(new URL('../mobile/merchant/MerchantProducts.vue', import.meta.url), 'utf8')
const pcOpsDashboard = await readFile(new URL('../views/merchants/MerchantOpsDashboardView.vue', import.meta.url), 'utf8')
const merchantOperations = await readFile(new URL('../mobile/merchant/MerchantOperations.vue', import.meta.url), 'utf8')
const merchantMobileIA = await readFile(new URL('./merchantMobileIA.js', import.meta.url), 'utf8')
const merchantAIChat = await readFile(new URL('../mobile/merchant/MerchantAIChat.vue', import.meta.url), 'utf8')
const merchantAbout = await readFile(new URL('../mobile/merchant/MerchantAbout.vue', import.meta.url), 'utf8')

test('H5 AI assistant is the third home section and only growth can see it', () => {
  assert.match(mobileLayout, /to="\/m\/merchant\/operations" icon="shop-o">\s*经营\s*<\/van-tabbar-item>/)
  // Batch D badge semantics: boss tab is 任务 with unfinished-task badge;
  // staff tab is 订单 with the order-alert badge. Never cross the two.
  assert.match(mobileLayout, /:to="isStaff \? '\/m\/merchant\/orders' : '\/m\/merchant\/tasks'" icon="todo-list-o" :badge="\(isStaff \? orderAlertBadgeText : taskBadgeText\) \|\| undefined">\s*\{\{ isStaff \? '订单' : '任务' \}\}\s*<\/van-tabbar-item>/)
  assert.doesNotMatch(mobileLayout, /to="\/m\/merchant\/ai"/)
  assert.ok(merchantHome.indexOf('data-home-section="orders"') < merchantHome.indexOf('data-home-section="ai"'))
  assert.ok(merchantHome.indexOf('data-home-section="ai"') < merchantHome.indexOf('data-home-section="tables"'))
  assert.match(merchantHome, /v-if="canUseGrowth" class="home-card" data-home-section="ai"/)
  assert.ok(merchantHome.includes('AI经营助手'))
  assert.doesNotMatch(merchantHome, /AI运营助手|AI营销助手/)
  assert.ok(merchantHome.includes("path: '/m/merchant/ai/chat'"))
  assert.doesNotMatch(merchantHome, /日常管理|activity-intro|promotion-secondary/)
  assert.ok(merchantAI.includes('title="营销工具"'))
  assert.ok(merchantAI.includes('fetchOpsAnomalyReview'))
  assert.ok(merchantAI.includes('规则统计'))
  assert.doesNotMatch(merchantAI, /模板兜底|模型解释|Token：|预估成本/)
  assert.ok(merchantAbout.includes('<li>商擎 AI 经营助手</li>'))
  assert.ok(merchantAI.includes('<strong>活动方案</strong>'))
  assert.ok(merchantAI.includes('方法模板，非真实商家案例'))
  assert.ok(merchantAI.includes('generateOpsCampaignPlan'))
  assert.ok(pcOpsDashboard.includes('label="活动方案"'))
  assert.ok(pcOpsDashboard.includes('填入活动表单'))
  assert.ok(pcOpsDashboard.includes('方法模板，非真实商家案例'))
})

test('H5 home order summary and to-dos use the merchant-wide order scope', () => {
  assert.match(merchantHome, /fetchMerchantOrders\(merchantHomePendingParams\(\)\)/)
  // H5-2B2-B: pending list is server-filtered to the badge five states.
  assert.ok(merchantHome.includes('const pendingOrders = computed(() => orders.value)'))
})

test('H5 product actions are visible and filterable by category and status', () => {
  assert.match(merchantProducts, /label="商品状态筛选"/) // UI批5 SqFilterTabs 渲染 aria-label
  assert.match(merchantProducts, /label="商品分类筛选"/)
  assert.match(merchantProducts, /category: categoryFilter\.value/)
  assert.match(merchantProducts, /status: statusFilter\.value/)
  assert.match(merchantProducts, /class="product-action-buttons"/)
})

test('PC order and store-product details activate their parent menu', () => {
  assert.equal(getMerchantPcActivePath('/merchant/orders/ord-42'), '/merchant/orders')
  assert.equal(getMerchantPcActivePath('/merchant/orders/ord-42?from=dashboard'), '/merchant/orders')
  assert.equal(getMerchantPcActivePath('/merchant/stores/12/products'), '/merchant/stores')
  assert.equal(getMerchantPcActivePath('/merchant/stores/12/products?category=food'), '/merchant/stores')
  assert.equal(getMerchantPcActivePath('/merchant/group-buy'), '/merchant/group-buy')
  assert.equal(getMerchantPcActivePath('/merchant/share/overview'), '/merchant/share')
  assert.equal(getMerchantPcActivePath('/merchant/share/settings?ai_prefill=1'), '/merchant/share')
  assert.equal(getMerchantPcActivePath('/merchant/share/review'), '/merchant/share')
  assert.equal(getMerchantPcActivePath('/merchant/share'), '/merchant/share')
})

test('A-4 PC sidebar renders registry groups, dashboard first, service centre, no sub-menus', () => {
  assert.doesNotMatch(pcMerchantLayout, /merchant-more|el-sub-menu|growth-badge|>增长版</)
  assert.ok(pcMerchantLayout.includes('v-for="section in sidebarGroups"'))
  assert.ok(pcMerchantLayout.includes('merchantPcSidebarGroups({'))
  assert.ok(pcMerchantLayout.includes('merchantRoleFromToken(authStore.token)'))
  assert.doesNotMatch(pcMerchantLayout, /isMerchantStaff\(window\.localStorage\)/)
  assert.ok(pcMerchantLayout.includes("entry.badge === 'orderAlerts'"))
  assert.ok(pcMerchantLayout.includes('data-testid="merchant-order-alert-badge"'))
  assert.ok(pcMerchantLayout.includes("router.push('/merchant/notifications')"))
  const now = Date.parse('2030-01-01T00:00:00.000Z')
  const active = { status: 'active', subscription_status: 'active', subscription_expire_at: '2030-02-01T00:00:00.000Z' }
  const groups = merchantPcSidebarGroups({ role: 'merchant_admin', merchant: active, now })
  assert.deepEqual(groups.map((g) => g.group), ['', '营业处理', '门店与商品', '顾客与营销', '数据与 AI', '财务', '服务中心'])
  assert.deepEqual(groups[0].entries.map((e) => e.id), ['dashboard'])
  assert.deepEqual(groups[1].entries.map((e) => e.id), ['tableBoard', 'orders', 'coupons'])
  assert.deepEqual(groups[2].entries.map((e) => e.id), ['stores', 'quickOnboarding'])
  assert.deepEqual(groups[3].entries.map((e) => e.id), ['customers', 'promotions', 'share', 'groupBuy', 'promotionCalculator'])
  assert.deepEqual(groups[4].entries.map((e) => e.id), ['opsDashboard', 'ai'])
  assert.deepEqual(groups[5].entries.map((e) => e.id), ['finance'])
  assert.deepEqual(groups[6].entries.map((e) => e.id), ['announcements', 'tickets'])
  // Familiar sidebar wording kept, registry and sidebar unified.
  const titles = Object.fromEntries(merchantPcNavEntries.map((e) => [e.id, e.title]))
  assert.equal(titles.customers, '顾客列表')
  assert.equal(titles.share, '裂变效果报告')
  assert.equal(titles.coupons, '券包 / 核销')
  assert.equal(titles.groupBuy, '外部团购跳转入口')
  // Drawer/deep-link entries never render in sidebar but stay routable.
  for (const id of ['profile', 'paymentSettings', 'subscription', 'staff', 'notifications']) {
    assert.equal(merchantPcNavEntries.find((e) => e.id === id).sidebar === false || merchantPcNavEntries.find((e) => e.id === id).hidden, true, id)
    assert.ok(!groups.flatMap((g) => g.entries).some((e) => e.id === id), id)
  }
  // No independent products menu; store-row entry + highlight retained.
  assert.equal(merchantPcNavEntries.find((e) => e.id === 'storeProducts').hidden, true)
  assert.equal(getMerchantPcActivePath('/merchant/monthly-review'), '/merchant/ops-dashboard')
  assert.equal(getMerchantPcActivePath('/merchant/notifications'), '/merchant/notifications')
})

test('A-4 sidebar visibility matrix: admin states, staff states, unconfirmed', () => {
  const now = Date.parse('2030-01-01T00:00:00.000Z')
  const merchants = {
    free: { status: 'active', subscription_status: 'free' },
    active: { status: 'active', subscription_status: 'active', subscription_expire_at: '2030-02-01T00:00:00.000Z' },
    expired: { status: 'active', subscription_status: 'active', subscription_expire_at: '2029-12-01T00:00:00.000Z' },
    paused: { status: 'active', subscription_status: 'paused', subscription_expire_at: '2030-02-01T00:00:00.000Z' },
    unavailable: { status: 'active', subscription_status: 'inactive' },
    pending: { status: 'pending', subscription_status: 'free' }
  }
  const ids = (role, merchant, confirmed = true) =>
    merchantPcSidebarGroups({ role, merchant, now, confirmed }).flatMap((g) => g.entries.map((e) => e.id))
  assert.deepEqual(ids('merchant_admin', merchants.free),
    ['dashboard', 'tableBoard', 'orders', 'stores', 'quickOnboarding', 'announcements', 'tickets'])
  assert.deepEqual(ids('merchant_admin', merchants.expired),
    ['dashboard', 'tableBoard', 'orders', 'coupons', 'stores', 'quickOnboarding', 'customers', 'promotions', 'groupBuy', 'promotionCalculator', 'finance', 'announcements', 'tickets'])
  for (const state of ['paused', 'unavailable', 'pending']) {
    assert.deepEqual(ids('merchant_admin', merchants[state]), ['announcements', 'tickets'], state)
  }
  assert.deepEqual(ids('merchant_staff', merchants.free), ['tableBoard', 'orders'])
  assert.deepEqual(ids('merchant_staff', merchants.active), ['tableBoard', 'orders', 'coupons'])
  assert.deepEqual(ids('merchant_staff', merchants.expired), ['tableBoard', 'orders', 'coupons'])
  for (const state of ['paused', 'unavailable', 'pending']) {
    assert.deepEqual(ids('merchant_staff', merchants[state]), [], state)
  }
  // Unconfirmed subscription never presents a full usable menu.
  assert.deepEqual(ids('merchant_admin', merchants.active, false), ['announcements', 'tickets'])
  assert.deepEqual(ids('merchant_staff', merchants.active, false), [])
  // Quick onboarding: admin entry in every allowed state, layout makes no
  // onboarding-status request that could hide it on failure/completion.
  for (const state of ['free', 'active', 'expired']) {
    assert.ok(ids('merchant_admin', merchants[state]).includes('quickOnboarding'), state)
  }
  assert.doesNotMatch(pcMerchantLayout, /fetchMerchantQuickOnboarding/)
})

test('A-4 banner priority: paused > pending orders > renewal > expired > basic, maintenance independent', () => {
  assert.equal(merchantPcActiveBanner({ paused: true, pendingOrders: true, renewal: true, expired: true, basicFree: true }), 'paused')
  assert.equal(merchantPcActiveBanner({ pendingOrders: true, renewal: true, basicFree: true }), 'pendingOrders')
  assert.equal(merchantPcActiveBanner({ renewal: true, expired: true }), 'renewal')
  assert.equal(merchantPcActiveBanner({ expired: true, basicFree: true }), 'expired')
  assert.equal(merchantPcActiveBanner({ basicFree: true }), 'basicFree')
  assert.equal(merchantPcActiveBanner({}), null)
  assert.ok(pcMerchantLayout.includes('v-if="maintenanceNotice"'))
  assert.ok(pcMerchantLayout.includes("activeBanner === 'pendingOrders'"))
  assert.ok(pcMerchantLayout.includes("activeBanner === 'renewal'"))
})

test('four-zone tabs: assistant, operations, tasks, mine', () => {
  assert.equal(getMerchantMobileActiveTab('/m/merchant/home'), 0)
  assert.equal(getMerchantMobileActiveTab('/m/merchant/stores'), 1)
  assert.equal(getMerchantMobileActiveTab('/m/merchant/group-buy'), 1)
  assert.equal(getMerchantMobileActiveTab('/m/merchant/coupons'), 1)
  assert.equal(getMerchantMobileActiveTab('/m/merchant/products'), 1)
  assert.equal(getMerchantMobileActiveTab('/m/merchant/products?group=featured'), 1)
  assert.equal(getMerchantMobileActiveTab('/m/merchant/table-board'), 1)
  assert.equal(getMerchantMobileActiveTab('/m/merchant/orders'), 2)
  assert.equal(getMerchantMobileActiveTab('/m/merchant/orders/42'), 2)
  assert.equal(getMerchantMobileActiveTab('/m/merchant/finance'), 1)
  assert.equal(getMerchantMobileActiveTab('/m/merchant/ai'), 1)
  assert.equal(getMerchantMobileActiveTab('/m/merchant/tasks'), 2)
  assert.equal(getMerchantMobileActiveTab('/m/merchant/ai/chat'), 0)
  assert.equal(getMerchantMobileActiveTab('/m/merchant/mine'), 3)
  assert.equal(getMerchantMobileActiveTab('/m/merchant/settings'), 3)
  assert.equal(getMerchantMobileActiveTab('/m/merchant/subscription'), 3)
  assert.equal(getMerchantMobileActiveTab('/m/merchant/tickets'), 3)
})

test('affected PC and H5 routes remain declared', () => {
  for (const route of [
    "path: 'orders/:id'",
    "path: 'stores/:storeId/products'",
    "path: 'group-buy'"
  ]) {
    assert.ok(pcRoutes.includes(route), `Missing PC route declaration: ${route}`)
  }

  for (const route of [
    "path: 'orders/:id'",
    "path: 'products'",
    "path: 'mine'",
    "path: 'stores'",
    "path: 'finance'",
    "path: 'group-buy'",
    "path: 'coupons'",
    "path: 'ai'",
    "path: 'settings'"
  ]) {
    assert.ok(mobileRoutes.includes(route), `Missing H5 route declaration: ${route}`)
  }

  assert.ok(mobileRoutes.includes("path: 'mine', component: MerchantMine, name: 'MerchantMine', meta: { allowBasicFree: true, allowExpiredReadOnly: true }"))
  assert.ok(mobileRoutes.includes("path: 'subscription', component: MerchantSubscription, name: 'MerchantSubscription', meta: { parent: '/m/merchant/mine', allowSubscriptionLanding: true }"))
  // P3 fix: tickets (and PC announcements) stay reachable without a
  // subscription, so merchants who never subscribed or are paused can
  // still reach support and read announcements.
  assert.ok(mobileRoutes.includes("path: 'tickets', component: MerchantTickets, name: 'MerchantTickets', meta: { parent: '/m/merchant/mine', allowBasicFree: true, allowExpiredReadOnly: true, allowNoSubscription: true }"))
  assert.ok(pcRoutes.includes("path: 'announcements', component: MerchantAnnouncementsView, meta: { requiresMerchantAuth: true, allowExpiredReadOnly: true, allowNoSubscription: true }"))
  assert.ok(pcRoutes.includes("path: 'tickets', component: MerchantTicketsView, meta: { requiresMerchantAuth: true, allowExpiredReadOnly: true, allowNoSubscription: true }"))
  assert.ok(pcRoutes.includes('merchantAccessState({ role, merchant, entries: merchantPcNavEntries })'))
  assert.ok(mobileRoutes.includes('isMerchantRouteAllowedBySubscription(state, to.meta)'))
  // P3 fix follow-up: the PC merchant layout also blocked paused merchants
  // with a full-page pause lock instead of the route view, and disabled the
  // tickets/announcements menu entries. Both must exempt allowNoSubscription
  // routes, or the router guard fix alone would not make the pages usable.
  assert.ok(pcMerchantLayout.includes("subscriptionPaused && route.path !== '/merchant/subscription' && !route.meta.allowNoSubscription"))
  assert.ok(!pcMerchantLayout.includes('<el-sub-menu index="merchant-more" :disabled="subscriptionPaused">'))
  // A-4: announcements/tickets render from the registry service centre.
  assert.equal(merchantPcNavEntries.find((e) => e.id === 'announcements').group, '服务中心')
  assert.equal(merchantPcNavEntries.find((e) => e.id === 'tickets').group, '服务中心')
})

test('PageHeader titles live in route meta, not in per-page title props', async () => {
  const header = await readFile(new URL('../components/design/PageHeader.vue', import.meta.url), 'utf8')
  // Precedence: dynamic prop first, then route meta.title, then crumb map.
  assert.ok(header.includes('props.title || route.meta?.title'))
  const migrated = [
    ["path: 'dashboard', component: DashboardView", '运营总览'],
    ["path: 'merchants', component: MerchantsView", '商家运营'],
    ["path: 'subscriptions/pending', component: SubscriptionPendingView", '待确认收款'],
    ["path: 'subscriptions/income', component: SubscriptionIncomeView", '收入记录'],
    ["path: 'subscriptions/expiring', component: SubscriptionExpiringView", '到期与续费'],
    ["path: 'orders', component: OrdersView", '订单与支付'],
    ["path: 'orders/anomalies', component: OrdersAnomaliesView", '异常中心'],
    ["path: 'system/config', component: SystemConfigView", '系统配置'],
    ["path: 'system/patrol', component: SystemPatrolView", '巡检与备份'],
    ["path: 'system/ai', component: SystemAiView", 'AI 模块'],
    ["path: 'platform-costs/expenses', component: PlatformCostExpensesView", '平台支出'],
    ["path: 'platform-costs/ai-usage', component: PlatformCostAiUsageView", 'AI 用量与账单'],
    ["path: 'platform-costs/ai-budget', component: PlatformCostAiBudgetView", 'AI 预算与风控'],
    ["path: 'platform-costs/time-logs', component: PlatformCostTimeLogsView", '时间成本'],
    ["path: 'platform-costs/income', component: PlatformCostIncomeView", '收入台账'],
    ["path: 'platform-costs/mrr', component: PlatformCostMrrView", 'MRR 与保本分析'],
    ["path: 'ai', component: MerchantAIView", '营销工具'],
    ["path: 'ops-dashboard', component: MerchantOpsDashboardView", '经营分析'],
    ["path: 'share/overview', component: ShareOverviewView", '裂变效果 · 看数'],
    ["path: 'share/settings', component: ShareSettingsView", '裂变效果 · 设置'],
    ["path: 'share/review', component: ShareReviewView", '裂变效果 · 复盘'],
    ["path: 'orders/:id', component: MerchantOrderDetailView", '订单详情 / 订单小票']
  ]
  for (const [route, title] of migrated) {
    assert.ok(pcRoutes.includes(route), `route missing: ${route}`)
    assert.ok(pcRoutes.includes(`title: '${title}'`), `route meta.title missing: ${route} -> ${title}`)
  }
  // Static titles must not also be passed as props (props.title shadows meta).
  for (const view of [
    'ShareOverviewView', 'ShareReviewView', 'ShareSettingsView',
    'MerchantOpsDashboardView', 'MerchantAIView', 'MerchantOrderDetailView'
  ]) {
    const source = await readFile(new URL(`../views/merchants/${view === 'ShareOverviewView' || view === 'ShareReviewView' || view === 'ShareSettingsView' ? 'share/' : ''}${view}.vue`, import.meta.url), 'utf8')
    assert.doesNotMatch(source, /<PageHeader[^>]*\btitle="/, `${view} still passes a static title prop`)
  }
})

test('P1-A merchant nav: monthly review folds into ops analysis, old AI page is marketing tools (batch F)', () => {
  assert.doesNotMatch(pcMerchantLayout, /index="\/merchant\/monthly-review"/)
  assert.equal(merchantPcNavEntries.find((e) => e.id === 'ai').title, '营销工具')
  assert.equal(merchantPcNavEntries.find((e) => e.id === 'ai').group, '数据与 AI')
  assert.equal(merchantPcNavEntries.find((e) => e.id === 'opsDashboard').group, '数据与 AI')
  assert.ok(pcRoutes.includes("path: 'monthly-review', redirect:"))
  assert.ok(pcRoutes.includes("tab: 'monthly'"))
  assert.ok(pcOpsDashboard.includes('<el-tab-pane label="月度复盘" name="monthly" lazy>'))
  assert.ok(pcOpsDashboard.includes('<MerchantMonthlyReviewView embedded :store-id='))
  assert.ok(pcOpsDashboard.includes("'daily', 'monthly', 'postmortem'"))
})

test('batch F: single AI经营助手 semantics, old AI page renamed 营销工具', () => {
  assert.ok(merchantAIChat.includes('title="AI经营助手"'))
  assert.ok(merchantHome.includes('✦ AI经营助手'))
  assert.ok(merchantOperations.includes("{ title: '营销工具', icon: 'volume-o', to: '/m/merchant/ai' }"))
  assert.doesNotMatch(merchantOperations, /AI营销助手|AI运营助手/)
  assert.equal((merchantMobileIA.match(/title: '营销工具'/g) || []).length, 2)
  assert.doesNotMatch(merchantMobileIA, /AI助手|AI运营助手|AI营销助手/)
  assert.ok(merchantAI.includes('问AI经营助手'))
})
