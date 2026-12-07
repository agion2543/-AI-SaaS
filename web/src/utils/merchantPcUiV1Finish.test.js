import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const pages = [
  'MerchantPromotionsView', 'MerchantPromotionCalculatorView', 'MerchantCouponsView',
  'MerchantGroupBuyView', 'MerchantFinanceView', 'MerchantStoresView',
  'MerchantPaymentSettingsView', 'MerchantProfileView', 'MerchantSubscriptionView',
  'MerchantAnnouncementsView', 'MerchantTicketsView', 'MerchantNotificationsView'
]
const sharePages = ['ShareOverviewView', 'ShareSettingsView', 'ShareReviewView']

test('UI V1 merchant PC finish: remaining pages use PageHeader without hero', async () => {
  for (const name of pages) {
    const page = await readFile(new URL(`../views/merchants/${name}.vue`, import.meta.url), 'utf8')
    assert.ok(page.includes('<PageHeader'), name)
    assert.doesNotMatch(page, /PageHero|MARKETING CENTER|COUPON WALLET|SAAS SUBSCRIPTION|PAYMENT SETTINGS/, name)
  }
  for (const name of sharePages) {
    const page = await readFile(new URL(`../views/merchants/share/${name}.vue`, import.meta.url), 'utf8')
    assert.doesNotMatch(page, /PageHero/, name)
  }
})

test('UI V1 merchant PC finish: metric pages converge to summary strip', async () => {
  for (const name of pages.slice(0, 9)) {
    const page = await readFile(new URL(`../views/merchants/${name}.vue`, import.meta.url), 'utf8')
    assert.ok(page.includes('summary-strip'), name)
    assert.doesNotMatch(page, /MetricCard/, name)
  }
})
