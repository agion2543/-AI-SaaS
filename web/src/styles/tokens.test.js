import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync, readdirSync } from 'node:fs'

const tokens = readFileSync(new URL('./tokens.css', import.meta.url), 'utf8')
const mobileCss = readFileSync(new URL('./mobile.css', import.meta.url), 'utf8')
const main = readFileSync(new URL('../../mobile-main.js', import.meta.url), 'utf8')

test('tokens define core palette and vant alignment', () => {
  for (const name of ['--sq-primary', '--sq-navy', '--sq-hero-gradient', '--sq-text', '--sq-border', '--sq-page-bg', '--sq-success', '--sq-warning', '--sq-danger', '--sq-radius-card', '--sq-touch-min']) {
    assert.ok(tokens.includes(name + ':'), name)
  }
  assert.ok(tokens.includes('--van-primary-color: var(--sq-primary)'))
  assert.ok(tokens.includes('--van-button-default-height: var(--sq-button-height)'))
})

test('tokens loaded before mobile.css and referenced by globals', () => {
  assert.ok(main.indexOf('tokens.css') < main.indexOf('mobile.css'))
  assert.ok((mobileCss.match(/var\(--sq-/g) || []).length >= 15)
})

test('mobile components use tokens without scattered hex', () => {
  const dir = new URL('../components/mobile/', import.meta.url)
  const files = readdirSync(dir).filter(f => f.endsWith('.vue'))
  assert.ok(files.length >= 8)
  for (const f of files) {
    const src = readFileSync(new URL(f, dir), 'utf8')
    assert.ok(src.includes('var(--sq-'), f)
    assert.ok(!/#[0-9a-fA-F]{6}\b/.test(src.replace(/#fff\b/g, '')), f + ' hex')
  }
})

test('ui batch2 pages use tokens and sq components, no near-blue scatter', () => {
  const pages = {
    home: readFileSync(new URL('../mobile/merchant/MerchantHome.vue', import.meta.url), 'utf8'),
    chat: readFileSync(new URL('../mobile/merchant/MerchantAIChat.vue', import.meta.url), 'utf8'),
    ops: readFileSync(new URL('../mobile/merchant/MerchantOperations.vue', import.meta.url), 'utf8'),
    shareMerchant: readFileSync(new URL('../mobile/merchant/MerchantExperienceShare.vue', import.meta.url), 'utf8'),
    shareCustomer: readFileSync(new URL('../components/CustomerExperienceShare.vue', import.meta.url), 'utf8'),
  }
  for (const [name, src] of Object.entries(pages)) {
    assert.ok(!/#245ee5|#102b66|#172b4d|#2456a8|#2463d5/i.test(src), name + ' near-blue')
    assert.ok((src.match(/var\(--sq-/g) || []).length >= 10, name + ' token refs')
  }
  assert.match(pages.home, /<SqCard v-if="canUseGrowth"/)
  assert.match(pages.home, /SqStatusPill/)
  assert.ok(!pages.home.includes('Assistant home visual layer') && !pages.home.includes('Batch G'))
  assert.match(pages.chat, /--sq-hero-gradient/)
  assert.match(pages.chat, /visualViewport/)
  assert.match(pages.shareCustomer, /--brand,var\(--sq-navy\)/)
  assert.match(pages.shareCustomer, /--brand,var\(--sq-primary\)/)
})
