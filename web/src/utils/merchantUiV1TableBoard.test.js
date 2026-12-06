import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const page = await readFile(new URL('../views/merchants/MerchantTableBoardView.vue', import.meta.url), 'utf8')

test('UI V1 table board uses PageHeader and summary strip, no gradient or shadow panels', () => {
  assert.ok(page.includes('<PageHeader'))
  assert.ok(page.includes('class="board-strip"'))
  assert.doesNotMatch(page, /PageHero|MetricCard|linear-gradient|radial-gradient|box-shadow/)
  assert.doesNotMatch(page, /库存管理|库存数量/)
})

test('UI V1 keeps table board actions wired', () => {
  assert.ok(page.includes('@click="openTable(table)"'))
  assert.ok(page.includes("runOrderAction('confirm_payment')"))
  assert.ok(page.includes("runTableAction('finish_cleaning')"))
  assert.ok(page.includes('size="min(520px, 100vw)"'))
})
