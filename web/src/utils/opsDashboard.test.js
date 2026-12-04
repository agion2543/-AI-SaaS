import test from 'node:test'
import assert from 'node:assert/strict'
import {
  opsDeviationPercent,
  opsDeviationText,
  opsDeviationType,
  opsProductStatusLabel,
  opsProductStatusType,
  opsSuggestionStatusLabel,
  opsNextSuggestionActions,
  opsDormantTierLabel,
  opsDormantTierName,
  opsDormantDraft,
  opsCustomerSegmentLabel,
  opsCustomerSegmentType,
  opsSourceLabel,
  opsVisibleText,
  opsTodayDate,
  opsPeriodComparisonText,
  opsPeriodComparisonTone,
  opsCouponRedemptionText,
  opsWakeStatusLabel,
  opsAnomalySeverityType,
  opsExplanationLabel,
  opsHealthTop3,
} from './opsDashboard.js'

test('deviation percent: null without a target, rounded otherwise', () => {
  assert.equal(opsDeviationPercent(50, 0), null)
  assert.equal(opsDeviationPercent(50, null), null)
  assert.equal(opsDeviationPercent(50000, 100000), 50)
  assert.equal(opsDeviationPercent(100000, 100000), 100)
  assert.equal(opsDeviationPercent(120000, 100000), 120)
  assert.equal(opsDeviationPercent(1, 3), 33)
})

test('deviation text and type follow the rate', () => {
  assert.equal(opsDeviationText(50000, 100000), '完成率 50%')
  assert.equal(opsDeviationText(50000, 0), '未设目标')
  assert.equal(opsDeviationType(120000, 100000), 'success')
  assert.equal(opsDeviationType(80000, 100000), 'warning')
  assert.equal(opsDeviationType(30000, 100000), 'danger')
  assert.equal(opsDeviationType(30000, 0), 'info')
})

test('period comparison never invents a percent from a zero base', () => {
  assert.equal(opsPeriodComparisonText({ current: 120, previous: 100, delta: 20, change_percent: 20, comparison_state: 'comparable' }), '较上一周期增长 20.0%')
  assert.equal(opsPeriodComparisonText({ current: 80, previous: 100, delta: -20, change_percent: -20, comparison_state: 'comparable' }), '较上一周期下降 20.0%')
  assert.equal(opsPeriodComparisonText({ current: 100, previous: 100, delta: 0, change_percent: 0, comparison_state: 'comparable' }), '与上一周期持平')
  assert.equal(opsPeriodComparisonText({ current: 100, previous: 0, delta: 100, change_percent: null, comparison_state: 'new' }), '新增')
  assert.equal(opsPeriodComparisonText({ current: 0, previous: 0, delta: 0, change_percent: null, comparison_state: 'no_data' }), '暂无可比数据')
  assert.equal(opsPeriodComparisonTone({ delta: 1 }), 'positive')
  assert.equal(opsPeriodComparisonTone({ delta: 1 }, { lowerIsBetter: true }), 'negative')
})

test('product status labels and tag types', () => {
  assert.equal(opsProductStatusLabel('bestseller'), '畅销')
  assert.equal(opsProductStatusLabel('slow'), '滞销')
  assert.equal(opsProductStatusLabel('unsold'), '未动销')
  assert.equal(opsProductStatusLabel('normal'), '正常')
  assert.equal(opsProductStatusType('bestseller'), 'success')
  assert.equal(opsProductStatusType('unsold'), 'danger')
  assert.equal(opsProductStatusLabel('nope'), '未知')
})

test('suggestion status labels and legal next actions', () => {
  assert.equal(opsSuggestionStatusLabel('pending'), '待处理')
  assert.equal(opsSuggestionStatusLabel('executed'), '已执行')
  assert.deepEqual(opsNextSuggestionActions('pending'), [
    { status: 'adopted', label: '采纳' },
    { status: 'ignored', label: '忽略' },
  ])
  assert.deepEqual(opsNextSuggestionActions('adopted'), [{ status: 'executed', label: '标记已执行' }])
  assert.deepEqual(opsNextSuggestionActions('executed'), [])
  assert.deepEqual(opsNextSuggestionActions('ignored'), [])
})

test('dormant tier labels and today date shape', () => {
  assert.equal(opsDormantTierLabel('light'), '轻度沉睡')
  assert.equal(opsDormantTierLabel('deep'), '深度沉睡')
  assert.match(opsTodayDate(), /^\d{4}-\d{2}-\d{2}$/)
})

test('dormant tier names carry the backend day ranges', () => {
  assert.equal(opsDormantTierName('light'), '轻度沉睡（31–60 天未到店）')
  assert.equal(opsDormantTierName('medium'), '中度沉睡（61–90 天未到店）')
  assert.equal(opsDormantTierName('deep'), '深度沉睡（91 天以上未到店）')
  assert.equal(opsDormantTierName(''), '')
  assert.equal(opsDormantTierName('nope'), '')
})

