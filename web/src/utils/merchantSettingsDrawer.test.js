import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { merchantSettingsDrawerEntries, merchantStaffSettingsSummary } from './merchantSettingsDrawer.js'

const now = Date.parse('2026-12-09T00:00:00+08:00')
const merchants = {
  free: { status: 'active', subscription_status: 'free', subscription_plan: '基础免费版' },
  active: { status: 'active', subscription_status: 'active', subscription_plan: 'month', subscription_expire_at: '2027-01-15T00:00:00+08:00' },
  expired: { status: 'active', subscription_status: 'active', subscription_plan: 'month', subscription_expire_at: '2026-12-01T00:00:00+08:00' },
  paused: { status: 'active', subscription_status: 'paused', subscription_plan: 'month', subscription_expire_at: '2027-01-15T00:00:00+08:00' },
  unavailable: { status: 'inactive', subscription_status: 'inactive' },
  pending: { status: 'pending', subscription_status: 'free' }
}
const ids = (role, merchant, infoFetchState = 'success') =>
  merchantSettingsDrawerEntries({ role, merchant, infoFetchState, now }).map((entry) => entry.id)

test('A-5 drawer matrix: admin entries per subscription state', () => {
  assert.deepEqual(ids('merchant_admin', merchants.free), ['profile', 'paymentSettings', 'subscription', 'staff'])
  assert.deepEqual(ids('merchant_admin', merchants.active), ['profile', 'paymentSettings', 'subscription', 'staff'])
  // Expired: profile/payment read-only entries stay, staff entry hidden.
  assert.deepEqual(ids('merchant_admin', merchants.expired), ['profile', 'paymentSettings', 'subscription'])
  assert.deepEqual(ids('merchant_admin', merchants.paused), ['subscription'])
  assert.deepEqual(ids('merchant_admin', merchants.unavailable), ['subscription'])
  assert.deepEqual(ids('merchant_admin', merchants.pending), ['profile', 'subscription'])
  const entries = merchantSettingsDrawerEntries({ role: 'merchant_admin', merchant: merchants.free, infoFetchState: 'success', now })
  assert.deepEqual(entries.map((entry) => [entry.label, entry.path]), [
    ['商家资料', '/merchant/profile'],
    ['收款设置', '/merchant/payment-settings'],
    ['订阅信息', '/merchant/subscription'],
    ['店员账号管理', '/merchant/staff']
  ])
})

test('A-5 drawer matrix: staff never gets admin entries in any state', () => {
  for (const merchant of Object.values(merchants)) {
    assert.deepEqual(ids('merchant_staff', merchant), [])
  }
  assert.deepEqual(ids('', merchants.active), [])
})

test('A-5 drawer entries require this-session GET /info success, cache never counts', () => {
  for (const infoFetchState of ['loading', 'failed']) {
    assert.deepEqual(ids('merchant_admin', merchants.active, infoFetchState), [], infoFetchState)
    assert.deepEqual(ids('merchant_admin', merchants.free, infoFetchState), [], infoFetchState)
  }
})

test('A-5 staff summary: only after fetch success, plan/status/expiry only', () => {
  const summary = (merchant, infoFetchState = 'success') =>
    merchantStaffSettingsSummary({ role: 'merchant_staff', merchant, infoFetchState, now })
  assert.deepEqual(summary(merchants.active, 'loading'), { state: 'loading' })
  assert.deepEqual(summary(merchants.active, 'failed'), { state: 'unavailable' })
  assert.deepEqual(
    merchantStaffSettingsSummary({ role: 'merchant_admin', merchant: merchants.active, infoFetchState: 'success', now }),
    { state: 'hidden' }
  )
  assert.deepEqual(summary(merchants.free), {
    state: 'ready', planText: '基础免费版', statusText: '基础功能已开通', expiryText: '无到期时间'
  })
  assert.deepEqual(summary(merchants.active), {
    state: 'ready', planText: '月付增长版', statusText: '服务中', expiryText: '到期 2027-01-15'
  })
  assert.equal(summary(merchants.expired).statusText, '已到期')
  assert.equal(summary(merchants.paused).statusText, '已暂停')
  assert.equal(summary(merchants.unavailable).statusText, '未开通')
  // Pending/suspended merchants never read as开通/服务中.
  assert.equal(summary(merchants.pending).statusText, '待处理')
  assert.equal(summary({ status: 'pending', subscription_status: 'active', subscription_plan: 'month', subscription_expire_at: '2027-01-15T00:00:00+08:00' }).statusText, '待处理')
  assert.equal(summary({ status: 'suspended', subscription_status: 'free' }).statusText, '已暂停')
  for (const merchant of Object.values(merchants)) {
    const ready = summary(merchant)
    assert.deepEqual(Object.keys(ready).sort(), ['expiryText', 'planText', 'state', 'statusText'])
    assert.doesNotMatch(JSON.stringify(ready), /价格|支付|续费|¥|元/)
  }
})

test('A-5 layout drawer: two groups, navigation only, duplicates removed', () => {
  const layout = readFileSync(new URL('../layout/MerchantLayout.vue', import.meta.url), 'utf8')
  const drawer = layout.slice(layout.indexOf('<el-drawer'), layout.indexOf('</el-drawer>'))
  assert.match(drawer, /<h3>账号与店铺<\/h3>/)
  assert.match(drawer, /<h3>系统偏好<\/h3>/)
  assert.doesNotMatch(drawer, /店铺与收款|<h3>服务<\/h3>|<h3>订单提醒<\/h3>|<h3>店员账号<\/h3>/)
  // Staff management is navigation only via registry entries; the legacy
  // in-drawer list/create/toggle/reset implementation is gone.
  assert.match(drawer, /v-for="entry in settingsEntries"[^>]*@click="goSettings\(entry\.path\)"/)
  assert.doesNotMatch(layout, /fetchMerchantStaff|createMerchantStaff|updateMerchantStaffStatus|resetMerchantStaffPassword|staffForm|staffList|新建店员|重置密码/)
  // Duplicate sidebar entries removed from the drawer; functions remain
  // reachable from the sidebar service centre / 门店与商品.
  assert.doesNotMatch(drawer, /\/merchant\/announcements|\/merchant\/tickets|\/merchant\/quick-onboarding/)
  // Staff summary states, no price/payment/renewal surface in the drawer.
  assert.match(drawer, /staffSettingsSummary\.state === 'loading'/)
  assert.match(drawer, /staffSettingsSummary\.state === 'unavailable'/)
  assert.match(drawer, /当前套餐/)
  assert.match(drawer, /订阅状态/)
  assert.match(drawer, /到期时间/)
  assert.doesNotMatch(drawer, /价格|续费|支付/)
  // Preferences preserved; logout stays top-bar only; no staff password form.
  assert.match(drawer, /订单提示音/)
  assert.match(drawer, /浏览器通知/)
  assert.doesNotMatch(drawer, /退出登录|修改密码|type="password"/)
  assert.match(layout, /@click="logout">\{\{ text\.logout \}\}/)
  // Fetch-state marker wiring: loading at start, success only on a
  // successful GET /info, failed on error/no token.
  assert.match(layout, /const merchantInfoFetchState = ref\('loading'\)/)
  assert.match(layout, /merchantInfoFetchState\.value = 'loading'\n  try \{\n    const res = await fetchMerchantInfo\(\)/)
  assert.match(layout, /merchantInfoFetchState\.value = subscriptionConfirmed\.value \? 'success' : 'failed'/)
  assert.equal((layout.match(/merchantInfoFetchState\.value = 'failed'/g) || []).length, 2)
})
