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
  退款金额: row.退款金额 ?? '',
  净收入: row.净收入 ?? '',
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
    退款金额: row.refundAmount,
    净收入: row.netIncome,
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
  退款金额: centsToYuan(row.refund_amount_cents),
  净结算: centsToYuan(row.net_amount_cents),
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
  活动实收: row.revenueAmount ?? '0.00',
  转化率: row.conversionRate || '0%',
  让利比例: row.discountRate || '',
  ROI判断: row.roiLabel || '',
  运营建议: row.advice || ''
})

export const buildMerchantPromotionExportRows = ({ summary, details = [] } = {}) => [
  promotionExportRow(summary),
  ...details.map((row) => promotionExportRow(row))
]
