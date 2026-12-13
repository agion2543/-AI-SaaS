import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { createLatestRequestGuard } from './latestRequest.js'
import {
  requiredConfigKeys, validateConfigList, validateMaintenanceNotice
} from './systemConfigCompleteness.js'

const dashboard = await readFile(new URL('../views/dashboard/DashboardView.vue', import.meta.url), 'utf8')
const composable = await readFile(new URL('../views/system/system-config/useSystemConfig.js', import.meta.url), 'utf8')
const configView = await readFile(new URL('../views/system/system-config/SystemConfigView.vue', import.meta.url), 'utf8')

const deferred = () => {
  let resolve, reject
  const promise = new Promise((res, rej) => { resolve = res; reject = rej })
  return { promise, resolve, reject }
}

// Simulate the dashboard state machine on top of the same guard the page uses.
function dashboardSim() {
  const guard = createLatestRequestGuard()
  const state = { data: null, loadedRange: null, error: false, loading: false }
  const load = (range, task) => {
    state.loading = true
    return guard.run(task, {
      onSuccess: (res) => { state.data = res; state.loadedRange = range; state.error = false },
      onError: () => { state.error = true },
      onSettled: () => { state.loading = false }
    })
  }
  return { state, load }
}

test('P1-1 A then B, B returns first, A late return cannot overwrite B or its range', async () => {
  const { state, load } = dashboardSim()
  const a = deferred(), b = deferred()
  const pa = load(['2026-12-01', '2026-12-01'], () => a.promise)
  const pb = load(['2026-12-02', '2026-12-02'], () => b.promise)
  b.resolve({ tag: 'B' }); await pb
  assert.equal(state.data.tag, 'B')
  assert.deepEqual(state.loadedRange, ['2026-12-02', '2026-12-02'])
  a.resolve({ tag: 'A' }); await pa
  assert.equal(state.data.tag, 'B')
  assert.deepEqual(state.loadedRange, ['2026-12-02', '2026-12-02'])
  assert.equal(state.loading, false)
})

test('P1-1 A fails late, B succeeds: no error state from stale A', async () => {
  const { state, load } = dashboardSim()
  const a = deferred(), b = deferred()
  const pa = load(['A'], () => a.promise)
  const pb = load(['B'], () => b.promise)
  b.resolve({ tag: 'B' }); await pb
  a.reject(new Error('late fail')); await pa
  assert.equal(state.error, false)
  assert.equal(state.data.tag, 'B')
})

test('P1-1 B fails: old A data kept with A range label and error flag', async () => {
  const { state, load } = dashboardSim()
  await load(['2026-12-01', '2026-12-01'], async () => ({ tag: 'A' }))
  await load(['2026-12-02', '2026-12-02'], async () => { throw new Error('fail') })
  assert.equal(state.data.tag, 'A')
  assert.deepEqual(state.loadedRange, ['2026-12-01', '2026-12-01'])
  assert.equal(state.error, true)
})

test('P1-1 rapid switching and retry interleave: only latest applies', async () => {
  const { state, load } = dashboardSim()
  const ds = [deferred(), deferred(), deferred(), deferred()]
  const ps = ds.map((d, i) => load([`R${i}`], () => d.promise))
  ds[3].resolve({ tag: 'R3' }); await ps[3]
  ds[0].resolve({ tag: 'R0' }); ds[2].reject(new Error('x')); ds[1].resolve({ tag: 'R1' })
  await Promise.all(ps)
  assert.equal(state.data.tag, 'R3')
  assert.deepEqual(state.loadedRange, ['R3'])
  assert.equal(state.error, false)
  assert.equal(state.loading, false)
})

test('P1-1 dashboard wiring: guard, loadedRange label, warning kept during retry', () => {
  assert.ok(dashboard.includes('createLatestRequestGuard()'))
  assert.ok(dashboard.includes('loadedRange.value = requestedRange'))
  assert.ok(dashboard.includes('const range = loadedRange.value'))
  assert.ok(dashboard.includes('上次成功加载的数据（${rangeText} 区间）'))
  // load() no longer clears the stale warning up front
  const loadFn = dashboard.slice(dashboard.indexOf('const load = async'), dashboard.indexOf('const loadFunnel'))
  assert.doesNotMatch(loadFn, /loadError\.value = false\n  await|loading\.value = true\n  loadError/)
})

