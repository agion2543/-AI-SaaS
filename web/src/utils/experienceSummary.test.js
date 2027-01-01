import test from 'node:test'
import assert from 'node:assert/strict'
import { normalizeExperienceSummary, experienceYesterdayLine, experienceTodayLine, experiencePendingItems } from './experienceSummary.js'

const data = { enabled: true, yesterday: { entry_viewed: 12, draft_prepared: 5, platform_clicked: 3, coupon_claimed: 2, coupon_redeemed: 1 }, today: { entry_viewed: 4 }, pending_feedback: 2, pending_coupons: 3 }

test('jumps labelled as clicks, never published', () => {
  const s = normalizeExperienceSummary(data)
  assert.ok(experienceYesterdayLine(s).includes('平台跳转 3（点击记录，不代表已发布）'))
  assert.ok(experienceTodayLine(s).includes('今日扫码 4'))
})

test('pending items link to handling pages', () => {
  const items = experiencePendingItems(normalizeExperienceSummary(data))
  assert.deepEqual(items.map(i => i.to), ['/m/merchant/experience-share?tab=feedback', '/m/merchant/experience-share?tab=stats'])
})

test('disabled or missing summary stays empty', () => {
  assert.deepEqual(experiencePendingItems(normalizeExperienceSummary({ enabled: false, pending_feedback: 9 })), [])
  assert.equal(normalizeExperienceSummary(null), null)
})
