import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { createLatestRequestGuard } from './latestRequest.js'

const merchants = await readFile(new URL('../views/merchants/MerchantsView.vue', import.meta.url), 'utf8')
const ordersLogic = await readFile(new URL('../views/orders/useOrders.js', import.meta.url), 'utf8')
const ordersView = await readFile(new URL('../views/orders/OrdersView.vue', import.meta.url), 'utf8')
const anomaliesView = await readFile(new URL('../views/orders/OrdersAnomaliesView.vue', import.meta.url), 'utf8')

test('C-A merchants: successful empty result is normal empty state, never an error', () => {
  assert.doesNotMatch(merchants, /没有返回商家数据/)
  assert.doesNotMatch(merchants, /if \(!total\.value\) loadError/)
  assert.ok(merchants.includes("暂无商家数据（当前筛选无匹配）"))
  assert.match(merchants, /Array\.isArray\(data\.list\)/)
  assert.match(merchants, /hasLoaded\.value = true/)
})

test('C-A merchants: failure, malformed data and 403 are error states with retry; stats independent', () => {
  assert.ok(merchants.includes('权限不足：当前账号无权查看商家列表。'))
  assert.ok(merchants.includes('商家列表接口返回数据格式异常'))
  assert.ok(merchants.includes('@click="load">重试</el-button>'))
  assert.ok(merchants.includes('Promise.allSettled([fetchMerchants(params), fetchMerchantStats()])'))
  assert.ok(merchants.includes("statsLoaded ? merchantStats.total : '—'"))
  assert.doesNotMatch(merchants, /catch[\s\S]{0,200}merchants\.value = \[\]/)
})

test('C-A orders: modules settle independently, malformed/403 marked per module, formulas untouched', () => {
  assert.ok(ordersLogic.includes('Promise.allSettled(modules.map'))
  assert.ok(ordersLogic.includes("loadErrors = reactive({ orders: '', payments: '', refunds: '' })"))
  assert.ok(ordersLogic.includes('loadedModules[name] = true'))
  assert.ok(ordersLogic.includes('接口返回数据格式异常'))
  assert.ok(ordersLogic.includes('权限不足：当前账号无权查看该数据。'))
  assert.doesNotMatch(ordersLogic, /catch[\s\S]{0,200}orders\.value = \[\]/)
  // 金额公式未改
  assert.ok(ordersLogic.includes('const customerTradeNet = computed(() => customerTradeIncome.value - totalRefunded.value)'))
})

test('C-A orders view: first-load failure hides zero summaries; real zero still renders after success', () => {
  assert.ok(ordersView.includes('v-else-if="hasLoaded"'))
  assert.ok(ordersView.includes('订单数据加载失败'))
  assert.ok(ordersView.includes('@click="load">重试</el-button>'))
  assert.ok(ordersView.includes("loadedModules.refunds ? formatMoney(totalRefunded) : '—'"))
  assert.ok(ordersView.includes('formatMoney(platformSubscriptionIncome)'))
  assert.ok(anomaliesView.includes('v-else-if="hasLoaded"'))
  assert.ok(anomaliesView.includes('异常订单加载失败'))
})

test('C-A race: older request resolving later is dropped for both pages guard', async () => {
  for (const src of [merchants, ordersLogic]) {
    assert.ok(src.includes('createLatestRequestGuard()'))
    assert.ok(src.includes('if (!loadGuard.isCurrent(token)) return'))
  }
  const guard = createLatestRequestGuard()
  const applied = []
  const slow = guard.run(() => new Promise((r) => setTimeout(() => r('old'), 20)), { onSuccess: (v) => applied.push(v) })
  const fast = guard.run(async () => 'new', { onSuccess: (v) => applied.push(v) })
  await Promise.all([slow, fast])
  assert.deepEqual(applied, ['new'])
})
