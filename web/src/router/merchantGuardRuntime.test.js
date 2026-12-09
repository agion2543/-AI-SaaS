// A-1 final acceptance: runtime route-guard integration test.
// Loads the real router (src/router/index.js), real Pinia stores and the
// real axios instance through Vite SSR; only the network adapter and the
// browser globals (window/localStorage/history) are faked. The guard,
// redirects, interceptors and lazy route components all execute for real.
import test, { before, after } from 'node:test'
import assert from 'node:assert/strict'
import { fileURLToPath } from 'node:url'
import { createServer } from 'vite'
import { createPinia, setActivePinia } from 'pinia'

const storage = () => {
  const m = new Map()
  return {
    getItem: (k) => (m.has(k) ? m.get(k) : null),
    setItem: (k, v) => m.set(k, String(v)),
    removeItem: (k) => m.delete(k),
    clear: () => m.clear()
  }
}
globalThis.localStorage = storage()
globalThis.sessionStorage = storage()
const hrefAssignments = []
const location = { pathname: '/', hash: '', search: '', origin: 'http://localhost', protocol: 'http:', host: 'localhost', hostname: 'localhost', port: '' }
Object.defineProperty(location, 'href', {
  get: () => `http://localhost${location.pathname}${location.search}${location.hash}`,
  set: (v) => { hrefAssignments.push(String(v)) }
})
const applyUrl = (url) => {
  if (!url) return
  const u = new URL(String(url), 'http://localhost')
  location.pathname = u.pathname
  location.search = u.search
  location.hash = u.hash
}
const history = {
  state: null,
  pushState(state, _title, url) { this.state = state; applyUrl(url) },
  replaceState(state, _title, url) { this.state = state; applyUrl(url) },
  back() {}, forward() {}, go() {}
}
globalThis.window = {
  location,
  history,
  addEventListener() {}, removeEventListener() {},
  matchMedia: () => ({ matches: false, addEventListener() {}, removeEventListener() {} }),
  navigator: { userAgent: 'node' }
}
globalThis.location = location
globalThis.history = history
globalThis.document = {
  querySelector: () => null,
  createElement: () => ({ style: {} }),
  documentElement: { style: {} },
  body: {},
  addEventListener() {}, removeEventListener() {},
  visibilityState: 'visible'
}

const FREE = { status: 'active', subscription_status: 'free' }
const GROWTH = {
  status: 'active', subscription_status: 'active',
  subscription_expire_at: new Date(Date.now() + 30 * 86400000).toISOString()
}
const PAUSED = { ...GROWTH, subscription_status: 'paused' }
const PENDING = { status: 'pending', subscription_status: 'free' }
const EXPIRED = { status: 'active', subscription_status: 'active', subscription_expire_at: new Date(Date.now() - 86400000).toISOString() }
const UNAVAILABLE = { status: 'active', subscription_status: 'inactive' }

let vite, router, store
// mode: { merchant } for success, { status, message } for HTTP error,
// { timeout: true } for a network timeout rejection.
let mode = { merchant: FREE }
let adapterCalls = 0
let guardRuns = 0

const tokenFor = (role) => `x.${Buffer.from(JSON.stringify({ role })).toString('base64url')}.y`
const loginAs = (role, merchant) => {
  mode = { merchant }
  store.token = tokenFor(role)
  localStorage.setItem('merchant_token', store.token)
}
const go = async (path) => {
  guardRuns = 0
  await router.push(path)
  assert.ok(guardRuns <= 4, `guard ran ${guardRuns} times for ${path} (redirect loop?)`)
  return router.currentRoute.value
}

