import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { merchantSettingsAccess } from './merchantSettingsAccess.js'
import { merchantMobileMineGroups } from './merchantMobileIA.js'
import { isMerchantRouteAllowedBySubscription } from './merchantSubscriptionState.js'
import { merchantStaffMobileRouteDecision } from './merchantStaff.js'

const here = dirname(fileURLToPath(import.meta.url))
const read = (path) => readFileSync(resolve(here, path), 'utf8')

test('M-C-B expired admin keeps account self-service, loses management sections', () => {
  const access = merchantSettingsAccess('expired', false)
  assert.equal(access.showAccountInfo, true)
  assert.equal(access.canChangePassword, true)
  assert.equal(access.showNotifications, true)
  assert.equal(access.showDataExit, true)
  assert.equal(access.canLogout, true)
  assert.equal(access.canEditProfile, false)
  assert.equal(access.canManageStaff, false)
  assert.equal(access.showPaymentEntry, false)
})

test('M-C-B active and free admins keep original settings behaviour', () => {
  for (const state of ['active', 'free']) {
    const access = merchantSettingsAccess(state, false)
    assert.equal(access.showAccountInfo, true, state)
    assert.equal(access.canEditProfile, true, state)
    assert.equal(access.canManageStaff, true, state)
    assert.equal(access.showPaymentEntry, true, state)
    assert.equal(access.showDataExit, true, state)
    assert.equal(access.canChangePassword, true, state)
  }
})

test('M-C-B pending/paused/unknown/error admins gain no management access', () => {
  for (const state of ['pending', 'paused', 'unknown', 'error']) {
    const access = merchantSettingsAccess(state, false)
    assert.equal(access.canManageStaff, false, state)
    assert.equal(access.canEditProfile, false, state)
    assert.equal(access.showPaymentEntry, false, state)
  }
})

test('M-C-B staff settings behaviour is unchanged in every state', () => {
  for (const state of ['active', 'free', 'expired', 'pending', 'paused', 'unknown', 'error']) {
    const access = merchantSettingsAccess(state, true)
    assert.equal(access.showAccountInfo, false, state)
    assert.equal(access.canEditProfile, false, state)
    assert.equal(access.canManageStaff, false, state)
    assert.equal(access.showPaymentEntry, false, state)
    assert.equal(access.showDataExit, false, state)
    assert.equal(access.canChangePassword, true, state)
    assert.equal(access.canLogout, true, state)
    // M-B1 staff route decision untouched: settings stays reachable.
    assert.equal(merchantStaffMobileRouteDecision('/m/merchant/settings', state).allowed, true, state)
  }
})

test('M-C-B settings route meta admits expired admin only, no other state widened', () => {
  const router = read('../router/mobile.js')
  const settingsLine = router.split('\n').find((line) => line.includes("path: 'settings'"))
  assert.match(settingsLine, /allowBasicFree: true/)
  assert.match(settingsLine, /allowExpiredReadOnly: true/)
  assert.doesNotMatch(settingsLine, /allowNoSubscription/)
  const meta = { allowBasicFree: true, allowExpiredReadOnly: true }
  assert.equal(isMerchantRouteAllowedBySubscription('expired', meta), true)
  assert.equal(isMerchantRouteAllowedBySubscription('active', meta), true)
  assert.equal(isMerchantRouteAllowedBySubscription('free', meta), true)
  for (const state of ['pending', 'paused', 'unknown', 'error']) {
    assert.equal(isMerchantRouteAllowedBySubscription(state, meta), false, state)
  }
  // Pending admin hard-coded whitelist still excludes settings.
  const pendingLine = router.split('\n').find((line) => line.includes('pendingAllowed ='))
  assert.doesNotMatch(pendingLine, /settings/)
})

test('M-C-B expired admin sees account-settings entry in Mine, others unchanged', () => {
  const expiredSettings = merchantMobileMineGroups('expired').find((group) => group.key === 'settings')
  assert.deepEqual(expiredSettings.items.map((item) => item.key), ['account-settings', 'subscription', 'notifications', 'tickets'])
  assert.equal(expiredSettings.items[0].to, '/m/merchant/settings')
  for (const state of ['active', 'free']) {
    const group = merchantMobileMineGroups(state).find((item) => item.key === 'settings')
    assert.ok(group.items.some((item) => item.key === 'account-settings'), state)
  }
})

test('M-C-B settings page wiring: shared state gate, no staff request when gated, real contact fields', () => {
  const page = read('../mobile/merchant/MerchantSettings.vue')
  assert.match(page, /merchantSettingsAccess\(mobileSubscriptionState\.value, isStaff\)/)
  assert.match(page, /isMerchantStaffByToken\(window\.localStorage\)/)
  assert.doesNotMatch(page, /merchantProfileRole|isMerchantStaff\(/)
  // Staff section, payment entry and data-exit follow the access matrix.
  assert.match(page, /v-if="access\.canManageStaff" class="section"/)
  assert.match(page, /v-if="access\.showPaymentEntry" class="section"/)
  assert.match(page, /v-if="access\.showDataExit" class="section"/)
  // Expired admin never triggers the staff-management API.
  assert.match(page, /async function loadStaff\(\) \{\s*if \(!access\.value\.canManageStaff\) return/)
  // Name edit is read-only unless writable admin, with a function guard.
  assert.match(page, /:is-link="access\.canEditProfile"/)
  assert.match(page, /function saveName\(\) \{\s*if \(!access\.value\.canEditProfile\) return/)
  // Contact fields use the backend response names, never phone/email.
  assert.match(page, /merchantInfo\.contact_phone/)
  assert.match(page, /merchantInfo\.contact_email/)
  assert.doesNotMatch(page, /merchantInfo\.phone\b|merchantInfo\.email\b/)
  // Password change, notifications and logout remain available.
  assert.match(page, /title="修改密码"/)
  assert.match(page, /title="订单提示音"/)
  assert.match(page, /退出登录/)
})
