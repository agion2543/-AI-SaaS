import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { merchantReviewStatusLabel } from './merchantReview.js'

const page = await readFile(new URL('../views/platform/MerchantReviewView.vue', import.meta.url), 'utf8')

test('UI V1 merchant review: page header and summary strip replace hero cards', () => {
  assert.ok(page.includes('<PageHeader'))
  assert.ok(page.includes('class="summary-strip"'))
  assert.ok(page.includes('summary-strip__item--hero'))
  assert.doesNotMatch(page, /MERCHANT REVIEW|summary-grid|summary-card/)
  assert.ok(page.includes('border-radius:12px'))
  assert.ok(page.includes('box-shadow:none'))
  assert.doesNotMatch(page, /border-radius:(?:8|13|15|16|18|24)px/)
  assert.doesNotMatch(page, /box-shadow:(?!none)/)
  assert.doesNotMatch(page, /linear-gradient/)
})

test('UI V1 merchant review: wide table scrolls and dialog fits narrow screens', () => {
  assert.equal(page.match(/class="table-scroll"/g)?.length, 1)
  assert.ok(page.includes('.table-scroll{overflow-x:auto}'))
  assert.ok(page.includes('width="min(520px,calc(100vw - 32px))"'))
})

test('UI V1 merchant review: unknown status uses Chinese fallback', () => {
  assert.equal(merchantReviewStatusLabel('pending'), '待处理')
  assert.equal(merchantReviewStatusLabel('unknown_code'), '其他状态')
  assert.ok(page.includes('merchantReviewStatusLabel(row.status)'))
})
