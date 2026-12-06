import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const home = await readFile(new URL('../mobile/merchant/MerchantHome.vue', import.meta.url), 'utf8')
const settings = await readFile(new URL('../mobile/merchant/MerchantSettings.vue', import.meta.url), 'utf8')

test('UI V1 mobile home keeps header then orders tables AI sections', () => {
  const order = ['merchant-header', 'data-home-section="orders"', 'data-home-section="tables"', 'data-home-section="ai"']
  const positions = order.map((marker) => home.indexOf(marker))
  assert.ok(positions.every((pos) => pos >= 0))
  assert.deepEqual([...positions].sort((a, b) => a - b), positions)
  assert.ok(home.includes('v-if="canUseGrowth"'))
})

test('UI V1 mobile home uses 12px flat cards and sound stays in settings', () => {
  assert.doesNotMatch(home, /box-shadow|linear-gradient|border-radius: 16px/)
  assert.ok(home.includes('border-radius: 12px'))
  assert.doesNotMatch(home, /订单提示音/)
  assert.ok(settings.includes('订单提示音'))
})
