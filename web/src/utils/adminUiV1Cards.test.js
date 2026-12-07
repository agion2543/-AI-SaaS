import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const page = await readFile(new URL('../views/cards/CardsView.vue', import.meta.url), 'utf8')

test('UI V1 admin cards: page header, summary strip and 12px no-shadow surfaces', () => {
  assert.ok(page.includes('<PageHeader'))
  assert.ok(page.includes('class="summary-strip"'))
  assert.ok(page.includes('border-radius: 12px'))
  assert.ok(page.includes('box-shadow: none'))
  assert.doesNotMatch(page, /box-shadow: (?!none)/)
  assert.doesNotMatch(page, /linear-gradient/)
  assert.doesNotMatch(page, /class="stat-grid"/)
  assert.doesNotMatch(page, /CARD CODES/)
})

test('UI V1 admin cards: wide table scrolls and dialog fits narrow screens', () => {
  assert.equal((page.match(/class="table-scroll"/g) || []).length, 1)
  assert.ok(page.includes('.table-scroll {'))
  assert.ok(page.includes('overflow-x: auto'))
  assert.ok(page.includes('width="min(520px,calc(100vw-32px))"'))
  assert.ok(page.includes(':xs="24" :sm="12"'))
})

test('UI V1 admin cards: status labels are Chinese and codes stay masked', () => {
  assert.ok(page.includes("unused: '未兑换'"))
  assert.ok(page.includes("used: '已兑换'"))
  assert.ok(page.includes("expired: '已失效'"))
  assert.ok(page.includes("'其他状态'"))
  assert.ok(page.includes('卡密（脱敏）'))
  assert.ok(page.includes('列表中的卡密已脱敏展示'))
})

test('admin cards keeps load and generate entries unchanged', () => {
  assert.ok(page.includes('fetchCards()'))
  assert.ok(page.includes('fetchPackages()'))
  assert.ok(page.includes('batchCards({ package_id: form.package_id, count: form.count, quota: form.quota })'))
  assert.ok(page.includes('@click="dialogVisible = true"'))
  assert.ok(page.includes('@click="generate"'))
})
