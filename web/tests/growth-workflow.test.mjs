import test from 'node:test'
import assert from 'node:assert/strict'
import { buildGrowthTaskReview, parseGrowthTaskReview, editGrowthTaskReview } from '../src/utils/growthTaskReview.js'
import { GROWTH_PLANS, growthPlanContent } from '../src/utils/growthPlans.js'
import { normalizeShareOrderContext } from '../src/utils/shareOrderContext.js'
import { homeNextAction } from '../src/utils/homeNextAction.js'
import { makeExperienceDraft } from '../src/utils/experienceDraft.js'
import { formatOrderMoney, formatOrderTime, externalExperienceItems } from '../src/utils/experienceOrderDisplay.js'
import { previousExperiencePeriod, experienceEventCount, experienceCountChange } from '../src/utils/experienceShareReview.js'

test('review fields round-trip without treating missing values as zero', () => {
  const result = buildGrowthTaskReview('已完成活动', { cost: '12.50', revenue: '', orders: '0', newCustomers: '', source: '人工记录' })
  assert.equal(result.error, undefined)
  const parsed = parseGrowthTaskReview(result.text)
  assert.equal(parsed.note, '已完成活动')
  assert.deepEqual(parsed.metrics.map(m => m.value), ['¥12.50', '0', '人工记录'])
  const editable = editGrowthTaskReview(result.text)
  assert.equal(buildGrowthTaskReview(editable.note, editable.fields).text, result.text)
})

test('invalid values and excessive text are rejected', () => {
  assert.ok(buildGrowthTaskReview('', { cost: '-1' }).error)
  assert.ok(buildGrowthTaskReview('', { orders: '1.2' }).error)
  assert.ok(buildGrowthTaskReview('字'.repeat(1001), {}).error)
})

test('legacy and unrecognized notes remain intact', () => {
  const note = '旧记录\n\n商家记录的活动数据\n未知字段：内容'
  assert.deepEqual(parseGrowthTaskReview(note), { note, metrics: [] })
  assert.deepEqual(parseGrowthTaskReview('旧记录'), { note: '旧记录', metrics: [] })
})

test('each plan includes actionable steps and a review prompt', () => {
  assert.equal(new Set(GROWTH_PLANS.map(p => p.key)).size, 3)
  for (const plan of GROWTH_PLANS) {
    const content = growthPlanContent(plan)
    assert.match(content, /执行步骤/)
    assert.match(content, /复盘方式/)
  }
})

test('share context distinguishes external orders from self-selected dishes', () => {
  const items = [{ name: '酸梅汤', quantity: 2 }]
  assert.ok(normalizeShareOrderContext({ source: 'external', items }).error)
  const external = normalizeShareOrderContext({ source: 'external', orderRef: 'A1', items, amountCents: 1200 })
  assert.equal(external.context.amountCents, 1200)
  const self = normalizeShareOrderContext({ source: 'self_selected', orderRef: 'A1', items, amountCents: 1200 })
  assert.equal(self.context.orderRef, null)
  assert.equal(self.context.amountCents, null)
  assert.ok(normalizeShareOrderContext({ source: 'shangqing', orderRef: 'A1', items: [{ name: '汤', quantity: 0 }] }).error)
})

test('home prioritizes confirmed orders before tasks and analysis', () => {
  const state = { alertsConfirmed: true, alertTotal: 2, alertText: '待核对 2', taskStatus: 'ready', openTask: { title: '回访计划' }, metricsReady: true }
  assert.equal(homeNextAction(state).kind, 'orders')
  assert.equal(homeNextAction({ ...state, alertTotal: 0 }).kind, 'tasks')
  assert.equal(homeNextAction({ ...state, alertTotal: 0, taskStatus: 'stale' }).kind, 'assistant')
  assert.equal(homeNextAction({ ...state, alertsConfirmed: false }).kind, 'orders')
  assert.equal(homeNextAction({ ...state, alertTotal: 0, openTask: null, metricsReady: false }).kind, 'orders')
})

test('experience draft uses only supplied facts and accepts neutral feedback', () => {
  assert.equal(makeExperienceDraft([{ name: '酸梅汤' }], ['口味一般'], ' 等待较久 '), '本次体验了酸梅汤。\n我的感受是口味一般。\n等待较久')
  assert.equal(makeExperienceDraft([], [], ''), '')
  assert.ok(makeExperienceDraft([{ name: '菜'.repeat(1100) }]).length <= 1000)
})

test('external order display keeps cents and quantities', () => {
  assert.equal(formatOrderMoney(1925), '¥19.25')
  assert.equal(formatOrderMoney(null), '—')
  assert.equal(formatOrderTime('invalid'), '—')
  assert.deepEqual(externalExperienceItems([{ name: '牛肉面', quantity: 2, unit_price_cents: 1925, amount_cents: 3850 }]), [
    { name: '牛肉面', quantity: 2, unitPriceCents: 1925, amountCents: 3850 },
  ])
})

test('experience review compares equal periods and counts events only', () => {
  assert.deepEqual(previousExperiencePeriod('2026-12-01', '2026-12-07'), { start: '2026-11-24', end: '2026-11-30' })
  assert.equal(previousExperiencePeriod('2026-02-31', '2026-03-02'), null)
  assert.equal(previousExperiencePeriod('2026-12-07', '2026-12-01'), null)
  const rows = [{ event_type: 'platform_clicked', count: 2 }, { event_type: 'platform_clicked', count: 3 }]
  assert.equal(experienceEventCount(rows, 'platform_clicked'), 5)
  assert.equal(experienceCountChange(5, 2), '较前期增加 3 次')
})
