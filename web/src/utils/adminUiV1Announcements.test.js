import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const page = await readFile(new URL('../views/system/AnnouncementsView.vue', import.meta.url), 'utf8')

test('UI V1 announcements: page header and summary strip replace hero', () => {
  assert.ok(page.includes('<PageHeader'))
  assert.ok(page.includes('class="summary-strip"'))
  assert.ok(page.includes('summary-strip__item--hero'))
  assert.doesNotMatch(page, /ANNOUNCEMENTS|page-card hero/)
  assert.ok(page.includes('border-radius:12px'))
  assert.ok(page.includes('box-shadow:none'))
  assert.doesNotMatch(page, /border-radius:(?:8|15|16|18|24)px/)
  assert.doesNotMatch(page, /box-shadow:(?!none)/)
  assert.doesNotMatch(page, /linear-gradient/)
})

test('UI V1 announcements: wide table scrolls and dialog fits narrow screens', () => {
  assert.equal(page.match(/class="table-scroll"/g)?.length, 1)
  assert.ok(page.includes('.table-scroll{overflow-x:auto}'))
  assert.ok(page.includes('width="min(560px,calc(100vw - 32px))"'))
})

test('UI V1 announcements: type and status use Chinese label helpers', () => {
  assert.ok(page.includes('announcementTypeLabel(row.type)'))
  assert.ok(page.includes('announcementStatusLabel(row.status)'))
  assert.doesNotMatch(page, /\{\{ row\.(?:type|status) \}\}/)
})
