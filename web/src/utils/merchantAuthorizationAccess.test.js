import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import {
  merchantAuthorizationEntryState,
  showAuthorizationOnMobileSubscription,
  showAuthorizationOnPcSubscription
} from './merchantAuthorizationAccess.js'
import { merchantSettingsAccess } from './merchantSettingsAccess.js'
import {
  authorizationSyncLabel,
  createAuthorizationPanelController,
  createAuthorizationPanelState
} from './authorizationPanel.js'

const here = dirname(fileURLToPath(import.meta.url))
const read = (path) => readFileSync(resolve(here, path), 'utf8')
const NOW = Date.parse('2026-12-15T12:00:00+08:00')
const FUTURE = '2027-01-15T00:00:00+08:00'
const PAST = '2026-12-01T00:00:00+08:00'

const merchants = {
  active: { status: 'active', subscription_status: 'active', subscription_expire_at: FUTURE },
  free: { status: 'active', subscription_status: 'free' },
  expired: { status: 'active', subscription_status: 'active', subscription_expire_at: PAST },
  pending: { status: 'pending', subscription_status: 'active', subscription_expire_at: FUTURE },
  paused: { status: 'active', subscription_status: 'paused', subscription_expire_at: FUTURE },
  // Suspended account wins over active-looking subscription fields.
  suspended: { status: 'suspended', subscription_status: 'active', subscription_expire_at: FUTURE }
}

test('PATCH-2B entry-state classification covers six admin states, unknown fails closed', () => {
  for (const [state, merchant] of Object.entries(merchants)) {
    assert.equal(merchantAuthorizationEntryState(merchant, NOW), state, state)
  }
  assert.equal(merchantAuthorizationEntryState({ status: 'suspended', subscription_status: 'free' }, NOW), 'suspended')
  assert.equal(merchantAuthorizationEntryState({ status: 'inactive', subscription_status: 'free' }, NOW), 'unknown')
  assert.equal(merchantAuthorizationEntryState({ status: 'active', subscription_status: 'active' }, NOW), 'unknown')
  assert.equal(merchantAuthorizationEntryState(null, NOW), 'unknown')
  assert.equal(merchantAuthorizationEntryState([], NOW), 'unknown')
})

test('PATCH-2B-PATCH-1 PC subscription entry: only when profile page unreachable per PC matrix', () => {
  const show = (merchant) => showAuthorizationOnPcSubscription({ role: 'merchant_admin', merchant, hasLoaded: true, now: NOW })
  // Pending admins already reach the panel on the profile page
  // (PENDING_ALLOWED_IDS includes profile): no duplicate entry.
  assert.equal(show(merchants.pending), false, 'pending')
  // Paused admins cannot reach the profile page: narrow entry stays.
  assert.equal(show(merchants.paused), true, 'paused')
  // Suspended account: follow the existing PC matrix on subscription
  // fields. Active-looking (not yet expired) or expired subscription
  // still opens the profile page, so no duplicate; paused/inactive/free
  // subscription fields leave the profile entry denied (basic-free
  // excludes suspended accounts), so the narrow entry stays.
  assert.equal(show(merchants.suspended), false, 'suspended + active')
  assert.equal(show({ status: 'suspended', subscription_status: 'active', subscription_expire_at: PAST }), false, 'suspended + expired')
  assert.equal(show({ status: 'suspended', subscription_status: 'paused', subscription_expire_at: FUTURE }), true, 'suspended + paused')
  assert.equal(show({ status: 'suspended', subscription_status: 'inactive' }), true, 'suspended + inactive')
  assert.equal(show({ status: 'suspended', subscription_status: 'free' }), true, 'suspended + free (profile denied by matrix)')
  // No duplicate entry where the profile page already carries the panel.
  for (const state of ['active', 'free', 'expired']) {
    assert.equal(show(merchants[state]), false, state)
  }
  // Unknown/unconfirmed merchant state never shows the entry.
  assert.equal(show({}), false, 'empty merchant')
  assert.equal(show({ status: 'inactive', subscription_status: 'free' }), false, 'inactive account')
  for (const state of Object.keys(merchants)) {
    assert.equal(showAuthorizationOnPcSubscription({ role: 'merchant_staff', merchant: merchants[state], hasLoaded: true, now: NOW }), false, `staff ${state}`)
    assert.equal(showAuthorizationOnPcSubscription({ role: '', merchant: merchants[state], hasLoaded: true, now: NOW }), false, `unknown role ${state}`)
    assert.equal(showAuthorizationOnPcSubscription({ role: 'merchant_admin', merchant: merchants[state], hasLoaded: false, now: NOW }), false, `not loaded ${state}`)
  }
})

