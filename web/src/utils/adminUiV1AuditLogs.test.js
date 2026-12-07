import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const page = await readFile(new URL('../views/system/AuditLogsView.vue', import.meta.url), 'utf8')

test('UI V1 audit logs: page header and summary strip replace hero and metric cards', () => {
  assert.ok(page.includes('<PageHeader'))
  assert.ok(page.includes('class="summary-strip"'))
  assert.ok(page.includes('summary-strip__item--hero'))
  assert.doesNotMatch(page, /AUDIT TRAIL|summary-grid|class="page-card hero"/)
  assert.ok(page.includes('.audit-page .summary-strip'))
  assert.ok(page.includes('border-radius: 12px;'))
  assert.ok(page.includes('box-shadow: none;'))
  assert.doesNotMatch(page, /border-radius: (?:8|16|24)px/)
  assert.doesNotMatch(page, /box-shadow: (?!none)/)
  assert.doesNotMatch(page, /linear-gradient/)
})

test('UI V1 audit logs: wide table scrolls and drawer fits narrow screens', () => {
  assert.ok(page.includes('class="table-scroll"'))
  assert.ok(page.includes('.table-scroll {'))
  assert.ok(page.includes('overflow-x: auto;'))
  assert.ok(page.includes('size="min(520px,100vw)"'))
})

test('UI V1 audit logs: unknown raw codes use Chinese fallbacks', () => {
  for (const label of ['其他操作', '其他对象', '其他操作者', '其他状态', '其他方式', '其他来源', '其他结果']) {
    assert.ok(page.includes(label), label)
  }
  assert.doesNotMatch(page, /label: '(?:SUBSCRIPTION|REFUND|MERCHANT)'/)
})

test('UI V1 audit logs: sensitive fields stay masked in raw detail', () => {
  assert.ok(page.includes('敏感字段脱敏展示'))
  assert.ok(page.includes('maskSensitive'))
  assert.ok(page.includes("'已脱敏'"))
  assert.ok(page.includes('未写入审计日志'))
})