before(async () => {
  vite = await createServer({
    root: fileURLToPath(new URL('../../', import.meta.url)),
    server: { middlewareMode: true },
    appType: 'custom',
    logLevel: 'error'
  })
  setActivePinia(createPinia())
  const http = (await vite.ssrLoadModule('/src/api/http.js')).default
  http.defaults.adapter = async (config) => {
    adapterCalls += 1
    if (mode.timeout) {
      throw Object.assign(new Error('timeout of 10000ms exceeded'), { code: 'ECONNABORTED', config })
    }
    if (mode.status) {
      throw Object.assign(new Error(mode.message), {
        response: { status: mode.status, data: { message: mode.message } },
        config
      })
    }
    return { data: { data: { merchant: mode.merchant } }, status: 200, statusText: 'OK', headers: {}, config }
  }
  router = (await vite.ssrLoadModule('/src/router/index.js')).default
  router.beforeEach(() => { guardRuns += 1 })
  const { useMerchantAuthStore } = await vite.ssrLoadModule('/src/stores/merchantAuth.js')
  store = useMerchantAuthStore()
})

after(async () => { await vite.close() })

test('A-1 runtime guard integration', { timeout: 120000 }, async (t) => {
  await t.test('staff direct access to admin routes is redirected, never allowed', async () => {
    loginAs('merchant_staff', FREE)
    // Stale/forged localStorage profile claiming admin must not help.
    localStorage.setItem('merchant_profile', JSON.stringify({ role: 'merchant_admin' }))
    for (const path of ['/merchant/dashboard', '/merchant/finance', '/merchant/profile',
      '/merchant/payment-settings', '/merchant/ai', '/merchant/customers',
      '/merchant/stores', '/merchant/subscription', '/merchant/coupons']) {
      const route = await go(path)
      assert.equal(route.path, '/merchant/orders', `${path} -> ${route.fullPath}`)
    }
    assert.equal((await go('/merchant/orders/42')).path, '/merchant/orders/42')
    assert.equal((await go('/merchant/table-board')).path, '/merchant/table-board')
    // Growth staff may use coupons, still not admin routes.
    loginAs('merchant_staff', GROWTH)
    assert.equal((await go('/merchant/coupons')).path, '/merchant/coupons')
    assert.equal((await go('/merchant/dashboard')).path, '/merchant/orders')
  })

  await t.test('old deep links and redirects keep working', async () => {
    loginAs('merchant_admin', GROWTH)
    const monthly = await go('/merchant/monthly-review?foo=1')
    assert.equal(monthly.path, '/merchant/ops-dashboard')
    assert.equal(monthly.query.tab, 'monthly')
    assert.equal(monthly.query.foo, '1')
    assert.equal((await go('/merchant/share')).path, '/merchant/share/overview')
    assert.equal((await go('/merchant')).path, '/merchant/dashboard')
    const unknown = await go('/merchant/no-such-page')
    assert.equal(unknown.path, '/merchant/no-such-page')
    assert.ok(unknown.matched.some((r) => r.meta.merchantNotFound))
    loginAs('merchant_staff', FREE)
    assert.equal((await go('/merchant')).path, '/merchant/orders')
    // Staff hitting a growth deep link is bounced, not looped.
    assert.equal((await go('/merchant/monthly-review')).path, '/merchant/orders')
  })

  await t.test('merchant-info timeout/403/500 land on subscription without loop, then recover', async () => {
    loginAs('merchant_admin', GROWTH)
    for (const failure of [
      { timeout: true },
      { status: 403, message: 'forbidden' },
      { status: 500, message: 'internal error' }
    ]) {
      mode = { merchant: GROWTH }
      await go('/merchant/notifications')
      mode = failure
      adapterCalls = 0
      const route = await go('/merchant/dashboard')
      assert.equal(route.path, '/merchant/subscription', JSON.stringify(failure))
      assert.equal(route.query.error, 'merchant_info_unavailable')
      assert.ok(adapterCalls <= 2, `info calls ${adapterCalls}`)
    }
    // Recovery: no residual block once the info API is healthy again.
    mode = { merchant: GROWTH }
    assert.equal((await go('/merchant/dashboard')).path, '/merchant/dashboard')
    // Observation item (recorded, not fixed in A-1): staff also land on the
    // subscription page when the info API fails; backend APIs still 403.
    loginAs('merchant_staff', FREE)
    await go('/merchant/orders')
    mode = { status: 500, message: 'internal error' }
    assert.equal((await go('/merchant/table-board')).path, '/merchant/subscription')
    mode = { merchant: FREE }
    assert.equal((await go('/merchant/orders')).path, '/merchant/orders')
  })

  await t.test('401 from info API clears stored token; refresh then requires login', async () => {
    loginAs('merchant_admin', GROWTH)
    await go('/merchant/dashboard')
    mode = { status: 401, message: 'invalid token' }
    await go('/merchant/orders')
    assert.equal(localStorage.getItem('merchant_token'), null)
    // Simulate page refresh: store state rebuilt from localStorage.
    store.token = localStorage.getItem('merchant_token') || ''
    mode = { merchant: GROWTH }
    const route = await go('/merchant/dashboard')
    assert.equal(route.path, '/merchant/login')
    assert.equal(route.query.redirect, '/merchant/dashboard')
  })

  await t.test('refresh keeps session, logout and role switch leave no residual access', async () => {
    loginAs('merchant_admin', FREE)
    // Refresh: token restored from storage only.
    store.token = localStorage.getItem('merchant_token')
    assert.equal((await go('/merchant/dashboard')).path, '/merchant/dashboard')
    store.logout()
    assert.equal(localStorage.getItem('merchant_token'), null)
    const afterLogout = await go('/merchant/orders/42')
    assert.equal(afterLogout.path, '/merchant/login')
    assert.equal(afterLogout.query.redirect, '/merchant/orders/42')
    // Switch to staff: previous admin access must not carry over.
    loginAs('merchant_staff', FREE)
    assert.equal((await go('/merchant/profile')).path, '/merchant/orders')
    // Switch back to admin: admin routes work again.
    store.logout()
    loginAs('merchant_admin', FREE)
    assert.equal((await go('/merchant/profile')).path, '/merchant/profile')
  })

  await t.test('A-3 staff page deep link: free/active admin only', async () => {
    loginAs('merchant_admin', FREE)
    assert.equal((await go('/merchant/staff')).path, '/merchant/staff')
    loginAs('merchant_admin', GROWTH)
    await go('/merchant/dashboard')
    assert.equal((await go('/merchant/staff')).path, '/merchant/staff')
    // Expired admin: denied to subscription, never read-only staff page.
    loginAs('merchant_admin', EXPIRED)
    await go('/merchant/dashboard')
    const expired = await go('/merchant/staff')
    assert.equal(expired.path, '/merchant/subscription')
    assert.equal(expired.query.redirect, '/merchant/staff')
    // Staff can never enter, free or growth.
    loginAs('merchant_staff', FREE)
    assert.equal((await go('/merchant/staff')).path, '/merchant/orders')
    loginAs('merchant_staff', GROWTH)
    await go('/merchant/coupons')
    assert.equal((await go('/merchant/staff')).path, '/merchant/orders')
    // Paused/unavailable/pending follow existing guard rules.
    loginAs('merchant_admin', PAUSED)
    assert.equal((await go('/merchant/staff')).path, '/merchant/subscription')
    loginAs('merchant_admin', PENDING)
    assert.equal((await go('/merchant/staff')).path, '/merchant/profile')
    loginAs('merchant_admin', UNAVAILABLE)
    assert.equal((await go('/merchant/staff')).path, '/merchant/subscription')
  })

  await t.test('paused/pending states land without redirect loops', async () => {
    loginAs('merchant_admin', PAUSED)
    assert.equal((await go('/merchant/dashboard')).path, '/merchant/subscription')
    assert.equal((await go('/merchant/announcements')).path, '/merchant/announcements')
    loginAs('merchant_staff', PAUSED)
    assert.equal((await go('/merchant/orders')).path, '/merchant/notifications')
    loginAs('merchant_admin', PENDING)
    assert.equal((await go('/merchant/orders')).path, '/merchant/profile')
    loginAs('merchant_staff', PENDING)
    assert.equal((await go('/merchant/orders')).path, '/merchant/notifications')
  })
})