test('PATCH-2B H5 subscription entry: pending/paused (incl. suspended) admins only', () => {
  for (const state of ['pending', 'paused']) {
    assert.equal(showAuthorizationOnMobileSubscription({ role: 'merchant_admin', state }), true, state)
  }
  for (const state of ['active', 'free', 'expired', 'loading', 'unknown', 'error']) {
    assert.equal(showAuthorizationOnMobileSubscription({ role: 'merchant_admin', state }), false, state)
  }
  for (const state of ['active', 'free', 'expired', 'pending', 'paused', 'unknown', 'error']) {
    assert.equal(showAuthorizationOnMobileSubscription({ role: 'merchant_staff', state }), false, `staff ${state}`)
    assert.equal(showAuthorizationOnMobileSubscription({ role: '', state }), false, `unknown role ${state}`)
  }
})

test('PATCH-2B H5 settings: expired admin regains panel, no other widening', () => {
  const expired = merchantSettingsAccess('expired', false)
  assert.equal(expired.showAuthorizationPanel, true)
  assert.equal(expired.showDataExit, true)
  assert.equal(expired.canManageStaff, false)
  assert.equal(expired.canEditProfile, false)
  assert.equal(expired.showPaymentEntry, false)
  for (const state of ['pending', 'paused', 'unknown', 'error']) {
    assert.equal(merchantSettingsAccess(state, false).showAuthorizationPanel, false, state)
  }
  for (const state of ['active', 'free', 'expired', 'pending', 'paused']) {
    assert.equal(merchantSettingsAccess(state, true).showAuthorizationPanel, false, `staff ${state}`)
  }
})

const rowsFixture = () => ([
  { channel: 'douyin_group_buy', label: '抖音团购', sync_status: 'link_enabled', note: 'n' },
  { channel: 'marketing_messages', label: '营销消息', sync_status: 'not_opened', note: 'n' }
])

test('PATCH-2B panel load failure is explicit, retry can succeed or fail again', async () => {
  const state = createAuthorizationPanelState()
  let calls = 0
  const controller = createAuthorizationPanelController(state, {
    fetchList: async () => { calls += 1; if (calls < 3) throw new Error('down'); return { data: { list: rowsFixture() } } },
    revoke: async () => {},
    confirmText: () => '撤销授权'
  })
  assert.equal(await controller.load(), false)
  assert.equal(state.loaded, false)
  assert.deepEqual(state.rows, [])
  assert.match(state.loadError, /加载失败/)
  assert.equal(await controller.load(), false)
  assert.match(state.loadError, /加载失败/)
  assert.equal(await controller.load(), true)
  assert.equal(state.loaded, true)
  assert.equal(state.loadError, '')
  assert.equal(state.rows.length, 2)
})

test('PATCH-2B panel malformed list response is an error, never empty success', async () => {
  const state = createAuthorizationPanelState()
  const controller = createAuthorizationPanelController(state, {
    fetchList: async () => ({ data: {} }),
    revoke: async () => {},
    confirmText: () => '撤销授权'
  })
  assert.equal(await controller.load(), false)
  assert.equal(state.loaded, false)
  assert.match(state.loadError, /加载失败/)
})

