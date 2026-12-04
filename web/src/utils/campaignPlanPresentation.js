// AI 运营方案的紧凑呈现：首屏只给标题、人群/时机、优惠、3 步动作。
// 长解释、复盘指标与来源标注由页面默认折叠，避免方案读起来像小说。

const AUDIENCE_BY_KEY = {
  opening: '到店顾客 · 新品上架时',
  off_peak: '淡时到店顾客 · 订单少的时段',
  dormant_wake: '31天未到店的老顾客',
  add_on_combo: '已点单顾客 · 加一道菜时',
}

const STEPS_BY_KEY = {
  opening: ['选1件主推商品', '确认优惠并发布', '看用券订单'],
  off_peak: ['定好淡时时段', '确认优惠并发布', '按时段看订单'],
  dormant_wake: ['确认优惠并发布', '自己联系老顾客', '看回店订单'],
  add_on_combo: ['选好加菜组合', '确认优惠并发布', '看组合销量'],
}

export function campaignPlanAudience(plan) {
  return AUDIENCE_BY_KEY[plan?.selected_playbook?.key] || plan?.selected_playbook?.suitable || ''
}

export function campaignPlanSteps(plan) {
  return STEPS_BY_KEY[plan?.selected_playbook?.key] || ['确认优惠', '发布活动', '看活动订单']
}

export function campaignPlanMetrics(plan) {
  const facts = plan?.facts || {}
  return [
    { label: '近30天订单', value: `${facts.order_count || 0} 单` },
    { label: '复购顾客', value: `${facts.repeat_customers || 0} 人` },
    { label: '沉睡顾客', value: `${facts.dormant_customers || 0} 人` },
    { label: '滞销商品', value: `${facts.slow_product_count || 0} 件` },
  ]
}
