import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const page = await readFile(new URL('../views/merchants/MerchantDetailView.vue', import.meta.url), 'utf8')

test('UI V1 admin merchant detail contains seven wide tables and responsive dialogs', () => {
  assert.equal((page.match(/class="table-scroll"/g) || []).length, 7)
  assert.ok(page.includes('.table-scroll {\n  max-width: 100%;\n  overflow-x: auto;\n}'))
  for (const width of ['760px', '520px', '560px']) {
    assert.ok(page.includes(`width="min(${width},calc(100vw-32px))"`))
  }
  assert.doesNotMatch(page, /border-radius: (?!12px)/)
  assert.doesNotMatch(page, /box-shadow: (?!none)/)
  assert.ok(page.includes('overflow-wrap: anywhere'))
})

test('admin merchant detail keeps full phone display and existing action guards', () => {
  assert.ok(page.includes('prop="customer_phone" label="顾客手机号"'))
  assert.ok(page.includes('paymentConfig.contact_phone'))
  assert.ok(page.includes("authStore.hasPermission('finance')"))
  assert.ok(page.includes("authStore.hasPermission('operations')"))
  assert.ok(page.includes("authStore.hasPermission('system_admin')"))
})
