import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const page = await readFile(new URL('../views/merchants/MerchantCustomersView.vue', import.meta.url), 'utf8')
const api = await readFile(new URL('../api/modules.js', import.meta.url), 'utf8')

test('UI V1 customers uses PageHeader and summary strip, no hero or gradient', () => {
  assert.ok(page.includes('<PageHeader'))
  assert.ok(page.includes('class="customers-strip"'))
  assert.doesNotMatch(page, /PageHero|MetricCard|linear-gradient|radial-gradient|box-shadow/)
  assert.doesNotMatch(page, /库存管理|导出顾客|exportCustomer/)
})

test('repurchase loop card is wired to the real backend endpoint', () => {
  assert.ok(api.includes("fetchMerchantRepurchaseLoop = () => http.get('/merchant/ops-dashboard/repurchase-loop')"))
  assert.ok(page.includes('fetchMerchantRepurchaseLoop()'))
  assert.ok(page.includes('v-if="canUseGrowth" class="repurchase-card"'))
  assert.ok(page.includes('暂无分层顾客，也未发过定向券'))
  assert.ok(page.includes('width="min(520px, calc(100vw - 32px))"'))
})
