// Merchant exports intentionally use field whitelists. Customer identifiers
// (phone, name, customer/member IDs, referrer phone) must never be copied
// from API rows into downloadable files, even when the API value is masked.

const incomeExportRow = (row = {}) => ({
  类型: row.类型 || '',
  项目: row.项目 || '',
  内容: row.内容 ?? '',
  订单号: row.订单号 || '',
  门店: row.门店 || '',
  支付渠道: row.支付渠道 || '',
  实付金额: row.实付金额 ?? '',
  系统记录退款: row.系统记录退款 ?? '',
  系统记录净额: row.系统记录净额 ?? '',
  异常类型: row.异常类型 || '',
  结算状态: row.结算状态 || '',
  订单状态: row.订单状态 || '',
  支付时间: row.支付时间 || ''
})

export const buildMerchantIncomeExportRows = ({ summaryItems = [], details = [] } = {}) => [
  ...summaryItems.map((item) => incomeExportRow({
    类型: '汇总',
    项目: item.label,
    内容: item.value
  })),
  incomeExportRow(),
  ...details.map((row) => incomeExportRow({
    类型: '明细',
    项目: '扫码订单',
    内容: '',
    订单号: row.orderNo,
    门店: row.storeName,
    支付渠道: row.paymentChannel,
    实付金额: row.paidAmount,
    系统记录退款: row.refundAmount,
    系统记录净额: row.netIncome,
    异常类型: row.exceptionType,
    结算状态: row.settlementStatus,
    订单状态: row.orderStatus,
    支付时间: row.paidAt
  }))
]

export const buildMerchantSettlementExportRows = (settlements = [], {
  centsToYuan,
  formatDate,
  formatTime
} = {}) => settlements.map((row) => ({
  结算ID: row.id,
  结算周期: `${formatDate(row.settlement_period_start)} - ${formatDate(row.settlement_period_end)}`,
  订单数: row.order_count || 0,
  订单实付: centsToYuan(row.total_amount_cents),
  系统记录退款: centsToYuan(row.refund_amount_cents),
  对账净额参考: centsToYuan(row.net_amount_cents),
  状态: row.status === 'paid' ? '已付款' : '待付款',
  付款时间: formatTime(row.paid_at),
  备注: row.remark || '-'
}))

export const buildMerchantDailyExportRows = ({ date, items = [], conclusion } = {}) => [
  ...items.map((item) => ({
    日期: date,
    指标: item.label,
    数值: item.value,
    说明: item.hint
  })),
  {
    日期: date,
    指标: '今日结论',
    数值: conclusion?.title || '',
    说明: conclusion?.content || ''
  }
]

const promotionExportRow = (row = {}) => ({
  类型: row.type || '',
  活动名称: row.name || '-',
  活动状态: row.status || '-',
  活动类型: row.activityType || '-',
  优惠力度: row.discount || '-',
  带单数: row.orderCount ?? 0,
  有效支付数: row.paidCount ?? 0,
  优惠金额: row.discountAmount ?? '0.00',
  活动关联已确认金额: row.revenueAmount ?? '0.00',
  带单支付比例: row.conversionRate || '0%',
  让利比例: row.discountRate || '',
  效果判断: row.roiLabel || '',
  运营建议: row.advice || ''
})

export const buildMerchantPromotionExportRows = ({ summary, details = [] } = {}) => [
  promotionExportRow(summary),
  ...details.map((row) => promotionExportRow(row))
]

// Reconciliation export pack (weekly/monthly). Aggregate-only whitelist:
// summary + daily buckets, no order rows and no customer identifiers even
// if the API payload grows extra fields. The disclaimer row is always
// first so the file can never circulate as a tax document or as the
// store's total revenue.
export const MERCHANT_RECONCILIATION_DISCLAIMER = '业务流水，非计税凭证；仅本平台交易，不等于门店全部营收'

const reconciliationExportRow = (row = {}) => ({
  类型: row.类型 || '',
  日期: row.日期 || '',
  订单数: row.订单数 ?? '',
  已确认收款金额: row.已确认收款金额 ?? '',
  折扣金额: row.折扣金额 ?? '',
  赠券金额: row.赠券金额 ?? '',
  成功退款笔数: row.成功退款笔数 ?? '',
  系统记录退款: row.系统记录退款 ?? '',
  净额: row.净额 ?? '',
  说明: row.说明 || ''
})

export const buildMerchantReconciliationExportRows = ({ summary = {}, centsToYuan } = {}) => {
  const yuan = typeof centsToYuan === 'function' ? centsToYuan : (value) => (Number(value || 0) / 100).toFixed(2)
  const periodLabel = summary.period === 'week' ? '周对账' : summary.period === 'month' ? '月对账' : '自定义对账'
  const amounts = (row = {}) => ({
    订单数: row.order_count ?? 0,
    已确认收款金额: yuan(row.paid_amount),
    折扣金额: yuan(row.discount_amount),
    赠券金额: yuan(row.coupon_amount),
    成功退款笔数: row.refund_count ?? 0,
    系统记录退款: yuan(row.refund_amount),
    净额: yuan(row.net_amount)
  })
  return [
    reconciliationExportRow({ 类型: '免责标注', 说明: summary.disclaimer || MERCHANT_RECONCILIATION_DISCLAIMER }),
    reconciliationExportRow({
      类型: '周期',
      日期: `${summary.start_date || ''} 至 ${summary.end_date || ''}`,
      说明: `${periodLabel}；金额单位：元；已确认收款按支付日期归集，系统记录退款按退款日期归集`
    }),
    reconciliationExportRow({
      类型: '口径',
      说明: '折扣为 discount_amount 扣除同单奖励券面额后的金额，赠券单列、不重复计；演示数据（DEMO- 前缀）已排除'
    }),
    reconciliationExportRow({
      类型: '排除演示数据',
      订单数: summary.excluded_demo_order_count ?? 0,
      成功退款笔数: summary.excluded_demo_refund_count ?? 0,
      说明: '排除的演示订单数 / 演示退款笔数，未计入任何金额'
    }),
    reconciliationExportRow({ 类型: '汇总', 日期: `${summary.start_date || ''} 至 ${summary.end_date || ''}`, ...amounts(summary) }),
    ...(Array.isArray(summary.daily) ? summary.daily : []).map((day) => reconciliationExportRow({
      类型: '每日',
      日期: day.date || '',
      ...amounts(day)
    }))
  ]
}
