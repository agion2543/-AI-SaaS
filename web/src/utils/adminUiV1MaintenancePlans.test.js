import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const page = await readFile(new URL('../views/system/MaintenancePlansView.vue', import.meta.url), 'utf8')

test('UI V1 maintenance plans: page header and summary strip replace hero', () => {
  assert.ok(page.includes('<PageHeader'))
  assert.ok(page.includes('class="summary-strip"'))
  assert.ok(page.includes('summary-strip__item--hero'))
  assert.doesNotMatch(page, />MAINTENANCE<|page-card hero/)
  assert.ok(page.includes('border-radius:12px'))
  assert.ok(page.includes('box-shadow:none'))
  assert.doesNotMatch(page, /border-radius:(?:8|14|15|16|18|24)px/)
  assert.doesNotMatch(page, /box-shadow:(?!none)/)
  assert.doesNotMatch(page, /linear-gradient/)
})

test('UI V1 maintenance plans: wide table scrolls and dialog fits narrow screens', () => {
  assert.equal(page.match(/class="table-scroll"/g)?.length, 1)
  assert.ok(page.includes('.table-scroll{overflow-x:auto}'))
  assert.ok(page.includes('width="min(560px,calc(100vw - 32px))"'))
})

test('UI V1 maintenance plans: status and modules use Chinese label helpers', () => {
  assert.ok(page.includes('maintenanceStatusLabel(row.status)'))
  assert.ok(page.includes('maintenanceModulesLabel(row.affected_modules)'))
  assert.doesNotMatch(page, /\{\{ row\.(?:status|affected_modules|window_start|window_end) \}\}/)
})
