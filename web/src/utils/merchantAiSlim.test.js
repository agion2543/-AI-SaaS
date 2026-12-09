import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const aiView = await readFile(new URL('../views/merchants/MerchantAIView.vue', import.meta.url), 'utf8')
const dashboardView = await readFile(new URL('../views/merchants/MerchantDashboardView.vue', import.meta.url), 'utf8')
const promotionsView = await readFile(new URL('../views/merchants/MerchantPromotionsView.vue', import.meta.url), 'utf8')
const productsView = await readFile(new URL('../views/merchants/MerchantStoreProductsView.vue', import.meta.url), 'utf8')
const opsView = await readFile(new URL('../views/merchants/MerchantOpsDashboardView.vue', import.meta.url), 'utf8')
const mobileAiView = await readFile(new URL('../mobile/merchant/MerchantAI.vue', import.meta.url), 'utf8')
const routes = await readFile(new URL('../router/index.js', import.meta.url), 'utf8')

test('AI page is a generation-tools page: only poster draft and video script generators', () => {
  // Page title lives in route meta now, not a title prop on the view.
  assert.ok(routes.includes("path: 'ai', component: MerchantAIView, meta: { requiresMerchantAuth: true, title: 'AI 营销助手' }"))
  assert.ok(aiView.includes('AI 裂变海报方案'))
  assert.ok(aiView.includes('AI 短视频营销脚本'))
  assert.ok(aiView.includes('generateMarketingCopy'))
  assert.ok(aiView.includes('generateVideoScript'))
  // Effect panels are gone: no second set of numbers on the AI page.
  assert.doesNotMatch(aiView, /今日 AI 行动清单/)
  assert.doesNotMatch(aiView, /裂变海报闭环/)
  assert.doesNotMatch(aiView, /商品经营信号/)
  assert.doesNotMatch(aiView, /今日交易额/)
  assert.doesNotMatch(aiView, /class="metric-grid"/)
  assert.doesNotMatch(aiView, /class="module-grid"/)
  assert.doesNotMatch(aiView, /aiModules/)
  assert.doesNotMatch(aiView, /fetchMerchantAIInsights/)
  assert.doesNotMatch(aiView, /fetchMerchantShareStats/)
  assert.doesNotMatch(aiView, /prefillProductFromStructured/)
})

test('AI page points effect entries at the ops dashboard and redirects old effect scenarios', () => {
  assert.ok(aiView.includes("router.push('/merchant/ops-dashboard?tab=daily')"))
  assert.ok(aiView.includes("router.push('/merchant/ops-dashboard?tab=postmortem')"))
  assert.ok(aiView.includes("router.push('/merchant/ops-dashboard?tab=product')"))
  assert.ok(aiView.includes("router.push('/merchant/ops-dashboard?tab=suggestions')"))
  assert.ok(aiView.includes('effectScenarioTabs'))
  assert.ok(aiView.includes("daily_report: 'daily'"))
  assert.ok(aiView.includes("promotion_review: 'postmortem'"))
  assert.ok(aiView.includes("product_optimize: 'product'"))
  assert.ok(aiView.includes("router.replace({ path: '/merchant/ops-dashboard', query: { tab } })"))
  assert.ok(aiView.includes("router.push('/merchant/share/settings?ai_prefill=1')"))
})

test('effect entry links from dashboard, promotions and products go to the ops dashboard', () => {
  for (const view of [dashboardView, promotionsView, productsView]) {
    assert.doesNotMatch(view, /\/merchant\/ai\?scenario=(daily_report|promotion_review|product_optimize|refund_review|finance_review)/)
  }
  assert.ok(dashboardView.includes("router.push('/merchant/ops-dashboard?tab=daily')"))
  assert.ok(dashboardView.includes("router.push('/merchant/ops-dashboard?tab=dormant')"))
  assert.ok(promotionsView.includes("router.push('/merchant/ops-dashboard?tab=postmortem')"))
  assert.ok(productsView.includes("isBasicFree.value ? '/merchant/subscription' : '/merchant/ops-dashboard?tab=product'"))
})

test('ops dashboard honours ?tab= deep links to its ten tabs', () => {
  assert.ok(opsView.includes('useRoute'))
  assert.ok(opsView.includes("const opsTabs = ['customer-loop', 'daily', 'monthly', 'postmortem', 'product', 'dormant', 'content', 'campaign', 'anomaly', 'suggestions']"))
  assert.ok(opsView.includes('route.query.tab'))
  assert.ok(opsView.includes('loadActiveTab()'))
})

test('merchant AI pages hide model, token, cost and template metadata', () => {
  for (const view of [aiView, opsView, mobileAiView]) {
    assert.doesNotMatch(view, /模板兜底|模型解释|模型生成|模型：|Token：|预估成本|aiResult\.provider|videoResult\.model/)
  }
})

test('AI status wording is current and share review buttons call existing AI APIs', async () => {
  const systemAi = await readFile(new URL('../views/system/system-config/SystemAiView.vue', import.meta.url), 'utf8')
  const adminLayout = await readFile(new URL('../layout/AdminLayout.vue', import.meta.url), 'utf8')
  const shareReview = await readFile(new URL('../views/merchants/share/ShareReviewView.vue', import.meta.url), 'utf8')
  const shareLogic = await readFile(new URL('../views/merchants/share/useMerchantShare.js', import.meta.url), 'utf8')
  for (const view of [systemAi, adminLayout, promotionsView, shareReview]) {
    assert.doesNotMatch(view, /AI.*尚未接入|AI.*未接入|AI 接入预留|AI复盘未开放|AI 文案生成未开放/)
  }
  assert.ok(systemAi.includes('已接入试用'))
  assert.ok(systemAi.includes('免费额度仅供测试演示'))
  assert.ok(systemAi.includes('/admin/platform-costs/ai-usage'))
  assert.ok(shareLogic.includes('generateMerchantAIShareReview'))
  assert.ok(shareLogic.includes('generateMerchantAIReferralCopy'))
  assert.ok(promotionsView.includes("router.push('/merchant/ai')"))
})
