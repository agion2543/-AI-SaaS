import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const page = await readFile(new URL('../views/merchants/MerchantsView.vue', import.meta.url), 'utf8')
const api = await readFile(new URL('../api/modules.js', import.meta.url), 'utf8')

test('UI V1 admin merchants uses one flat summary strip and contained table', () => {
  assert.ok(page.includes('<PageHeader'))
  assert.ok(page.includes('class="summary-strip admin-merchants-summary-strip"'))
  assert.ok(page.includes('border-radius:12px;box-shadow:none'))
  assert.ok(page.includes('class="table-scroll"'))
  assert.ok(page.includes('.table-scroll{max-width:100%;overflow-x:auto}'))
  assert.doesNotMatch(page, /PageHero|MetricCard|linear-gradient|radial-gradient/)
  assert.doesNotMatch(page, /box-shadow: (?!none)/)
})

test('admin merchants keeps real endpoints, permissions and masked phone display', () => {
  assert.ok(api.includes("fetchMerchants = (params) => http.get('/admin/merchants'"))
  assert.ok(page.includes('fetchMerchantStats()'))
  assert.ok(page.includes("authStore.hasPermission('operations')"))
  assert.ok(page.includes("authStore.hasPermission('finance')"))
  assert.ok(page.includes('联系人手机号（脱敏）'))
  assert.ok(page.includes('maskPhone(row.contact_phone)'))
  assert.doesNotMatch(page, /prop="contact_phone"/)
})
