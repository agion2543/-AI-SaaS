import test from 'node:test'
import assert from 'node:assert/strict'
import {
  buildMerchantDailyExportRows,
  buildMerchantIncomeExportRows,
  buildMerchantPromotionExportRows,
  buildMerchantSettlementExportRows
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
  assert.equal(rows.at(-1).净收入, 88.5)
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
  assert.equal(rows[0].净结算, 177)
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
  assert.equal(promotionRows[1].活动实收, '88.50')
})
