import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const here = dirname(fileURLToPath(import.meta.url))
const read = (path) => readFileSync(resolve(here, path), 'utf8')

test('all mobile merchant password fields have default-hidden eye toggles', () => {
  const files = [
    '../mobile/merchant/MerchantLogin.vue',
    '../mobile/merchant/MerchantRegister.vue',
    '../mobile/merchant/MerchantSettings.vue',
    '../mobile/merchant/MerchantStaff.vue'
  ]
  let fields = 0
  for (const file of files) {
    const source = read(file)
    const dynamicTypes = source.match(/:type="show\w*Password \? 'text' : 'password'"/g) || []
    const eyeIcons = source.match(/:right-icon="show\w*Password \? 'eye-o' : 'closed-eye'"/g) || []
    const toggles = source.match(/@click-right-icon="show\w*Password = !show\w*Password"/g) || []
    assert.ok(dynamicTypes.length > 0, file)
    assert.equal(eyeIcons.length, dynamicTypes.length, file)
    assert.equal(toggles.length, dynamicTypes.length, file)
    assert.equal((source.match(/type="password"/g) || []).length, 0, file)
    fields += dynamicTypes.length
  }
  assert.equal(fields, 10)
})

test('clean mobile entry is wired through router, Vite and Nginx templates', () => {
  const mobileRouter = read('../router/mobile.js')
  assert.match(mobileRouter, /createWebHistory\(\)/)
  assert.match(mobileRouter, /normalizeLegacyMobileHashUrl\(\)/)
  assert.doesNotMatch(mobileRouter, /createWebHashHistory/)
  const pcRouter = read('../router/index.js')
  assert.match(pcRouter, /path: '\/m\/:pathMatch\(\.\*\)\*'/ )
  assert.match(pcRouter, /pcMobileFallbackUrl/)
  const vite = read('../../vite.config.js')
  assert.ok(vite.includes("to: '/mobile.html'"))
  assert.ok(vite.includes("to: '/mobile.html'"))
  for (const file of ['../../../docker/nginx.conf', '../../../docker/nginx.prod.conf']) {
    const nginx = read(file)
    assert.match(nginx, /location = \/m \{\s*return 302 \/m\/merchant\/login;/s)
    assert.match(nginx, /location \^~ \/m\/ \{\s*try_files \$uri \/mobile\.html;/s)
    assert.match(nginx, /location = \/health \{\s*access_log off;\s*proxy_pass http:\/\/backend:8080\/health;/s)
    assert.match(nginx, /location = \/ready \{\s*access_log off;\s*proxy_pass http:\/\/backend:8080\/ready;/s)
    assert.match(nginx, /log_format shangqing_safe/)
    assert.doesNotMatch(nginx, /\$request_uri|\$args|\$http_referer|\$http_user_agent/)
  }
})

test('PC and mobile basic routes allow free while growth routes stay locked', () => {
  const pc = read('../router/index.js')
  for (const route of ['dashboard', 'profile', 'stores', 'quick-onboarding', 'table-board', 'orders', 'payment-settings']) {
    assert.match(pc, new RegExp(`path: '${route}'[^\\n]*allowBasicFree: true`), route)
  }
  for (const route of ['finance', 'promotions', 'group-buy', 'ai', 'ops-dashboard', 'customers', 'share', 'coupons']) {
    const line = pc.split('\n').find((item) => item.includes(`path: '${route}'`)) || ''
    assert.doesNotMatch(line, /allowBasicFree: true/, route)
  }
  const mobile = read('../router/mobile.js')
  for (const route of ['home', 'table-board', 'orders', 'products', 'stores', 'quick-onboarding', 'settings']) {
    assert.match(mobile, new RegExp(`path: '${route}'[^\\n]*allowBasicFree: true`), route)
  }
  for (const route of ['finance', 'group-buy', 'coupons', 'customers', 'ai']) {
    const line = mobile.split('\n').find((item) => item.includes(`path: '${route}'`)) || ''
    assert.doesNotMatch(line, /allowBasicFree: true/, route)
  }
})

test('admin login distinguishes account from phone and merchant phones sanitize', () => {
  const admin = read('../views/auth/LoginView.vue')
  assert.match(admin, /管理员账号（不是手机号）/)
  assert.match(admin, /name="admin_username"/)
  assert.match(admin, /autocomplete="username"/)
  for (const file of [
    '../views/merchants/MerchantLoginView.vue',
    '../views/merchants/MerchantRegisterView.vue',
    '../mobile/merchant/MerchantLogin.vue',
    '../mobile/merchant/MerchantRegister.vue'
  ]) {
    const source = read(file)
    assert.match(source, /sanitizeMerchantPhone/, file)
    assert.match(source, /isValidMerchantPhone/, file)
    assert.match(source, /maxlength="11"/, file)
  }
})

test('A-4 basic free sidebar hides growth entries and badges, quick onboarding stays', async () => {
  const { merchantPcSidebarGroups } = await import('./navigation.js')
  const layout = read('../layout/MerchantLayout.vue')
  const groups = merchantPcSidebarGroups({
    role: 'merchant_admin',
    merchant: { status: 'active', subscription_status: 'free' }
  })
  const ids = groups.flatMap((g) => g.entries.map((e) => e.id))
  for (const growth of ['coupons', 'customers', 'promotions', 'share', 'groupBuy', 'promotionCalculator', 'opsDashboard', 'ai', 'finance']) {
    assert.ok(!ids.includes(growth), growth)
  }
  assert.ok(ids.includes('quickOnboarding'))
  assert.doesNotMatch(layout, /growth-badge|>增长版</)
  assert.doesNotMatch(layout, /fetchMerchantQuickOnboarding/)
})