test('dormant drafts are the ops-dashboard templates, benefit left blank', () => {
  assert.equal(opsDormantDraft('light'), '好久不见！最近店里上了新品，凭这条消息到店可享，欢迎回来尝尝。')
  assert.equal(opsDormantDraft('medium'), '好久没见你啦，最近店里换了新菜单，凭这条消息到店可享，等你回来。')
  assert.equal(opsDormantDraft('deep'), '很久没见了，不知道你最近怎么样。店里最近，凭这条消息到店可享，有空回来坐坐。')
  assert.equal(opsDormantDraft(''), '')
  // The benefit slot stays empty: no concrete offer is invented here.
  assert.ok(!opsDormantDraft('light').includes('折'))
  assert.ok(!opsDormantDraft('medium').includes('券'))
  assert.ok(!opsDormantDraft('deep').includes('券'))
})

test('suggestion source and stored text use merchant language', () => {
  assert.equal(opsSourceLabel('system'), '系统根据经营数据生成')
  assert.equal(opsSourceLabel('daily_summary'), '每日经营总结')
  assert.equal(opsSourceLabel(''), '系统记录')
  assert.equal(
    opsVisibleText('依据：系统记录的 order_items 明细；复盘快照已生成'),
    '依据：系统记录的 订单商品明细；活动复盘记录已生成'
  )
})

test('customer ops loop labels do not invent coupon or wake results', () => {
  assert.equal(opsCouponRedemptionText({ issued: 0, redemption_rate: null }), '暂无发放记录')
  assert.equal(opsCouponRedemptionText({ issued: 4, redemption_rate: 25 }), '核销率 25.0%')
  assert.equal(opsWakeStatusLabel('adopted'), '商家已确认')
  assert.equal(opsWakeStatusLabel('executed'), '商家已自行联系')
  assert.equal(opsSourceLabel('customer_wake_light'), '沉睡顾客唤醒记录')
})

test('customer segment: dormant wins, otherwise new vs regular by order count', () => {
  assert.equal(opsCustomerSegmentLabel({ dormant_tier: 'light', order_count: 5 }), '轻度沉睡（31–60 天未到店）')
  assert.equal(opsCustomerSegmentLabel({ dormant_tier: 'deep', order_count: 1 }), '深度沉睡（91 天以上未到店）')
  assert.equal(opsCustomerSegmentLabel({ dormant_tier: '', order_count: 1 }), '新客')
  assert.equal(opsCustomerSegmentLabel({ dormant_tier: '', order_count: 2 }), '常客')
  assert.equal(opsCustomerSegmentLabel({ dormant_tier: '', order_count: 9 }), '常客')
  assert.equal(opsCustomerSegmentType({ dormant_tier: 'deep', order_count: 1 }), 'danger')
  assert.equal(opsCustomerSegmentType({ dormant_tier: '', order_count: 2 }), 'success')
  assert.equal(opsCustomerSegmentType({ dormant_tier: '', order_count: 1 }), '')
})

test('anomaly severity and explanation labels keep rule/template/model distinct', () => {
  assert.equal(opsAnomalySeverityType('high'), 'danger')
  assert.equal(opsAnomalySeverityType('medium'), 'warning')
  assert.equal(opsAnomalySeverityType('none'), 'success')
  assert.equal(opsExplanationLabel({ generated_by: 'template', fallback: true }), '模板兜底')
  assert.equal(opsExplanationLabel({ generated_by: 'ai', fallback: true }), '模板兜底')
  assert.equal(opsExplanationLabel({ generated_by: 'ai', fallback: false }), '模型解释')
  assert.equal(opsExplanationLabel(null), '模板兜底')
})

const healthAnomaly = (key, severity) => ({
  key,
  title: `问题-${key}`,
  severity,
  severity_name: severity === 'high' ? '需尽快处理' : severity === 'medium' ? '建议关注' : '轻微',
  evidence: `证据-${key}`,
  next_action: `动作-${key}`,
  source: '系统记录',
  analysis_source: '规则统计',
})
const healthPeriod = (overrides = {}) => ({
  source: '系统记录',
  periods: [{
    key: 'last_30_days', label: '近30日', days: 30,
    current_start_date: '2026-11-06', current_end_date: '2026-12-05',
    previous_start_date: '2026-10-07', previous_end_date: '2026-11-05',
    net_amount_cents: { current: 80000, previous: 100000, delta: -20000, change_percent: -20, comparison_state: 'comparable' },
    order_count: { current: 80, previous: 100, delta: -20, change_percent: -20, comparison_state: 'comparable' },
    new_customers: { current: 9, previous: 10, delta: -1, change_percent: -10, comparison_state: 'comparable' },
    ...overrides,
  }],
})

