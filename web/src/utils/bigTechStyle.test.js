import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const home = readFileSync(new URL('../mobile/merchant/MerchantHome.vue', import.meta.url), 'utf8')
const store = readFileSync(new URL('../mobile/customer/CustomerStore.vue', import.meta.url), 'utf8')
const share = readFileSync(new URL('../components/CustomerExperienceShare.vue', import.meta.url), 'utf8')

test('big-tech style: light surfaces, navy as accent only on three screens', () => {
  for (const src of [home, store, share]) {
    assert.doesNotMatch(src, /--sq-hero-gradient|--sq-brief-gradient|--sq-text-on-hero/)
  }
  assert.match(home, /\.assistant-hero \{[^}]*background: var\(--sq-card-bg\)/)
  assert.match(home, /\.brief-card \{[^}]*background: var\(--sq-card-bg\)/)
  assert.match(store, /\.store-hero \{[^}]*background: var\(--sq-card-bg\)/)
  assert.match(share, /\.welcome\{[^}]*background:var\(--sq-card-bg\)/)
  // 品牌色只保留门店标记与主按钮，不铺满欢迎区
  assert.match(share, /\.store-mark\{[^}]*background:var\(--brand/)
  // 入口图标浅色底 + 彩色字形，不用实色块
  assert.match(share, /data-entry=wechat\] i\{background:var\(--sq-success-bg\)/)
})

const ops = readFileSync(new URL('../mobile/merchant/MerchantOperations.vue', import.meta.url), 'utf8')
const tasks = readFileSync(new URL('../mobile/merchant/MerchantTasks.vue', import.meta.url), 'utf8')
const mine = readFileSync(new URL('../mobile/merchant/MerchantMine.vue', import.meta.url), 'utf8')
const exp = readFileSync(new URL('../mobile/merchant/MerchantExperienceShare.vue', import.meta.url), 'utf8')
const shell = readFileSync(new URL('../components/mobile/SqPageShell.vue', import.meta.url), 'utf8')

test('depth batch1: site-wide light surfaces, no dark hero gradients', () => {
  for (const src of [ops, tasks, mine, exp, shell]) {
    assert.doesNotMatch(src, /--sq-hero-gradient|--sq-brief-gradient|--sq-text-on-hero/)
  }
  assert.match(ops, /\.ops-hero \{[^}]*background: var\(--sq-card-bg\)/)
  assert.match(ops, /\.analysis-card \{[^}]*background: var\(--sq-card-bg\)/)
  assert.match(tasks, /\.tasks-hero \{[^}]*background: var\(--sq-card-bg\)/)
  assert.match(mine, /\.identity-card \{[^}]*background: var\(--sq-card-bg\)/)
  assert.match(exp, /\.hero\{background:var\(--sq-card-bg\)/)
})
