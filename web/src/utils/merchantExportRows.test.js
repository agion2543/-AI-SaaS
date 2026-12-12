import test from 'node:test'
import assert from 'node:assert/strict'
import {
  buildMerchantDailyExportRows,
  buildMerchantIncomeExportRows,
  buildMerchantPromotionExportRows,
  buildMerchantReconciliationExportRows,
  buildMerchantSettlementExportRows,
  MERCHANT_RECONCILIATION_DISCLAIMER
} from './merchantExportRows.js'

const forbiddenKeys = [
  '顾客手机号',
  '手机号',
  '顾客姓名',
  '姓名',
  '顾客ID',
  '会员ID',
  '分享人手机号',
  'customer_phone',
  'customer_name',
  'customer_id',
  'member_id',
  'referrer_phone'
]
const forbiddenValues = ['138****8000', '13800138000', '测试顾客', 'customer-42', 'member-42', '139****9000']

const assertNoCustomerIdentifiers = (rows) => {
  for (const row of rows) {
    for (const key of forbiddenKeys) assert.equal(Object.hasOwn(row, key), false, `unexpected export key: ${key}`)
  }
  const serialized = JSON.stringify(rows)
  for (const value of forbiddenValues) assert.equal(serialized.includes(value), false, `unexpected export value: ${value}`)
}

test('merchant income export keeps finance fields without customer identifiers', () => {
  const rows = buildMerchantIncomeExportRows({
    summaryItems: [{ label: '已确认收款金额', value: 88.5 }],
    details: [{
      orderNo: 'ORDER-1',
      storeName: '测试门店',
      customer_phone: '138****8000',
      customer_name: '测试顾客',
      customer_id: 'customer-42',
      member_id: 'member-42',
      referrer_phone: '139****9000',
      paymentChannel: '商家收款码',
      paidAmount: 88.5,
      refundAmount: 0,
      netIncome: 88.5,
      exceptionType: '',
      settlementStatus: '待结算',
      orderStatus: '已完成',
      paidAt: '2026-12-03 12:00'
    }]
  })

  assertNoCustomerIdentifiers(rows)
  assert.equal(rows.at(-1).订单号, 'ORDER-1')
  assert.equal(rows.at(-1).实付金额, 88.5)
  assert.equal(rows.at(-1).系统记录净额, 88.5)
})

test('merchant settlement export contains settlement totals only', () => {
  const rows = buildMerchantSettlementExportRows([{
    id: 7,
    settlement_period_start: '2026-12-01',
    settlement_period_end: '2026-12-03',
    order_count: 2,
    total_amount_cents: 17700,
    refund_amount_cents: 0,
    net_amount_cents: 17700,
    status: 'pending',
    paid_at: null,
    remark: '待核对',
    customer_phone: '13800138000',
    customer_name: '测试顾客'
  }], {
    centsToYuan: (value) => value / 100,
    formatDate: (value) => value,
    formatTime: () => '-'
  })

  assertNoCustomerIdentifiers(rows)
  assert.equal(rows[0].订单实付, 177)
  assert.equal(rows[0].对账净额参考, 177)
})

test('merchant daily and promotion exports stay aggregate-only', () => {
  const dailyRows = buildMerchantDailyExportRows({
    date: '2026-12-03',
    items: [{ label: '今日订单', value: '2 单', hint: '汇总指标', customer_phone: '138****8000' }],
    conclusion: { title: '经营平稳', content: '继续观察' }
  })
  const promotionRows = buildMerchantPromotionExportRows({
    summary: {
      type: '汇总',
      name: '全部活动',
      orderCount: 2,
      paidCount: 1,
      discountAmount: '10.00',
      revenueAmount: '88.50',
      conversionRate: '50%',
      discountRate: '10%',
      advice: '汇总建议',
      customer_id: 'customer-42'
    },
    details: [{
      type: '活动明细',
      name: '满减活动',
      status: '已发布',
      activityType: '满减',
      discount: '满 100 减 10',
      orderCount: 2,
      paidCount: 1,
      discountAmount: '10.00',
      revenueAmount: '88.50',
      conversionRate: '50%',
      discountRate: '10%',
      roiLabel: '表现较好',
      advice: '继续观察',
      referrer_phone: '139****9000'
    }]
  })

  assertNoCustomerIdentifiers(dailyRows)
  assertNoCustomerIdentifiers(promotionRows)
  assert.equal(dailyRows[0].数值, '2 单')
  assert.equal(promotionRows[1].活动关联已确认金额, '88.50')
})

test('merchant reconciliation export pack carries disclaimer, summary and daily rows without customer identifiers', () => {
  const rows = buildMerchantReconciliationExportRows({
    centsToYuan: (value) => (Number(value || 0) / 100).toFixed(2),
    summary: {
      period: 'week',
      start_date: '2026-11-30',
      end_date: '2026-12-06',
      order_count: 2,
      paid_amount: 15000,
      discount_amount: 600,
      coupon_amount: 400,
      refund_count: 1,
      refund_amount: 2000,
      net_amount: 13000,
      excluded_demo_order_count: 1,
      excluded_demo_refund_count: 1,
      disclaimer: MERCHANT_RECONCILIATION_DISCLAIMER,
      customer_phone: '13800138000',
      customer_name: '测试顾客',
      daily: [
        { date: '2026-11-30', order_count: 1, paid_amount: 5000, discount_amount: 0, coupon_amount: 0, refund_count: 0, refund_amount: 0, net_amount: 5000, customer_phone: '138****8000' },
        { date: '2026-12-02', order_count: 1, paid_amount: 10000, discount_amount: 600, coupon_amount: 400, refund_count: 1, refund_amount: 2000, net_amount: 8000 }
      ]
    }
  })

  assertNoCustomerIdentifiers(rows)
  assert.equal(rows[0].类型, '免责标注')
  assert.equal(rows[0].说明, '业务流水，非计税凭证；仅本平台交易，不等于门店全部营收')
  const summaryRow = rows.find((row) => row.类型 === '汇总')
  assert.equal(summaryRow.已确认收款金额, '150.00')
  assert.equal(summaryRow.折扣金额, '6.00')
  assert.equal(summaryRow.赠券金额, '4.00')
  assert.equal(summaryRow.系统记录退款, '20.00')
  assert.equal(summaryRow.净额, '130.00')
  const dailyRows = rows.filter((row) => row.类型 === '每日')
  assert.equal(dailyRows.length, 2)
  assert.equal(dailyRows[1].日期, '2026-12-02')
  assert.equal(dailyRows[1].净额, '80.00')
  const demoRow = rows.find((row) => row.类型 === '排除演示数据')
  assert.equal(demoRow.订单数, 1)
  assert.equal(demoRow.成功退款笔数, 1)
})
