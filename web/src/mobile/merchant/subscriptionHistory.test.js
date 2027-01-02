import test from 'node:test'; import assert from 'node:assert'; import fs from 'node:fs'
const s = fs.readFileSync(new URL('./MerchantSubscription.vue', import.meta.url), 'utf8')
test('subscription order history collapsed by default, expandable second level', () => {
  assert.match(s, /const historyExpanded = ref\(false\)/)
  assert.match(s, /class="history-toggle" :aria-expanded="historyExpanded" @click="historyExpanded = !historyExpanded"/)
  assert.match(s, /<template v-if="historyExpanded">[\s\S]*v-for="item in subscriptionOrders"/)
  // pending count stays visible on the collapsed header, payment entry kept inside
  assert.match(s, /pendingOrderCount/)
  assert.match(s, /去付款/)
})
test('subscription top white space compressed, deep blue kept', () => {
  assert.match(s, /\.page-content \{[^}]*padding: 8px 16px/)
  assert.match(s, /\.hero-card \{ padding: 16px;[^}]*background: #1d4ed8/)
})
