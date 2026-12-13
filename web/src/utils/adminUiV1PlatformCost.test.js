import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const names = [
  'PlatformCostExpensesView.vue',
  'PlatformCostAiUsageView.vue',
  'PlatformCostAiBudgetView.vue',
  'PlatformCostTimeLogsView.vue',
  'PlatformCostIncomeView.vue',
  'PlatformCostMrrView.vue',
]
const pages = await Promise.all(names.map((name) => readFile(new URL(`../views/system/platform-cost/${name}`, import.meta.url), 'utf8')))
const css = await readFile(new URL('../views/system/platform-cost/platform-cost.css', import.meta.url), 'utf8')
const all = pages.join('\n')

test('UI V1 platform cost: six pages keep page header and summary strip', () => {
  for (const page of pages) {
    assert.ok(page.includes('<PageHeader'))
    assert.ok(page.includes('class="summary-strip"'))
  }
  assert.ok(css.includes('.platform-cost-page .summary-strip{border-radius:12px;box-shadow:none}'))
  assert.doesNotMatch(css, /border-radius:16px/)
  assert.doesNotMatch(css, /box-shadow:(?!none)/)
  assert.doesNotMatch(css, /linear-gradient/)
})

test('UI V1 platform cost: wide tables scroll and dialogs fit narrow screens', () => {
  assert.equal((all.match(/<el-table\s/g) || []).length, 10)
  assert.equal((all.match(/class="table-scroll"/g) || []).length, 10)
  assert.ok(css.includes('.table-scroll{max-width:100%;overflow-x:auto}'))
  assert.equal((all.match(/width="min\(560px,calc\(100vw-32px\)\)"/g) || []).length, 3)
  assert.doesNotMatch(all, /width="min\(560px, 94vw\)"/)
})

test('UI V1 platform cost: estimated cost and actual bills stay separately labelled', () => {
  assert.ok(all.includes('AI 估算成本（估算）'))
  assert.ok(all.includes('不是供应商实际账单'))
  assert.ok(all.includes('实际账单合计（实际账单'))
  assert.ok(all.includes('实际账单金额（实际账单）'))
  assert.ok(all.includes('估算与实际账单分开'))
})

test('UI V1 platform cost: unknown raw codes use Chinese fallbacks', async () => {
  const ai = await readFile(new URL('./aiCostControl.js', import.meta.url), 'utf8')
  const finance = await readFile(new URL('./platformFinance.js', import.meta.url), 'utf8')
  const composable = await readFile(new URL('../views/system/platform-cost/usePlatformCost.js', import.meta.url), 'utf8')
  for (const label of ['其他策略', '其他周期', '其他功能']) assert.ok(ai.includes(label))
  for (const label of ['其他类型', '其他状态']) assert.ok(finance.includes(label))
  assert.ok(composable.includes("'其他类别'"))
})

test('1-2F-A manual income ledger, MRR source and AI estimate labels', () => {
  assert.ok(all.includes('人工登记收入台账'))
  assert.ok(all.includes('不可相加、不可互相替代'))
  assert.ok(!all.includes('平台真实收入台账'))
  assert.ok(all.includes('MRR 数据源为人工收入台账（非订阅订单）'))
  assert.ok(all.includes('与订阅付费现金口径不可比'))
  // AI page unchanged in this batch; guard against label regression
  assert.ok(all.includes('估算成本来自调用记录 × 模型价格表（模型估算），与供应商实际账单严格分开；估算不是账单'))
})
