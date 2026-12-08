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
