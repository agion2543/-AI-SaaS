import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import {
  groupBuyActionLabel,
  groupBuyActorTypeLabel,
  groupBuyChannelLabel,
  groupBuyPartyStatusLabel,
  groupBuyReviewMethodLabel,
  groupBuyReviewStatusLabel
} from './groupBuyReview.js'

test('group buy review labels are Chinese with unknown-code fallbacks', () => {
  assert.equal(groupBuyChannelLabel('douyin'), '抖音')
  assert.equal(groupBuyChannelLabel('meituan'), '美团 / 大众点评')
  assert.equal(groupBuyChannelLabel('kuaishou'), '其他平台')
  assert.equal(groupBuyReviewStatusLabel('pending'), '待人工复核')
  assert.equal(groupBuyReviewStatusLabel('weird'), '其他状态')
  assert.equal(groupBuyReviewMethodLabel('auto'), '系统自动')
  assert.equal(groupBuyReviewMethodLabel(''), '旧记录')
  assert.equal(groupBuyPartyStatusLabel('active'), '已启用')
  assert.equal(groupBuyPartyStatusLabel('suspended'), '已暂停')
  assert.equal(groupBuyPartyStatusLabel('mystery'), '其他状态')
  assert.equal(groupBuyPartyStatusLabel(''), '—')
  assert.equal(groupBuyActionLabel('system_pending'), '转人工复核')
  assert.equal(groupBuyActionLabel('unknown_action'), '其他操作')
  assert.equal(groupBuyActorTypeLabel('system'), '系统规则')
  assert.equal(groupBuyActorTypeLabel('robot'), '其他操作者')
})

test('group buy review page uses UI V1 shell without changing review actions', async () => {
  const page = await readFile(new URL('../views/platform/GroupBuyLinksView.vue', import.meta.url), 'utf8')
  assert.ok(page.includes('<PageHeader'))
  assert.ok(page.includes('class="summary-strip"'))
  assert.ok(page.includes('class="table-scroll"'))
  assert.doesNotMatch(page, /PLATFORM OPERATIONS|summary-grid|box-shadow:0 5px/)
  assert.ok(page.includes("reviewAdminGroupBuyLink(detail.value.id"))
  assert.ok(page.includes('点击量不代表订单、核销或收入'))
})
