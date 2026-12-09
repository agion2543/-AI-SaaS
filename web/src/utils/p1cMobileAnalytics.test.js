import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { normalizeMerchantFinanceMonthly } from './merchantAggregation.js'

const home = readFileSync(new URL('../mobile/merchant/MerchantHome.vue', import.meta.url), 'utf8')
const finance = readFileSync(new URL('../mobile/merchant/MerchantFinance.vue', import.meta.url), 'utf8')

test('mobile home overview uses backend overview口径, double-column core cards', () => {
  assert.ok(home.includes('fetchMerchantOverview(params)'))
  for (const label of ['经营概览','订单金额','有效订单数','系统记录退款','系统记录净额','overview-grid','grid-template-columns:repeat(2']) assert.ok(home.includes(label), label)
  assert.ok(home.includes('今日系统确认交易'))
  assert.ok(!home.includes('今日交易额'))
  assert.ok(home.includes('渠道验证未接入'))
})

test('P1-C mobile finance evidence grading, channel null not zero', () => {
  for (const label of ['系统确认交易 L1', '商家确认 L2', '来源未核实 L0', '渠道验证 L3', '系统记录退款 R1', '系统记录净额', '未接入']) {
    assert.ok(finance.includes(label), label)
  }
  const m = normalizeMerchantFinanceMonthly({ paid_amount: 100, channel_verified_amount: null, channel_refund_amount: null, net_amount: -50 })
  assert.equal(m.channel_verified_amount, null)
  assert.equal(m.channel_refund_amount, null)
  assert.equal(m.net_amount, -50)
})
