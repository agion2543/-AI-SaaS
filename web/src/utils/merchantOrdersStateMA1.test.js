import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { createLatestRequestGuard } from './latestRequest.js'

const list = await readFile(new URL('../views/merchants/MerchantOrdersView.vue', import.meta.url), 'utf8')
const detail = await readFile(new URL('../views/merchants/MerchantOrderDetailView.vue', import.meta.url), 'utf8')

test('M-A1 list: first failure is error+retry, summary shows dash, never empty/zero impersonation', () => {
  assert.ok(list.includes("hasLoadedForQuery ? total : '—'"))
  assert.ok(list.includes("hasLoadedForQuery ? formatMoney(pageNetReceived) : '—'"))
  assert.ok(list.includes('订单加载失败，无法确认当前是否有订单，请重试。'))
  assert.ok(list.includes('v-if="loadError && !hasLoadedForQuery"'))
  assert.ok(list.includes('@click="loadOrders()">重试</el-button>'))
  assert.doesNotMatch(list, /catch[\s\S]{0,300}orders\.value = \[\]/)
  // 格式异常与 403 不转空数组
  assert.ok(list.includes("!Array.isArray(res.data?.list) || typeof res.data?.total !== 'number'"))
  assert.ok(list.includes('权限不足：当前账号无权查看订单列表。'))
})

test('M-A1 list: real zero renders normally; refresh/polling failure keeps old data labelled with success time', () => {
  assert.ok(list.includes("'暂无扫码点单订单'"))
  assert.ok(list.includes('hasLoaded.value = true'))
  assert.ok(list.includes('同步失败，以下为上次成功数据（${lastRefreshAt.value}），不是最新订单，请重试。'))
  assert.ok(list.includes('loadOrders({ silent: true, notify: true })'))
  assert.ok(list.includes("loadError.value = ''"))
  // 筛选变化后旧数据不冒充新筛选结果
  assert.ok(list.includes('lastSuccessQueryKey.value === currentQueryKey.value'))
  assert.ok(list.includes('hasLoadedForQuery.value ? visibleOrders.value : []'))
})

test('M-A1 list: store filter failure is independent and does not clear orders', () => {
  assert.ok(list.includes('门店列表加载失败，门店筛选不可用（订单列表不受影响），请重试。'))
  assert.ok(list.includes('@click="loadStores">重试加载门店</el-button>'))
  assert.doesNotMatch(list, /catch[\s\S]{0,200}stores\.value = \[\]/)
})

test('M-A1 detail: 404/403/failure distinguished, no fake order, print and actions disabled until loaded', () => {
  assert.ok(detail.includes('订单不存在或已被删除。'))
  assert.ok(detail.includes('权限不足：当前账号无权查看该订单。'))
  assert.ok(detail.includes('订单详情加载失败，无法确认订单状态，请重试。'))
  assert.ok(detail.includes('v-else-if="hasLoadedCurrent"'))
  assert.ok(detail.includes(':disabled="!hasLoadedCurrent" @click="printOrder"'))
  assert.ok(detail.includes("if (!hasLoadedCurrent.value) { ElMessage.warning('订单尚未加载成功，不能打印。'); return }"))
  assert.ok(detail.includes('watch(() => route.params.id'))
})

test('M-A1 detail: action success with refresh failure is explicitly not latest data', () => {
  assert.ok(detail.includes('操作已成功，但订单详情刷新失败，当前展示可能不是最新数据，请重试刷新。'))
  assert.ok(detail.includes('详情刷新失败，当前展示可能不是最新数据。'))
  assert.ok((detail.match(/refreshAfterAction\(/g) || []).length >= 7)
})

test('M-A1 race behaviour: guard drops older list/detail results resolving later (success and failure)', async () => {
  for (const src of [list, detail]) assert.ok(src.includes('createLatestRequestGuard()'))
  const guard = createLatestRequestGuard()
  const applied = []
  const slow = guard.run(() => new Promise((r) => setTimeout(() => r('old-order'), 25)), { onSuccess: (v) => applied.push(v) })
  const fast = guard.run(async () => 'new-order', { onSuccess: (v) => applied.push(v) })
  await Promise.all([slow, fast])
  assert.deepEqual(applied, ['new-order'])
  const guard2 = createLatestRequestGuard()
  const errors = []
  const slowFail = guard2.run(() => new Promise((_, rej) => setTimeout(() => rej(new Error('old')), 25)), { onError: (e) => errors.push(e.message) })
  const fastOk = guard2.run(async () => 'ok', { onSuccess: (v) => errors.push(v) })
  await Promise.all([slowFail, fastOk])
  assert.deepEqual(errors, ['ok'])
})

test('M-A1 detail: route switch closes old-order overlays and clears temporary forms', () => {
  for (const flag of ['refundDrawerVisible', 'refundDialogVisible', 'manualRefundDialogVisible', 'noteDialogVisible']) {
    assert.ok(detail.includes(`${flag}.value = false`), flag)
  }
  for (const clear of ["noteForm.merchant_note = ''", 'refundForm.amount_yuan = 0', "refundForm.reason = ''", 'manualRefundForm.amount_yuan = 0', "manualRefundForm.reason = ''"]) {
    assert.ok(detail.includes(clear), clear)
  }
  assert.match(detail, /watch\(\(\) => route\.params\.id[\s\S]{0,200}resetOrderActionState\(\)/)
})

test('M-A1 detail: submit functions re-check current order; in-flight success is not misreported or applied to new order', () => {
  // 备注/支付宝退款/线下登记均在提交开始与确认框后校验当前订单
  assert.ok((detail.match(/guardCurrentOrderAction\(actionOrderId\)/g) || []).length >= 6)
  assert.ok(detail.includes("ElMessage.warning('订单已切换，未提交旧订单操作。')"))
  assert.ok(detail.includes('原订单${outcome.message}（当前已切换订单）'))
  assert.ok(detail.includes('原订单线下退款登记已提交（当前已切换订单）'))
  assert.ok(detail.includes('原订单备注已保存（当前已切换订单）'))
  // 旧订单操作结果不刷新新订单页
  assert.ok(detail.includes('if (expectedOrderId != null && !isStillOnOrderRoute(expectedOrderId)) return false'))
  // 正常路径保留
  assert.ok(detail.includes('refundSubmitOutcome(res?.data)'))
  assert.ok(detail.includes("ElMessage.success('备注已保存')"))
})
