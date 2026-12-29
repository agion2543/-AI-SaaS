// Editable starting points. These are planning prompts, not forecasts.
export const GROWTH_PLANS = [
  {
    key: 'acquisition', label: '新客拉新', title: '制定新客拉新计划',
    sections: [
      ['目标', '希望接触的客群与活动目标'],
      ['执行步骤', '选择一个推广渠道；核算优惠和预算；确认活动时间与负责人'],
      ['复盘方式', '记录渠道入口、实际投入、可识别来源的新客和关联订单；无来源数据时留空'],
    ],
  },
  {
    key: 'retention', label: '老客回访', title: '规划老客回访',
    sections: [
      ['目标', '根据已有记录确定回访对象，核对联系授权'],
      ['执行步骤', '选择允许使用的联系渠道；编辑回访内容；由商家确认后人工执行'],
      ['复盘方式', '记录实际触达、回复和可关联的复购订单；缺少记录时说明原因'],
    ],
  },
  {
    key: 'products', label: '菜品优化', title: '优化菜品组合',
    sections: [
      ['依据', '核对近期菜品销量、价格与顾客反馈；有成本数据时再核算毛利'],
      ['执行步骤', '选择一个组合进行小范围调整；确认价格、库存和试行时间'],
      ['复盘方式', '比较相同时间范围的销量、订单金额和反馈，记录同期其他变化'],
    ],
  },
]

export function growthPlanContent(plan) {
  return plan.sections.map(([label, prompt]) => label + '：' + prompt).join('\n\n')
}