const fullList = (keys, value = 'v') => keys.map((k) => ({ config_key: k, config_value: value }))

test('P1-2 required keys differ by role; complete lists validate', () => {
  assert.deepEqual(requiredConfigKeys(false), ['site_name', 'filing_info', 'notice'])
  assert.equal(requiredConfigKeys(true).length, 7)
  assert.equal(validateConfigList(fullList(requiredConfigKeys(true)), true).ok, true)
  assert.equal(validateConfigList(fullList(requiredConfigKeys(false)), false).ok, true)
})

test('P1-2 role-filtered payment keys: ordinary ok, super incomplete', () => {
  const ordinaryOnly = fullList(requiredConfigKeys(false))
  assert.equal(validateConfigList(ordinaryOnly, false).ok, true)
  const asSuper = validateConfigList(ordinaryOnly, true)
  assert.equal(asSuper.ok, false)
  assert.deepEqual(asSuper.missing, [
    'payment_gateway', 'platform_alipay_qr_code', 'platform_wechat_qr_code', 'platform_subscription_note'
  ])
})

test('P1-2 missing, non-string, non-array are incomplete; empty string QR is legitimate', () => {
  const keys = requiredConfigKeys(true)
  assert.equal(validateConfigList(fullList(keys.slice(1)), true).ok, false)
  const badType = fullList(keys); badType[0] = { config_key: keys[0], config_value: null }
  assert.equal(validateConfigList(badType, true).ok, false)
  assert.equal(validateConfigList(null, true).ok, false)
  assert.equal(validateConfigList(undefined, false).ok, false)
  const emptyQr = fullList(keys)
  emptyQr.find((i) => i.config_key === 'platform_alipay_qr_code').config_value = ''
  assert.equal(validateConfigList(emptyQr, true).ok, true)
})

test('P1-2 maintenance notice completeness', () => {
  const good = { published: false, title: '', window_start: '', window_end: '', expected_impact: '', preparation: '' }
  assert.equal(validateMaintenanceNotice(good).ok, true)
  assert.equal(validateMaintenanceNotice({ ...good, title: undefined }).ok, false)
  assert.equal(validateMaintenanceNotice({ ...good, published: 'yes' }).ok, false)
  assert.equal(validateMaintenanceNotice(null).ok, false)
})

test('P1-2 composable wiring: lock-first, completeness gate, reload/save guards', () => {
  // reload locks before requesting
  assert.match(composable, /const loadConfigs = async \(\) => \{\n(?:.*\n)*?\s+configsLoaded\.value = false\n\s+configsLoading\.value = true/)
  assert.match(composable, /const loadMaintenanceNotice = async \(\) => \{\n\s+maintenanceNoticeLoaded\.value = false/)
  assert.ok(composable.includes('validateConfigList(res.data, isSuperAdmin.value)'))
  assert.ok(composable.includes('系统配置加载不完整'))
  // save reentrancy + reload-result honesty
  assert.ok(composable.includes('if (configsSaving.value) return'))
  assert.ok(composable.includes('const reloaded = await loadConfigs()'))
  assert.ok(composable.includes('回读未完整加载，表单已锁定'))
  assert.ok(composable.includes('回读不完整，表单已锁定'))
  // upload guarded in composable, super-only
  assert.ok(composable.includes('if (!isSuperAdmin.value || !configsLoaded.value)'))
})

test('P1-2 view wiring: payment section super-only, no fake 待配置/0 for non-super', () => {
  assert.equal((configView.match(/v-if="isSuperAdmin" label=/g) || []).length, 5)
  assert.ok(configView.includes("!isSuperAdmin ? '超管维护'"))
  assert.ok(configView.includes("!isSuperAdmin ? '无权查看'"))
  assert.ok(configView.includes('收款策略与平台收款码仅超管可查看和维护'))
  assert.ok(configView.includes(':disabled="!configsLoaded || configsSaving"'))
})
