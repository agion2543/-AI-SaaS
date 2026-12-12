import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { formatHealthAge, formatHealthBytes, formatHealthPercent, healthStatusLabel, summarizeDataQuality } from './adminSystemHealth.js'

test('system health formatting is honest for missing values', () => {
  assert.equal(formatHealthPercent(0.0123), '1.23%')
  assert.equal(formatHealthPercent(undefined), '—')
  assert.equal(formatHealthBytes(2048), '2.0 KB')
  assert.equal(formatHealthBytes(0), '—')
  assert.equal(formatHealthAge(2.5), '2.5 小时前')
  assert.equal(healthStatusLabel('unavailable'), '不可用')
})

test('data quality summary counts anomalies without inventing checks', () => {
  const summary = summarizeDataQuality({ checks: [{ count: 0 }, { count: 2 }, { count: 3 }] })
  assert.deepEqual(
    { total: summary.totalChecks, bad: summary.checksWithAnomalies, anomalies: summary.totalAnomalies },
    { total: 3, bad: 2, anomalies: 5 }
  )
})

test('UI V1 system health page wires read-only endpoints and menu entry', () => {
  const view = readFileSync(new URL('../views/system/SystemHealthView.vue', import.meta.url), 'utf8')
  const api = readFileSync(new URL('../api/modules.js', import.meta.url), 'utf8')
  const router = readFileSync(new URL('../router/index.js', import.meta.url), 'utf8')
  const layout = readFileSync(new URL('../layout/AdminLayout.vue', import.meta.url), 'utf8')
  const registry = readFileSync(new URL('./adminNavigation.js', import.meta.url), 'utf8')
  assert.match(api, /fetchAdminDataQuality.*\/admin\/data-quality/)
  assert.match(api, /fetchAdminRuntimeStatus.*\/admin\/runtime-status/)
  assert.match(view, /数据质量/)
  assert.match(view, /运行状态/)
  assert.doesNotMatch(view, /DSN|password|secret/i)
  assert.match(router, /system\/health/)
  assert.match(layout, /adminVisibleSections/)
  assert.match(registry, /\/admin\/system\/health/)
})

test('UI V1 ops dashboard light convergence keeps PageHeader and 12px panels', () => {
  const view = readFileSync(new URL('../views/merchants/MerchantOpsDashboardView.vue', import.meta.url), 'utf8')
  assert.match(view, /<PageHeader/)
  assert.match(view, /\.page-card \{[^}]*border-radius: 12px/)
  assert.match(view, /\.health-check \{[^}]*border-radius: 12px/)
  assert.doesNotMatch(view, /linear-gradient/)
})
