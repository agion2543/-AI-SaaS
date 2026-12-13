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

test('interactive modules: global dialog 12px shadow-soft, pagination wraps, focus visible', () => {
  assert.match(mainCss, /html:root \.el-dialog \{\s*--el-dialog-box-shadow: var\(--shadow-soft\);\s*border-radius: 12px;\s*box-shadow: var\(--el-dialog-box-shadow\);/)
  assert.match(mainCss, /html:root \.el-message-box \{\s*--el-messagebox-box-shadow: var\(--shadow-soft\);/)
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

test('theme mapping 1-2G-B-1: EP variables reference existing tokens, no second palette', () => {
  // 主色/语义色必须引用既有 token，不得再写一份同义色值。
  for (const [elVar, token] of [
    ['--el-color-primary', '--brand'],
    ['--el-color-success', '--success'],
    ['--el-color-warning', '--warning'],
    ['--el-color-danger', '--danger'],
    ['--el-color-error', '--danger'],
    ['--el-color-info', '--muted'],
    ['--el-text-color-primary', '--text'],
    ['--el-text-color-secondary', '--muted'],
    ['--el-text-color-placeholder', '--muted'],
    ['--el-border-color', '--border'],
    ['--el-bg-color', '--panel'],
    ['--el-bg-color-page', '--bg'],
    ['--el-bg-color-overlay', '--panel'],
    ['--el-fill-color-blank', '--panel'],
    ['--el-box-shadow', '--shadow-soft']
  ]) {
    assert.ok(mainCss.includes(`${elVar}: var(${token});`), `${elVar} 应引用 var(${token})`)
  }
  // 阶梯与 rgb 必须齐全，否则 Tag/Alert/禁用态回落 EP 默认色系。
  for (const name of ['primary', 'success', 'warning', 'danger', 'error', 'info']) {
    for (const suffix of ['rgb', 'light-3', 'light-5', 'light-7', 'light-8', 'light-9', 'dark-2']) {
      assert.match(mainCss, new RegExp(`--el-color-${name}-${suffix}:`), `缺 --el-color-${name}-${suffix}`)
    }
  }
  for (const decl of [
    '--el-text-color-regular:', '--el-text-color-placeholder:', '--el-text-color-disabled:',
    '--el-border-color-light:', '--el-border-color-lighter:', '--el-border-color-extra-light:',
    '--el-border-color-dark:', '--el-border-color-darker:', '--el-border-color-hover:',
    '--el-fill-color:', '--el-fill-color-light:', '--el-fill-color-lighter:',
    '--el-fill-color-extra-light:', '--el-fill-color-dark:', '--el-fill-color-darker:',
    '--el-disabled-bg-color:', '--el-disabled-text-color:', '--el-disabled-border-color:',
    '--el-border-radius-base: 12px;', '--el-border-radius-small: 6px;', '--el-font-family:'
  ]) {
    assert.ok(mainCss.includes(decl), `缺 ${decl}`)
  }
  // EP 默认色不得作为映射值残留（注释里提及除外，只查声明行）。
  for (const epDefault of ['#409eff', '#67c23a', '#e6a23c', '#f56c6c', '#909399']) {
    assert.ok(!new RegExp(`--el-[a-z0-9-]+:\\s*${epDefault}`, 'i').test(mainCss), `残留 EP 默认色 ${epDefault}`)
  }
  // 打包后 main.css 排在 EP 基础样式之前，映射须挂 html:root 才不被覆盖。
  assert.match(mainCss, /html:root \{\s*--el-color-primary: var\(--brand\);/)
  // 输入框不再 !important 强压圆角/边框，聚焦外圈保留。
  assert.ok(!mainCss.includes('border-radius: 12px !important'))
  assert.ok(!mainCss.includes('#d8e5f5'))
  assert.ok(mainCss.includes('0 0 0 4px rgba(37, 99, 235, 0.1)'))
  // B2-1: placeholder 加深至 muted，禁用文字保持原色不连带变化。
  assert.ok(mainCss.includes('--el-disabled-text-color: #94a3b8;'))
  assert.ok(!mainCss.includes('--el-text-color-placeholder: #94a3b8'))
})
