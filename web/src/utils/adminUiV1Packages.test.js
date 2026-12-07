import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const page = await readFile(new URL('../views/packages/PackagesView.vue', import.meta.url), 'utf8')

test('UI V1 platform packages: page header, summary strip and 12px no-shadow surfaces', () => {
  assert.ok(page.includes('<PageHeader'))
  assert.ok(page.includes('class="summary-strip"'))
  assert.ok(page.includes('border-radius: 12px'))
  assert.ok(page.includes('box-shadow: none'))
  assert.doesNotMatch(page, /box-shadow: (?!none)/)
  assert.doesNotMatch(page, /linear-gradient/)
  assert.doesNotMatch(page, /class="metric-grid"/)
})

test('UI V1 platform packages: wide table scrolls and dialog fits narrow screens', () => {
  assert.equal((page.match(/class="table-scroll"/g) || []).length, 1)
  assert.ok(page.includes('.table-scroll {'))
  assert.ok(page.includes('overflow-x: auto'))
  assert.ok(page.includes('width="min(520px,calc(100vw-32px))"'))
  assert.ok(page.includes(':xs="24" :sm="12"'))
})

test('UI V1 platform packages: unvalidated price copy is explicit', () => {
  assert.ok((page.match(/尚未经真实商家付费验证/g) || []).length >= 3)
  assert.ok(page.includes('价格为系统配置'))
})

test('platform packages keeps plan loading and save entries unchanged', () => {
  assert.ok(page.includes('fetchMerchantPlans()'))
  assert.ok(page.includes('updateMerchantPlan(form.id, payload)'))
  assert.ok(page.includes('createMerchantPlan(payload)'))
  assert.ok(page.includes('@click="openDialog()"'))
  assert.ok(page.includes('@click="openDialog(plan)"'))
})
