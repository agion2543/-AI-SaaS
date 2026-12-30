import test from 'node:test'
import assert from 'node:assert/strict'
import { buildGrowthTaskReview, parseGrowthTaskReview, editGrowthTaskReview } from '../src/utils/growthTaskReview.js'
import { GROWTH_PLANS, growthPlanContent } from '../src/utils/growthPlans.js'
import { normalizeShareOrderContext } from '../src/utils/shareOrderContext.js'
import { homeNextAction } from '../src/utils/homeNextAction.js'
import { makeExperienceDraft } from '../src/utils/experienceDraft.js'
import { formatOrderMoney, formatOrderTime, externalExperienceItems } from '../src/utils/experienceOrderDisplay.js'
import { previousExperiencePeriod, experienceEventCount, experienceCountChange } from '../src/utils/experienceShareReview.js'
import { extractPlatformUrl } from '../src/utils/experiencePlatformUrl.js'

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
  const draft = makeExperienceDraft([{ name: '酸梅汤' }], ['口味一般'], ' 等待较久 ')
  assert.ok(draft.includes('酸梅汤'))
  assert.ok(draft.includes('味道中规中矩'))
  assert.ok(draft.endsWith('等待较久'))
  assert.ok(!draft.includes('本次体验了') && !draft.includes('我的感受是'))
  assert.equal(makeExperienceDraft([], [], ''), '')
  assert.ok(makeExperienceDraft([{ name: '菜'.repeat(1100) }]).length <= 1000)
})

test('experience draft rotates colloquial templates without inducement words', () => {
  const drafts = new Set()
  for (const name of ['拿铁', '牛肉面', '酸梅汤', '小笼包', '炒饭', '沙拉']) {
    const draft = makeExperienceDraft([{ name }], ['口味满意', '服务友好'])
    assert.ok(draft.includes(name))
    assert.ok(draft.includes('味道挺合我口味'))
    assert.ok(draft.includes('服务态度不错'))
    for (const banned of ['五星', '好评', '关注', '发布', '推荐大家', '必吃']) {
      assert.ok(!draft.includes(banned), banned)
    }
    drafts.add(draft.replace(name, 'X'))
  }
  assert.ok(drafts.size > 1)
})

test('platform url extraction handles share text, bare url and no url', () => {
  assert.equal(
    extractPlatformUrl('复制打开抖音 https://v.douyin.com/l8Gkbd2422w/ 0@: 看看这家店'),
    'https://v.douyin.com/l8Gkbd2422w/')
  assert.equal(extractPlatformUrl('https://v.douyin.com/abc/0@:'), 'https://v.douyin.com/abc/')
  assert.equal(extractPlatformUrl('http://dpurl.cn/IOJgDKCz'), 'http://dpurl.cn/IOJgDKCz')
  assert.equal(extractPlatformUrl('  https://www.meituan.com/shop/1。'), 'https://www.meituan.com/shop/1')
  assert.equal(extractPlatformUrl('这家店不错，快来看看'), '')
  assert.equal(extractPlatformUrl(''), '')
  assert.equal(extractPlatformUrl('javascript:alert(1)'), '')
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
