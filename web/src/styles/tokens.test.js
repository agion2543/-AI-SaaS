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

test('ui batch3 chat bubbles have no role labels, customer facade tokenised', () => {
  const chat = readFileSync(new URL('../mobile/merchant/MerchantAIChat.vue', import.meta.url), 'utf8')
  // 用户真机反馈：气泡靠左右与颜色区分，不显示“我/AI经营助手”标签
  assert.ok(!chat.includes("msg.role === 'user' ? '我'"))
  assert.ok(!/<small>AI经营助手<\/small>/.test(chat))
  assert.match(chat, /\.bubble\.user \{ justify-self: end;/)
  assert.ok(chat.includes('数据时点') && chat.includes('整理为任务'))
  const pages = {
    store: readFileSync(new URL('../mobile/customer/CustomerStore.vue', import.meta.url), 'utf8'),
    confirm: readFileSync(new URL('../mobile/customer/CustomerOrderConfirm.vue', import.meta.url), 'utf8'),
    status: readFileSync(new URL('../mobile/customer/CustomerOrderStatus.vue', import.meta.url), 'utf8'),
  }
  for (const [name, src] of Object.entries(pages)) {
    assert.ok(!/#[0-9a-fA-F]{6}\b/.test(src), name + ' scattered hex')
    assert.ok((src.match(/var\(--sq-/g) || []).length >= 15, name + ' token refs')
  }
  // 大厂对照：点单门面浅底白卡，深蓝只做点缀；品牌色不进点单页
  assert.match(pages.store, /\.store-hero \{[\s\S]*?background: var\(--sq-card-bg\)/)
  assert.ok(!pages.store.includes('--sq-hero-gradient'))
  assert.ok(!pages.store.includes('brand_color') && !pages.store.includes('--brand'))
  // 确认页可改量（本地保存 + 桌台共享同步），孤儿购物车路由合并入确认页
  assert.match(pages.confirm, /updateItemCount/)
  assert.match(pages.confirm, /saveCustomerCart\(storeId, cart\.value\)/)
  assert.match(pages.confirm, /updateCustomerTableCartItem/)
  const router = readFileSync(new URL('../router/mobile.js', import.meta.url), 'utf8')
  assert.match(router, /\/m\/cart\/:storeId'.*redirect.*\/m\/order\/confirm/s)
  assert.ok(!router.includes("import('../mobile/customer/CustomerCart.vue')"))
})

test('zhongcaoka polish: sq components, brand presets, no scattered hex on customer page', () => {
  const customer = readFileSync(new URL('../components/CustomerExperienceShare.vue', import.meta.url), 'utf8')
  const page = readFileSync(new URL('../mobile/customer/ExperienceSharePage.vue', import.meta.url), 'utf8')
  const merchant = readFileSync(new URL('../mobile/merchant/MerchantExperienceShare.vue', import.meta.url), 'utf8')
  const popup = readFileSync(new URL('../components/OrderExperienceShare.vue', import.meta.url), 'utf8')
  assert.match(customer, /SqStepper/)
  assert.match(customer, /SqState/)
  assert.ok(!/#[0-9a-fA-F]{6}\b/.test(page), 'share page scattered hex')
  assert.match(page, /SqState/)
  assert.match(merchant, /SqMetric/)
  assert.match(merchant, /BRAND_PRESETS/)
  assert.match(merchant, /SqNoticeBanner/)
  assert.match(popup, /SqButton/)
  // 红线文案保留：不绑好评、跳转不称发布成交
  assert.ok(merchant.includes('平台跳转不代表发布、成交或新增收入'))
  assert.ok(customer.includes('中性或不满意的感受同样可以如实记录'))
})

test('zhongcaoka ui polish: touch targets, selected states, brand scope', () => {
  const customer = readFileSync(new URL('../components/CustomerExperienceShare.vue', import.meta.url), 'utf8')
  const merchant = readFileSync(new URL('../mobile/merchant/MerchantExperienceShare.vue', import.meta.url), 'utf8')
  assert.match(customer, /\.keyword-grid button\{min-height:52px/)
  assert.match(customer, /\.dim-tabs button\.selected\{background:var\(--sq-navy\)/)
  assert.match(customer, /\.platform-card\[data-platform=red\] i/)
  assert.match(customer, /aria-current="step === index \? 'step' : undefined"/)
  // 大厂对照：品牌色只在门店标记与主按钮，不铺欢迎区、不扩散到维度/平台/轻入口
  assert.equal((customer.match(/var\(--brand/g) || []).length, 3)
  assert.match(merchant, /\.tabs\{position:sticky/)
  assert.match(merchant, /\.mini,\.link-button\{min-height:44px/)
  assert.match(merchant, /complete-track/)
  assert.ok(!merchant.includes('--brand'))
})

test('ui batch6 walkthrough: mobile spacing/font/radius on design grid', () => {
  const dirs = ['../mobile/merchant/', '../mobile/customer/', '../components/mobile/']
  const spacing = new Set([0,4,8,12,16,20,24,32,40,48,56,64,72,80,84,88,96,104,112,120])
  const fonts = new Set([12,14,15,17,20,24])
  for (const d of dirs) {
    const dir = new URL(d, import.meta.url)
    for (const f of readdirSync(dir).filter(x => x.endsWith('.vue'))) {
      const src = readFileSync(new URL(f, dir), 'utf8')
      for (const m of src.matchAll(/(font-size|padding(?:-\w+)?|margin(?:-\w+)?|gap|row-gap|column-gap)\s*:\s*([^;{}]+);/g)) {
        for (const n of m[2].matchAll(/(\d+(?:\.\d+)?)px/g)) {
          const v = Number(n[1])
          assert.ok(m[1] === 'font-size' ? fonts.has(v) : spacing.has(v), `${f} ${m[1]} ${v}px off grid`)
        }
      }
    }
  }
  assert.ok(mobileCss.includes('prefers-reduced-motion'))
  assert.ok(mobileCss.includes('input,textarea,select{font-size: 16px}'))
})
