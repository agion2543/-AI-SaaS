import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { filterCounterProducts } from './counterOrderSearch.js'

const read = (path) => readFileSync(new URL(path, import.meta.url), 'utf8')
const tokens = read('../styles/tokens.css')

test('batch5 tokens calibrated to design standard v1', () => {
  // 字号阶梯 24/20/17/15/14/12，最小 12，旧名别名落阶梯
  for (const decl of ['--sq-font-display: 24px', '--sq-font-title: 20px', '--sq-font-section: 17px',
    '--sq-font-body: 15px', '--sq-font-secondary: 14px', '--sq-font-caption: 12px',
    '--sq-text-xs: var(--sq-font-caption)', '--sq-text-hero: var(--sq-font-display)']) {
    assert.ok(tokens.includes(decl), decl)
  }
  assert.ok(!/--sq-text-(xs|sm|md|base|card-title|emphasis|page-title|hero): \d+px/.test(tokens), 'no off-ladder alias values')
  // 间距 8pt 网格 + 页面/卡片边距 16
  for (const decl of ['--sq-space-1: 4px', '--sq-space-2: 8px', '--sq-space-3: 12px', '--sq-space-4: 16px',
    '--sq-space-5: 20px', '--sq-space-6: 24px', '--sq-space-8: 32px',
    '--sq-page-padding: 16px', '--sq-card-padding: 16px', '--sq-card-gap: 12px']) {
    assert.ok(tokens.includes(decl), decl)
  }
  // 圆角卡16/控件12/标签8/弹窗20；触控44/主按钮48/行52
  for (const decl of ['--sq-radius-card: 16px', '--sq-radius-control: 12px', '--sq-radius-tag: 8px',
    '--sq-radius-popup: 20px', '--sq-touch-min: 44px', '--sq-button-height: 48px',
    '--sq-row-min-height: 52px', '--sq-input-height: 48px', '--sq-topbar-height: 44px']) {
    assert.ok(tokens.includes(decl), decl)
  }
  // 两档字重；弱文字/成功色对比校准（小字 ≥4.5:1）
  assert.ok(tokens.includes('--sq-weight-bold: 600'))
  assert.ok(tokens.includes('--sq-text-weak: #5f7089'))
  assert.ok(tokens.includes('--sq-success: #15803d'))
  // Vant 对齐：顶栏/页签/搜索/列表行/下拉/弹窗
  for (const decl of ['--van-nav-bar-height: var(--sq-topbar-height)',
    '--van-tabs-line-height: var(--sq-button-height)',
    '--van-search-input-height: var(--sq-touch-min)',
    '--van-dropdown-menu-height: var(--sq-button-height)',
    '--van-dialog-border-radius: var(--sq-radius-popup)']) {
    assert.ok(tokens.includes(decl), decl)
  }
})

test('batch5 shared topbar/filter/store-picker components', () => {
  const topbar = read('../components/mobile/SqTopBar.vue')
  assert.match(topbar, /min-height: var\(--sq-topbar-total\)/)
  assert.match(topbar, /\.sq-topbar-back \{[^}]*width: var\(--sq-touch-min\); height: var\(--sq-touch-min\)/)
  assert.match(topbar, /font-size: var\(--sq-font-section\)/)
  assert.match(topbar, /backTo/)
  const tabs = read('../components/mobile/SqFilterTabs.vue')
  assert.match(tabs, /min-height: var\(--sq-touch-min\)/)
  assert.match(tabs, /button\.active \{[^}]*background: var\(--sq-navy\)/)
  const picker = read('../components/mobile/SqStorePicker.vue')
  assert.match(picker, /stores\.length === 1/)
  assert.match(picker, /\{\{ stores\[0\]\.name \}\}/)
  assert.match(picker, /stores\.length > 1/)
  assert.match(picker, /SqFilterTabs/)
})

