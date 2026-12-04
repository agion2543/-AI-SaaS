import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { campaignPlanAudience, campaignPlanMetrics, campaignPlanSteps } from './campaignPlanPresentation.js'

const plan = {
  selected_playbook: { key: 'dormant_wake', suitable: '已有老顾客积累' },
  facts: { order_count: 42, repeat_customers: 9, dormant_customers: 17, slow_product_count: 3 },
}

test('campaign plan first screen stays compact', () => {
  assert.equal(campaignPlanAudience(plan), '31天未到店的老顾客')
  assert.deepEqual(campaignPlanSteps(plan), ['确认优惠并发布', '自己联系老顾客', '看回店订单'])
  assert.deepEqual(campaignPlanMetrics(plan).map((item) => item.value), ['42 单', '9 人', '17 人', '3 件'])
})

test('PC and mobile fold long campaign detail by default', async () => {
  const mobile = await readFile(new URL('../mobile/merchant/MerchantAI.vue', import.meta.url), 'utf8')
  const pc = await readFile(new URL('../views/merchants/MerchantOpsDashboardView.vue', import.meta.url), 'utf8')
  for (const source of [mobile, pc]) {
    assert.ok(source.includes('campaignPlanSteps'))
    assert.ok(source.includes('campaignPlanMetrics'))
    assert.ok(source.includes('<details'))
    assert.ok(source.includes('方法模板，非真实商家案例'))
  }
  assert.ok(mobile.includes('复制海报文案'))
  assert.ok(pc.includes('填入活动表单'))
})