test('PATCH-2B revoke success refreshes; refresh failure keeps stale rows and blocks revoke', async () => {
  const state = createAuthorizationPanelState()
  let failLoad = false
  let revokeCalls = 0
  const controller = createAuthorizationPanelController(state, {
    fetchList: async () => { if (failLoad) throw new Error('down'); return { data: { list: rowsFixture() } } },
    revoke: async () => { revokeCalls += 1 },
    confirmText: () => '撤销授权'
  })
  await controller.load()
  failLoad = true
  assert.equal(await controller.revokeItem(state.rows[0]), true)
  assert.equal(revokeCalls, 1)
  assert.equal(state.rows.length, 2, 'previous rows kept, not cleared')
  assert.equal(state.stale, true)
  assert.match(state.message, /列表刷新失败/)
  assert.match(state.message, /可能不是最新状态/)
  // Stale data cannot drive another revoke until retry succeeds.
  assert.equal(await controller.revokeItem(state.rows[0]), false)
  assert.equal(revokeCalls, 1)
  failLoad = false
  assert.equal(await controller.load(), true)
  assert.equal(state.stale, false)
  assert.equal(state.loadError, '')
})

test('PATCH-2B revoke failure and wrong confirm text change nothing', async () => {
  const state = createAuthorizationPanelState()
  let confirm = '不对'
  const controller = createAuthorizationPanelController(state, {
    fetchList: async () => ({ data: { list: rowsFixture() } }),
    revoke: async () => { throw { response: { data: { message: '后端拒绝' } } } },
    confirmText: () => confirm
  })
  await controller.load()
  assert.equal(await controller.revokeItem(state.rows[0]), false)
  assert.equal(state.message, '')
  confirm = '撤销授权'
  assert.equal(await controller.revokeItem(state.rows[0]), false)
  assert.equal(state.message, '后端拒绝')
  assert.equal(state.stale, false)
})

test('PATCH-2B stopped label states record kept, no sync-stopped claim', () => {
  assert.equal(authorizationSyncLabel({ sync_status: 'stopped' }), '已撤销，撤销记录已留存')
  assert.doesNotMatch(read('../components/AuthorizationPanel.vue'), /同步已停止/)
  assert.doesNotMatch(read('./authorizationPanel.js'), /同步已停止/)
})

test('PATCH-2B wiring: one shared panel, token role, no settings/profile widening', () => {
  const pc = read('../views/merchants/MerchantSubscriptionView.vue')
  assert.match(pc, /<AuthorizationPanel v-if="showAuthorizationEntry" \/>/)
  assert.match(pc, /showAuthorizationOnPcSubscription\(\{\s*role: merchantRoleFromToken\(authStore\.token\)/)
  assert.doesNotMatch(pc, /DataExitRequestPanel/)
  const h5 = read('../mobile/merchant/MerchantSubscription.vue')
  assert.match(h5, /<AuthorizationPanel v-if="showAuthorizationEntry" \/>/)
  assert.match(h5, /showAuthorizationOnMobileSubscription\(\{\s*role: merchantMobileRole\(window\.localStorage\)/)
  assert.doesNotMatch(h5, /DataExitRequestPanel/)
  const panel = read('../components/AuthorizationPanel.vue')
  assert.match(panel, /createAuthorizationPanelController/)
  assert.match(panel, /正在加载授权列表/)
  assert.match(panel, /重试/)
  assert.doesNotMatch(panel, /catch \{ rows\.value = \[\] \}/)
  // Settings route boundary untouched by this batch.
  const router = read('../router/mobile.js')
  const settingsLine = router.split('\n').find((line) => line.includes("path: 'settings'"))
  assert.match(settingsLine, /allowExpiredReadOnly: true/)
  assert.doesNotMatch(settingsLine, /allowNoSubscription/)
})
