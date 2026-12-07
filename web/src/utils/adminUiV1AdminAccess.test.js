import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const page = await readFile(new URL('../views/system/AdminAccessView.vue', import.meta.url), 'utf8')

test('UI V1 admin access: page header and summary strip replace hero', () => {
  assert.ok(page.includes('<PageHeader'))
  assert.ok(page.includes('class="summary-strip"'))
  assert.ok(page.includes('summary-strip__item--hero'))
  assert.doesNotMatch(page, /SECURITY · ADMIN ACCESS|page-heading/)
  assert.ok(page.includes('border-radius:12px'))
  assert.ok(page.includes('box-shadow:none'))
  assert.doesNotMatch(page, /border-radius:(?:8|15|16|24)px/)
  assert.doesNotMatch(page, /box-shadow:(?!none)/)
  assert.doesNotMatch(page, /linear-gradient/)
})

test('UI V1 admin access: wide tables scroll and dialogs fit narrow screens', () => {
  assert.equal(page.match(/class="table-scroll"/g)?.length, 2)
  assert.ok(page.includes('.table-scroll{overflow-x:auto}'))
  assert.ok(page.includes('width="min(560px,calc(100vw - 32px))"'))
  assert.ok(page.includes('width="min(520px,calc(100vw - 32px))"'))
})

test('UI V1 admin access: permission and status raw codes use Chinese labels', () => {
  assert.ok(page.includes("'其他权限'"))
  assert.ok(page.includes("'其他状态'"))
  assert.doesNotMatch(page, /\{\{ permission\.code \}\}/)
  assert.doesNotMatch(page, /permissionName = .* \|\| code/)
})
