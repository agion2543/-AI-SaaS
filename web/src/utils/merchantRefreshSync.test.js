import assert from 'node:assert/strict'
import test from 'node:test'
import {
  classifyOrderLoadError,
  createDirtyRefreshRunner,
  createForegroundRefresher,
  createPullRefreshController,
  isMerchantAlertConfirmed,
  shouldShowNewOrderBanner
} from './merchantRefreshSync.js'

const deferred = () => {
  let resolve
  const promise = new Promise((r) => { resolve = r })
  return { promise, resolve }
}
const fakeEvents = () => {
  const handlers = {}
  return {
    hidden: false,
    addEventListener: (name, fn) => { handlers[name] = fn },
    removeEventListener: (name) => { delete handlers[name] },
    emit: (name) => handlers[name]?.(),
    has: (name) => Boolean(handlers[name])
  }
}
const fakeTimer = () => {
  let tick = null
  return {
    setTimer: (fn) => { tick = fn; return 1 },
    clearTimer: () => { tick = null },
    fire: () => tick?.(),
    get active() { return Boolean(tick) }
  }
}

test('alert stays confirmed during background refreshing, unconfirmed only on error/invalid/never loaded', () => {
  const base = { generatedAt: '2026-12-23T00:00:00Z', connectionError: '', rawDataValid: true, total: 2 }
  assert.equal(isMerchantAlertConfirmed(base), true)
  // refreshing is intentionally not an input: last success remains confirmed
  assert.equal(isMerchantAlertConfirmed({ ...base, refreshing: true }), true)
  assert.equal(isMerchantAlertConfirmed({ ...base, connectionError: 'x' }), false)
  assert.equal(isMerchantAlertConfirmed({ ...base, rawDataValid: false }), false)
  assert.equal(isMerchantAlertConfirmed({ ...base, generatedAt: null }), false)
  assert.equal(isMerchantAlertConfirmed({ ...base, total: 0 }), true)
})

test('dirty runner dedupes in-flight and补发 exactly one round for post-operation refresh', async () => {
  const gate = deferred()
  let calls = 0
  const runner = createDirtyRefreshRunner(async () => {
    calls += 1
    if (calls === 1) await gate.promise
    return calls
  })
  const first = runner.run()
  const second = runner.run() // operation refresh during in-flight poll
  const third = runner.run()
  assert.equal(calls, 1)
  gate.resolve()
  assert.equal(await first, 2)
  assert.equal(await second, 2)
  assert.equal(await third, 2)
  assert.equal(calls, 2)
})

test('dirty runner caps pathological self-retriggering instead of looping forever', async () => {
  let calls = 0
  const runner = createDirtyRefreshRunner(async () => {
    calls += 1
    runner.run()
  }, { maxReruns: 3 })
  await runner.run()
  assert.ok(calls <= 5, `calls=${calls}`)
})

test('foreground refresher polls on interval, stops when hidden or gated, resumes on visibility/pageshow/online', async () => {
  const doc = fakeEvents()
  const win = fakeEvents()
  const timer = fakeTimer()
  let calls = 0
  let gated = false
  const refresher = createForegroundRefresher({
    intervalMs: 45000,
    task: () => { calls += 1 },
    shouldRun: () => !gated,
    doc, win, setTimer: timer.setTimer, clearTimer: timer.clearTimer
  })
  refresher.start()
  timer.fire(); assert.equal(calls, 1) // 定时刷新更新
  doc.hidden = true
  timer.fire(); assert.equal(calls, 1) // 隐藏停止
  win.emit('online'); assert.equal(calls, 1)
  doc.hidden = false
  doc.emit('visibilitychange'); assert.equal(calls, 2) // 后台恢复
  win.emit('pageshow'); assert.equal(calls, 3)
  win.emit('online'); assert.equal(calls, 4) // 网络恢复
  gated = true // 弹窗打开/提交中
  timer.fire(); win.emit('online'); assert.equal(calls, 4)
  gated = false
  refresher.stop()
  assert.equal(timer.active, false)
  assert.equal(doc.has('visibilitychange'), false)
  timer.fire(); assert.equal(calls, 4)
})

test('detail-style silent polling updates state when order changes, gated by dialog/busy', async () => {
  const doc = fakeEvents(); const win = fakeEvents(); const timer = fakeTimer()
  let serverStatus = 'pending'
  let shownStatus = 'pending'
  let dialogOpen = false
  const refresher = createForegroundRefresher({
    intervalMs: 15000,
    task: async () => { shownStatus = serverStatus },
    shouldRun: () => !dialogOpen,
    doc, win, setTimer: timer.setTimer, clearTimer: timer.clearTimer
  })
  refresher.start()
  serverStatus = 'payment_confirming'
  await timer.fire()
  assert.equal(shownStatus, 'payment_confirming')
  dialogOpen = true
  serverStatus = 'received'
  await timer.fire()
  assert.equal(shownStatus, 'payment_confirming')
  refresher.stop()
})

test('new order banner appears for unknown latest/total growth, not before baseline or when known', () => {
  assert.equal(shouldShowNewOrderBanner({ baselineTotal: null, total: 1, latestId: 9, knownIds: [] }), false)
  assert.equal(shouldShowNewOrderBanner({ baselineTotal: 1, total: 1, latestId: 9, knownIds: [9, 8] }), false)
  assert.equal(shouldShowNewOrderBanner({ baselineTotal: 1, total: 2, latestId: 10, knownIds: [9] }), true)
  assert.equal(shouldShowNewOrderBanner({ baselineTotal: 1, total: 2, latestId: 9, knownIds: [9] }), true)
  assert.equal(shouldShowNewOrderBanner({ baselineTotal: 2, total: 1, latestId: 9, knownIds: [9] }), false)
})

test('pull refresh really calls server task, click-banner refresh updates, failure keeps stale flag', async () => {
  let serverOrders = [1]
  let shown = [1]
  let fail = false
  const controller = createPullRefreshController(async () => {
    if (fail) return false
    shown = [...serverOrders]
    return true
  })
  serverOrders = [2, 1]
  assert.equal(await controller.pull(), true)
  assert.deepEqual(shown, [2, 1])
  assert.equal(controller.state.refreshing, false)
  assert.equal(controller.state.stale, false)
  fail = true
  assert.equal(await controller.pull(), false)
  assert.deepEqual(shown, [2, 1]) // 保留旧列表
  assert.equal(controller.state.stale, true) // 标注过期
})

test('order load error classification distinguishes 404 from network failure', () => {
  assert.equal(classifyOrderLoadError({ response: { status: 404 } }), 'not_found')
  assert.equal(classifyOrderLoadError({ response: { status: 500 } }), 'load_failed')
  assert.equal(classifyOrderLoadError(new Error('Network Error')), 'load_failed')
  assert.equal(classifyOrderLoadError(null), 'load_failed')
})

test('sequence guard pattern: stale response cannot overwrite newer data', async () => {
  // Mirrors page guards (today/orders/table/detail seq): only latest applies.
  let seq = 0
  let shown = null
  const load = async (gate, value) => {
    const token = ++seq
    await gate.promise
    if (token === seq) shown = value
  }
  const slow = deferred(); const fast = deferred()
  const p1 = load(slow, 'old')
  const p2 = load(fast, 'new')
  fast.resolve(); await p2
  slow.resolve(); await p1
  assert.equal(shown, 'new')
})
