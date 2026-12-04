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
