import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { merchantMobileHomeEntries, merchantMobileHomeSections, merchantMobileMineGroups, shouldShowMerchantOrderAlertPanel } from './merchantMobileIA.js'

const here = dirname(fileURLToPath(import.meta.url))
const read = (path) => readFileSync(resolve(here, path), 'utf8')

test('merchant mobile home: growth converges to brief/AI/tables, others keep overview and entries', () => {
  assert.deepEqual(merchantMobileHomeSections('free'), ['orders', 'overview', 'entries', 'tables'])
  assert.deepEqual(merchantMobileHomeSections('active'), ['orders', 'ai', 'tables'])
  assert.deepEqual(merchantMobileHomeSections('expired'), ['orders', 'overview', 'entries', 'tables'])
  const home = read('../mobile/merchant/MerchantHome.vue')
  assert.equal((home.match(/data-home-section=/g) || []).length, 5)
  assert.match(home, /v-if="canUseGrowth" class="home-card" data-home-section="ai"/)
  assert.match(home, /v-if="!isStaff && !canUseGrowth" class="home-card" data-home-section="overview"/)
  assert.match(home, /v-if="!canUseGrowth" class="home-card" data-home-section="entries"/)
  assert.match(home, /data-testid="home-onboarding-guide"/)
  assert.doesNotMatch(home, /店铺分|顾客评价|食材进货|服务市场|推广撮合/)
  assert.ok(home.indexOf('merchant-header') < home.indexOf('data-home-section="orders"'))
  const freeKeys = merchantMobileHomeEntries('free').map((item) => item.key)
  assert.deepEqual(freeKeys, ['orders', 'tables', 'products', 'stores', 'settings'])
  const growthKeys = merchantMobileHomeEntries('active').map((item) => item.key)
  for (const key of ['finance', 'coupons', 'customers', 'ai']) assert.ok(growthKeys.includes(key), key)
  const staffKeys = merchantMobileHomeEntries('active', true).map((item) => item.key)
  assert.deepEqual(staffKeys, ['orders', 'tables', 'coupons', 'notifications', 'settings'])
})

test('mine is a function center and free hides growth entries', () => {
  const free = merchantMobileMineGroups('free')
  assert.deepEqual(free.map((group) => group.key), ['daily', 'settings'])
  assert.deepEqual(free[0].items.map((item) => item.key), ['products', 'stores', 'quick-onboarding'])
  const freeKeys = free.flatMap((group) => group.items.map((item) => item.key))
  for (const key of ['coupons', 'customers', 'group-buy', 'finance', 'ai']) assert.equal(freeKeys.includes(key), false, key)

  const growth = merchantMobileMineGroups('active')
  assert.deepEqual(growth.map((group) => group.key), ['daily', 'growth', 'settings'])
  assert.deepEqual(growth[1].items.map((item) => item.key), ['coupons', 'customers', 'group-buy', 'finance', 'ai'])
  assert.deepEqual(growth[2].items.map((item) => item.key), ['account-settings', 'subscription', 'notifications', 'tickets'])
})

test('global order alert panel and sound switch are not rendered by layout', () => {
  assert.equal(shouldShowMerchantOrderAlertPanel('/m/merchant/home'), true)
  assert.equal(shouldShowMerchantOrderAlertPanel('/m/merchant/finance'), false)
  assert.equal(shouldShowMerchantOrderAlertPanel('/m/merchant/mine'), false)
  const layout = read('../mobile/merchant/MerchantLayout.vue')
  assert.doesNotMatch(layout, /class="order-alert-banner"|class="order-alert-sound"|订单提示音/)
  assert.match(layout, /useMerchantOrderAlerts/)
  // Batch D: order-alert badge only on the staff order tab; the boss
  // task tab badges unfinished tasks instead.
  assert.match(layout, /:badge="\(isStaff \? orderAlertBadgeText : taskBadgeText\)/)
  const settings = read('../mobile/merchant/MerchantSettings.vue')
  assert.match(settings, /title="订单提示音"/)
  assert.match(settings, /writeMerchantOrderAlertSoundPreference/)
})

test('order summary is compact with folded scope and no purple gradient', () => {
  const finance = read('../mobile/merchant/MerchantFinance.vue')
  assert.doesNotMatch(finance, /linear-gradient|#667eea|#764ba2/)
  assert.match(finance, /统计口径/)
  assert.match(finance, /v-if="scopeExpanded" class="scope-note"/)
  assert.match(finance, /summary-grid/)
})

test('customer confirm drawer uses 44px touch stepper and safe bottom spacing', () => {
  const store = read('../views/customer/CustomerStoreView.vue')
  assert.match(store, /class="compact-stepper"/)
  assert.match(store, /class="remove-item"[^>]*aria-label="删除商品"/)
  assert.doesNotMatch(store, /<el-input-number/)
  assert.match(store, /checkout-trust-line/)
  assert.doesNotMatch(store, /checkout-trust">/)
  assert.match(store, /\.drawer-body \{\s*padding-bottom: 88px;/)
  const cart = read('../mobile/customer/CustomerCart.vue')
  assert.match(cart, /button-size="44px"/)
  assert.match(cart, /input-width="40px"/)
  assert.match(cart, /padding-bottom: calc\(84px \+ env\(safe-area-inset-bottom\)\)/)
})

test('PC admin and merchant shells use drawer navigation on narrow screens', () => {
  const adminLayout = read('../layout/AdminLayout.vue')
  const merchantLayout = read('../layout/MerchantLayout.vue')
  const mainCss = read('../styles/main.css')
  for (const layout of [adminLayout, merchantLayout]) {
    assert.match(layout, /mobileMenuOpen/)
    assert.match(layout, /mobile-menu-backdrop/)
    assert.match(layout, /position:\s*fixed/)
    assert.match(layout, /transform:\s*translateX\(-105%\)/)
    assert.match(layout, /width:\s*256px/)
  }
  assert.doesNotMatch(merchantLayout, /compactNavigation|horizontal/)
  assert.match(mainCss, /@media \(max-width: 960px\)[\s\S]*\.el-table__inner-wrapper/)
  assert.match(mainCss, /@media \(max-width: 720px\)[\s\S]*grid-template-columns: repeat\(2, minmax\(0, 1fr\)\)/)
})
