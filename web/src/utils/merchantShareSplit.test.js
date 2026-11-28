import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { access } from 'node:fs/promises'

const routes = await readFile(new URL('../router/index.js', import.meta.url), 'utf8')
const overview = await readFile(new URL('../views/merchants/share/ShareOverviewView.vue', import.meta.url), 'utf8')
const settings = await readFile(new URL('../views/merchants/share/ShareSettingsView.vue', import.meta.url), 'utf8')
const review = await readFile(new URL('../views/merchants/share/ShareReviewView.vue', import.meta.url), 'utf8')
const composable = await readFile(new URL('../views/merchants/share/useMerchantShare.js', import.meta.url), 'utf8')

test('share splits into overview / settings / review with the old route redirecting', () => {
  assert.ok(routes.includes("{ path: 'share', redirect: '/merchant/share/overview'"))
  assert.ok(routes.includes("{ path: 'share/overview', component: ShareOverviewView"))
  assert.ok(routes.includes("{ path: 'share/settings', component: ShareSettingsView"))
  assert.ok(routes.includes("{ path: 'share/review', component: ShareReviewView"))
  assert.doesNotMatch(routes, /MerchantShareView/)
})

test('overview keeps the numbers, settings keeps the form, review keeps the review', () => {
  for (const title of ['分享活动计数概览', '优惠券核销概览', '分享活动计数排行', '最近奖励券']) {
    assert.ok(overview.includes(title), `overview missing: ${title}`)
  }
  assert.doesNotMatch(overview, /AI 海报草稿已填入/)
  assert.doesNotMatch(overview, /裂变活动设置/)
  assert.ok(settings.includes('裂变活动设置'))
  assert.ok(settings.includes('顾客端海报预览'))
  assert.ok(settings.includes('AI 海报草稿已填入'))
  assert.doesNotMatch(settings, /分享活动计数概览/)
  assert.ok(review.includes('AI 活动效果复盘'))
  assert.ok(review.includes('一键可用营销动作'))
  assert.doesNotMatch(review, /裂变活动设置/)
})

test('AI poster draft lands on the settings page and the banner stays there', () => {
  assert.ok(composable.includes("router.replace('/merchant/share/settings')"))
  assert.doesNotMatch(composable, /router\.replace\('\/merchant\/share'\)/)
  assert.ok(settings.includes('aiPrefillNote'))
})

test('old single share view is gone and the shared logic is one composable', async () => {
  await assert.rejects(access(new URL('../views/merchants/MerchantShareView.vue', import.meta.url)))
  assert.ok(composable.includes('export function useMerchantShare()'))
  assert.ok(composable.includes('firstLoading'))
  assert.ok(overview.includes('<el-skeleton :loading="firstLoading"'))
  assert.ok(overview.includes('去设置裂变活动'))
})

test('share sub-pages share one sub-nav with three entries', async () => {
  const subnav = await readFile(new URL('../views/merchants/share/ShareSubNav.vue', import.meta.url), 'utf8')
  for (const path of ['/merchant/share/overview', '/merchant/share/settings', '/merchant/share/review']) {
    assert.ok(subnav.includes(path))
  }
  for (const view of [overview, settings, review]) {
    assert.ok(view.includes('<ShareSubNav'))
  }
})
