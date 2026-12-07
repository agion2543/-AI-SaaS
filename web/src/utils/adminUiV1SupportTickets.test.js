import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { supportTicketCategoryLabel, supportTicketStatusLabel } from './supportTickets.js'

const page = await readFile(new URL('../views/platform/SupportTicketsView.vue', import.meta.url), 'utf8')

test('UI V1 support tickets: page header and summary strip replace hero cards', () => {
  assert.ok(page.includes('<PageHeader'))
  assert.ok(page.includes('class="summary-strip"'))
  assert.ok(page.includes('summary-strip__item--hero'))
  assert.doesNotMatch(page, /SUPPORT TICKETS|summary-grid|summary-card/)
  assert.ok(page.includes('border-radius:12px'))
  assert.ok(page.includes('box-shadow:none'))
  assert.doesNotMatch(page, /border-radius:(?:8|15|16|18|24)px/)
  assert.doesNotMatch(page, /box-shadow:(?!none)/)
  assert.doesNotMatch(page, /linear-gradient/)
})

test('UI V1 support tickets: wide table scrolls, drawer and dialog fit narrow screens', () => {
  assert.equal(page.match(/class="table-scroll"/g)?.length, 1)
  assert.ok(page.includes('.table-scroll{overflow-x:auto}'))
  assert.ok(page.includes('size="min(520px,100vw)"'))
  assert.ok(page.includes('width="min(520px,calc(100vw - 32px))"'))
})

test('UI V1 support tickets: unknown category and status use Chinese fallback', () => {
  assert.equal(supportTicketCategoryLabel('unknown_code'), '其他分类')
  assert.equal(supportTicketStatusLabel('unknown_code'), '其他状态')
  assert.ok(page.includes('supportTicketCategoryLabel(row.category)'))
  assert.ok(page.includes('supportTicketStatusLabel(row.status)'))
})