test('batch5 subpages use unified topbar, filter and store picker', () => {
  const pages = {
    products: read('../mobile/merchant/MerchantProducts.vue'),
    coupons: read('../mobile/merchant/MerchantCoupons.vue'),
    customers: read('../mobile/merchant/MerchantCustomers.vue'),
    finance: read('../mobile/merchant/MerchantFinance.vue'),
    groupBuy: read('../mobile/merchant/MerchantGroupBuy.vue'),
    settings: read('../mobile/merchant/MerchantSettings.vue'),
    notifications: read('../mobile/merchant/MerchantNotifications.vue'),
    stores: read('../mobile/merchant/MerchantStores.vue'),
    staff: read('../mobile/merchant/MerchantStaff.vue'),
    tickets: read('../mobile/merchant/MerchantTickets.vue'),
    subscription: read('../mobile/merchant/MerchantSubscription.vue'),
    about: read('../mobile/merchant/MerchantAbout.vue'),
    authorization: read('../mobile/merchant/MerchantAuthorization.vue'),
    payment: read('../mobile/merchant/MerchantPaymentConfig.vue'),
    ai: read('../mobile/merchant/MerchantAI.vue'),
    share: read('../mobile/merchant/MerchantExperienceShare.vue')
  }
  for (const [name, src] of Object.entries(pages)) {
    assert.match(src, /<SqTopBar title=/, name + ' topbar')
    assert.ok(!src.includes('<van-nav-bar'), name + ' no van-nav-bar')
  }
  assert.match(pages.products, /<SqStorePicker :stores="stores"/)
  assert.match(pages.products, /label="商品状态筛选"/)
  assert.match(pages.products, /label="商品分类筛选"/)
  assert.match(pages.coupons, /label="奖励券状态筛选"/)
  assert.doesNotMatch(pages.groupBuy, /back-to=/) // 返回按 route meta.parent 回经营
  assert.match(pages.groupBuy, /<SqStorePicker/)
  // 通知页新增统一返回顶栏
  assert.match(pages.notifications, /<SqTopBar title="站内通知" \/>/)
  // 我的：齿轮触控 44、无 11px 以下字号、无散落 hex
  const mine = read('../mobile/merchant/MerchantMine.vue')
  assert.match(mine, /\.hero-gear \{ width: var\(--sq-touch-min\)/)
  assert.ok(!/font-size: (10|11)px/.test(mine), 'mine min font 12')
  assert.ok(!/#[0-9a-fA-F]{6}\b/.test(mine), 'mine scattered hex')
  assert.ok(!/font-size: (10|11)px/.test(pages.notifications), 'notifications min font 12')
})

test('batch5 counter order search and back', () => {
  const page = read('../mobile/merchant/MerchantCounterOrder.vue')
  assert.match(page, /<SqTopBar title="代客点单" \/>/)
  assert.match(page, /placeholder="搜索菜名或分类"/)
  assert.match(page, /filterCounterProducts\(products\.value, keyword\.value\)/)
  assert.match(page, /清除搜索/)
  assert.match(page, /<SqStorePicker/)
  assert.ok(!page.includes('‹ 返回'), 'old text back removed')
  assert.ok(!/#[0-9a-fA-F]{6}\b/.test(page), 'counter scattered hex')
  const demo = [
    { id: 1, name: '牛肉面', category: '主食' },
    { id: 2, name: '凉拌黄瓜', category: '凉菜' },
    { id: 3, name: 'Beef Soup', category: '汤品' }
  ]
  assert.equal(filterCounterProducts(demo, '').length, 3)
  assert.deepEqual(filterCounterProducts(demo, ' 牛肉 ').map(p => p.id), [1])
  assert.deepEqual(filterCounterProducts(demo, '凉菜').map(p => p.id), [2])
  assert.deepEqual(filterCounterProducts(demo, 'beef').map(p => p.id), [3])
  assert.equal(filterCounterProducts(demo, '不存在').length, 0)
})
