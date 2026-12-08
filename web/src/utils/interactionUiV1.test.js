import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const mainCss = await readFile(new URL('../styles/main.css', import.meta.url), 'utf8')
const login = await readFile(new URL('../views/merchants/MerchantLoginView.vue', import.meta.url), 'utf8')
const layout = await readFile(new URL('../layout/MerchantLayout.vue', import.meta.url), 'utf8')
const store = await readFile(new URL('../views/customer/CustomerStoreView.vue', import.meta.url), 'utf8')
const cart = await readFile(new URL('../mobile/customer/CustomerCart.vue', import.meta.url), 'utf8')

test('interactive modules: dialog/drawer widths responsive on narrow screens', () => {
  assert.ok(login.includes('width="min(460px,calc(100vw-32px))"'))
  assert.ok(layout.includes('size="min(360px,100vw)"'))
  assert.ok(store.includes('width="min(420px, 92vw)"'))
})

test('interactive modules: global dialog 12px no shadow, pagination wraps, focus visible', () => {
  assert.match(mainCss, /\.el-dialog,\s*\.el-message-box \{\s*border-radius: 12px;\s*box-shadow: none;/)
  assert.match(mainCss, /\.el-pagination \{\s*flex-wrap: wrap;/)
  assert.ok(mainCss.includes('.el-button:focus-visible'))
})

test('interactive modules: cart submit bar shows submitting state like confirm page', () => {
  assert.ok(cart.includes(':loading="submitting"'))
  assert.ok(cart.includes(':disabled="submitting || cartItems.length === 0 || hasMOQViolation"'))
})

const leftoverFiles = [
  '../views/users/UsersView.vue',
  '../views/auth/LoginView.vue',
  '../views/merchants/MerchantLoginView.vue',
  '../views/merchants/MerchantRegisterView.vue',
  '../layout/UserLayout.vue',
  '../views/packages/UserPackagesView.vue',
  '../views/orders/UserPayView.vue'
]

test('interaction leftovers: login shells and old portal converged to UI V1', async () => {
  for (const rel of leftoverFiles) {
    const page = await readFile(new URL(rel, import.meta.url), 'utf8')
    assert.doesNotMatch(page, /gradient|backdrop-filter/, rel)
    for (const m of page.matchAll(/box-shadow:\s*([^;]+);/g)) {
      assert.equal(m[1].trim(), 'none', `${rel} shadow ${m[1]}`)
    }
    for (const m of page.matchAll(/border-radius:\s*(\d+)px/g)) {
      const v = Number(m[1])
      assert.ok(v <= 12 || v === 999, `${rel} oversized radius ${v}px`)
    }
  }
})
