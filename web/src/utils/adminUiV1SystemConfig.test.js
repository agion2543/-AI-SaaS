import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const names = ['SystemConfigView.vue', 'SystemPatrolView.vue', 'SystemAiView.vue']
const pages = await Promise.all(names.map((name) => readFile(new URL(`../views/system/system-config/${name}`, import.meta.url), 'utf8')))
const css = await readFile(new URL('../views/system/system-config/system-config.css', import.meta.url), 'utf8')
const composable = await readFile(new URL('../views/system/system-config/useSystemConfig.js', import.meta.url), 'utf8')
const health = await readFile(new URL('../views/system/SystemHealthView.vue', import.meta.url), 'utf8')
const all = pages.join('\n')

test('UI V1 system config: three pages keep page header and summary strip', () => {
  for (const page of pages) {
    assert.ok(page.includes('<PageHeader'))
    assert.ok(page.includes('class="summary-strip"'))
  }
  assert.ok(css.includes('.system-page .summary-strip { border-radius: 12px; box-shadow: none; }'))
  assert.doesNotMatch(css, /border-radius: (?:8|10|16)px/)
  assert.doesNotMatch(css, /box-shadow: (?!none)/)
  assert.doesNotMatch(css, /linear-gradient/)
})

test('UI V1 system config: wide content scrolls and dialog fits narrow screens', () => {
  assert.ok(css.includes('.table-scroll { max-width: 100%; overflow-x: auto; }'))
  assert.ok(css.includes('.table-scroll .el-table { min-width: 720px; }'))
  assert.ok(all.includes('class="command-list table-scroll"'))
  assert.ok(all.includes('width="min(680px,calc(100vw-32px))"'))
  assert.ok(health.includes('class="quality-table-wrap table-scroll"'))
  assert.ok(health.includes('.table-scroll .el-table{min-width:720px}'))
})

test('UI V1 system config: sensitive payment config stays masked by default', () => {
  assert.equal((all.match(/type="password" show-password autocomplete="off"/g) || []).length, 2)
  assert.ok(all.includes('内容默认脱敏展示'))
  assert.ok(all.includes('页面不录入或展示密钥'))
})

test('UI V1 system config: unknown raw codes use Chinese fallbacks', () => {
  assert.ok(composable.includes("'其他状态'"))
  assert.ok(composable.includes("'其他板块'"))
  for (const label of ['供应商适配', '功能与权限', '审计与观测', '人工复核']) assert.ok(all.includes(label))
  assert.doesNotMatch(all, /Provider Adapter|Feature & Access|Audit & Observability|Human Approval|DisabledAIProvider/)
})
