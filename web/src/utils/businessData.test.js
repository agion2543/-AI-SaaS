import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { businessDataBars, businessDataRequest } from './businessData.js'

const page = readFileSync(new URL('../mobile/merchant/MerchantBusinessData.vue', import.meta.url), 'utf8')
const ops = readFileSync(new URL('../mobile/merchant/MerchantOperations.vue', import.meta.url), 'utf8')
const router = readFileSync(new URL('../router/mobile.js', import.meta.url), 'utf8')

test('business data ranges map to overview params', () => {
  const now = new Date(2027, 0, 2)
  assert.deepEqual(businessDataRequest('today', {}, now).params, { period: 'today' })
  assert.deepEqual(businessDataRequest('yesterday', {}, now).params, { period: 'yesterday' })
  assert.deepEqual(businessDataRequest('last7', {}, now).params,
    { period: 'custom', start_date: '2026-12-27', end_date: '2027-01-02' })
  assert.deepEqual(businessDataRequest('last30', {}, now).params,
    { period: 'custom', start_date: '2026-12-04', end_date: '2027-01-02' })
  assert.equal(businessDataRequest('custom', { startDate: '2027-01-02', endDate: '2027-01-01' }, now).error, '开始日期不能晚于结束日期')
  assert.ok(businessDataRequest('custom', {}, now).error)
  assert.ok(businessDataRequest('custom', { startDate: '2025-01-01', endDate: '2027-01-02' }, now).error)
})

test('bars scale to range max with visible zero stub', () => {
  const bars = businessDataBars([{ date: '2027-01-01', trade_cents: 0 }, { date: '2027-01-02', trade_cents: 3500 }])
  assert.equal(bars[0].height, 4)
  assert.equal(bars[1].height, 100)
})

test('entry, route and clickable trend with system-recorded calibre', () => {
  assert.match(ops, /title: '经营数据'.*to: '\/m\/merchant\/business-data'/)
  assert.match(ops, /查经营数据/)
  assert.match(ops, /selectedTrendDate = d\.date/)
  assert.match(router, /path: 'business-data'.*allowBasicFree: true, allowExpiredReadOnly: true/)
  const util = readFileSync(new URL('./businessData.js', import.meta.url), 'utf8')
  for (const label of ['今日', '昨日', '近7天', '近30天', '自定义']) assert.ok(util.includes(label), label)
  for (const label of ['有效订单', '系统确认交易', '客单价', '逐日明细', '商品表现']) assert.ok(page.includes(label), label)
  assert.match(page, /BUSINESS_DATA_RANGES/)
  assert.match(page, /selectedDate = d\.date/)
  assert.match(page, /系统记录，按确认收款时间归集；不代表渠道实际到账、营业额或净利润/)
  assert.doesNotMatch(page, /营业额 ¥|净利润 ¥|渠道到账 ¥/)
})