test('health top3: severity first, capped at three, none excluded, total kept', () => {
  const result = opsHealthTop3({
    anomalyReview: {
      as_of_date: '2026-12-05', window_days: 30,
      anomalies: [
        healthAnomaly('slow', 'low'),
        healthAnomaly('backlog', 'high'),
        healthAnomaly('refund', 'medium'),
        healthAnomaly('dormant', 'none'),
      ],
    },
    periodComparisons: healthPeriod(),
  })
  assert.equal(result.state, 'problems')
  assert.equal(result.items.length, 3)
  // high anomaly, then medium anomaly, then the -20% net decline.
  assert.deepEqual(result.items.map((item) => item.key), [
    'anomaly-backlog', 'anomaly-refund', 'period-net-amount-down',
  ])
  assert.ok(result.total > 3)
  assert.match(result.conclusion, /先处理前 3 项/)
  for (const item of result.items) {
    assert.ok(item.evidence && item.action && item.scope)
  }
  assert.match(result.items[0].scope, /本店近30天，截至 2026-12-05 · 系统记录 · 规则统计/)
  assert.match(result.items[2].scope, /本店历史对比 · 2026-11-06 至 2026-12-05 对比 2026-10-07 至 2026-11-05/)
  assert.match(result.items[2].evidence, /近30日净额 .*前30日 .*下降 20\.0%/)
})

test('health top3: own history only, scope note states the口径', () => {
  const result = opsHealthTop3({ anomalyReview: { anomalies: [] }, periodComparisons: healthPeriod() })
  assert.match(result.scopeNote, /只和本店历史对比/)
  assert.match(result.scopeNote, /净额=交易额-退款/)
  assert.match(result.scopeNote, /未接入或未登记的数据不在内/)
  assert.ok(!JSON.stringify(result).includes('商圈'))
  assert.ok(!JSON.stringify(result).includes('均值'))
})

test('health top3: small declines and zero-base periods are not problems', () => {
  const result = opsHealthTop3({
    anomalyReview: { as_of_date: '2026-12-05', window_days: 30, anomalies: [healthAnomaly('x', 'none')] },
    periodComparisons: healthPeriod({
      net_amount_cents: { current: 95000, previous: 100000, delta: -5000, change_percent: -5, comparison_state: 'comparable' },
      order_count: { current: 10, previous: 0, delta: 10, change_percent: null, comparison_state: 'new' },
      new_customers: { current: 0, previous: 0, delta: 0, change_percent: null, comparison_state: 'no_data' },
    }),
  })
  assert.equal(result.items.length, 0)
  assert.equal(result.state, 'clear')
})

test('health top3: empty store is insufficient data, never healthy', () => {
  const zero = { current: 0, previous: 0, delta: 0, change_percent: null, comparison_state: 'no_data' }
  const result = opsHealthTop3({
    anomalyReview: { as_of_date: '2026-12-05', window_days: 30, anomalies: [healthAnomaly('x', 'none')] },
    periodComparisons: healthPeriod({ net_amount_cents: zero, order_count: zero, new_customers: zero }),
  })
  assert.equal(result.state, 'insufficient')
  assert.match(result.conclusion, /数据还不够，暂不能下结论/)
})

test('health top3: partial and unavailable payloads stay honest', () => {
  assert.equal(opsHealthTop3({}).state, 'unavailable')
  assert.equal(opsHealthTop3().state, 'unavailable')
  const partial = opsHealthTop3({ anomalyReview: { anomalies: [healthAnomaly('x', 'none')] } })
  assert.equal(partial.state, 'partial')
  assert.match(partial.conclusion, /另一部分数据未加载/)
  // A real problem from the loaded half still shows under partial data.
  const partialProblem = opsHealthTop3({ periodComparisons: healthPeriod() })
  assert.equal(partialProblem.state, 'problems')
  assert.ok(partialProblem.items.length >= 1)
})

test('health top3: fewer than three real problems are not padded', () => {
  const result = opsHealthTop3({
    anomalyReview: { anomalies: [healthAnomaly('only', 'low')] },
    periodComparisons: healthPeriod({
      net_amount_cents: { current: 100000, previous: 100000, delta: 0, change_percent: 0, comparison_state: 'comparable' },
      order_count: { current: 100, previous: 100, delta: 0, change_percent: 0, comparison_state: 'comparable' },
      new_customers: { current: 10, previous: 10, delta: 0, change_percent: 0, comparison_state: 'comparable' },
    }),
  })
  assert.equal(result.items.length, 1)
  assert.equal(result.total, 1)
  assert.equal(result.conclusion, '发现 1 项需关注。')
})
