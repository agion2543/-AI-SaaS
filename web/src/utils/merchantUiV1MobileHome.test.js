import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const home = await readFile(new URL('../mobile/merchant/MerchantHome.vue', import.meta.url), 'utf8')
const settings = await readFile(new URL('../mobile/merchant/MerchantSettings.vue', import.meta.url), 'utf8')

test('UI V1 mobile home keeps header then orders AI tables sections', () => {
  const order = ['merchant-header', 'data-home-section="orders"', 'data-home-section="ai"', 'data-home-section="tables"']
  const positions = order.map((marker) => home.indexOf(marker))
  assert.ok(positions.every((pos) => pos >= 0))
  assert.deepEqual([...positions].sort((a, b) => a - b), positions)
  assert.ok(home.includes('v-if="canUseGrowth"'))
})

test('assistant home uses deep-blue visual cards and sound stays in settings', () => {
  assert.match(home, /assistant-hero/)
  assert.match(home, /linear-gradient/)
  assert.ok(home.includes('border-radius: var(--sq-radius-control)'))
  assert.doesNotMatch(home, /订单提示音/)
  assert.ok(settings.includes('订单提示音'))
})
