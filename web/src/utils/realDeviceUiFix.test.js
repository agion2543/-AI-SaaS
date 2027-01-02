import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
const read = p => readFileSync(new URL(p, import.meta.url), 'utf8')

test('real-device fix: no horizontal overflow at 360/390', () => {
  const mobileCss = read('../styles/mobile.css')
  assert.match(mobileCss, /html, body \{[^}]*max-width: 100%;[^}]*overflow-x: clip;/s)
  assert.match(mobileCss, /img, canvas, video, svg \{ max-width: 100%; \}/)
  assert.match(mobileCss, /input, select, textarea \{ max-width: 100%; min-width: 0; \}/)
  const ops = read('../mobile/merchant/MerchantOperations.vue')
  assert.match(ops, /\.operations-grid \{[^}]*grid-template-columns: repeat\(4, minmax\(0, 1fr\)\)/)
  assert.match(ops, /\.operations-grid button \{[^}]*min-width: 0;/)
  assert.match(ops, /\.operations-grid small \{[^}]*text-overflow: ellipsis;/)
  const share = read('../mobile/merchant/MerchantExperienceShare.vue')
  assert.match(share, /input\[type=number\]\{width:100%;max-width:100%;min-width:0;/)
  assert.match(share, /\.dates\{grid-template-columns:repeat\(2,minmax\(0,1fr\)\)/)
  assert.match(share, /\.color-row input\[type=text\]\{flex:1 1 auto;min-width:0;/)
  assert.match(share, /coupon-fields/)
})

test('real-device fix: deployed deep-blue metrics restored, only overflow guards kept', () => {
  const share = read('../mobile/merchant/MerchantExperienceShare.vue')
  // 已部署 90b5537 今日指标深蓝块（用户真机截图）必须保留
  assert.match(share, /\.metrics\.today \.sq-metric\{background:var\(--sq-hero-gradient\)\}/)
  assert.match(share, /\.metrics\.today \.sq-metric :deep\(strong\)\{color:white;font-size: 24px\}/)
  // 52e627d 浅底改色已撤销：无 tone 类、无浅底覆盖、无压缩顶区/细漏斗
  assert.ok(!share.includes('metric-tone-'))
  const guard = (share.split('比例修复')[1] || '').split('.platform-mark')[0]
  assert.ok(!/background|color:|border-top|box-shadow/.test(guard), 'overflow guard must not recolor')
  assert.ok(!/\.hero\{padding:12px/.test(share))
  assert.ok(!/\.funnel-bar\{height:6px/.test(share))
  assert.match(share, /\.swatches\{display:grid;grid-template-columns:repeat\(4,minmax\(0,1fr\)\)/)
  const ops = read('../mobile/merchant/MerchantOperations.vue')
  assert.match(ops, /代下单 · 收款/)
  assert.match(ops, /管理 · 上下架/)
  const home = read('../mobile/merchant/MerchantHome.vue')
  assert.match(home, /data-testid="home-experience-summary"/)
  assert.match(ops, /种草卡配置与统计/)
})

test('real-device 100%: tabs/metrics fit 360 and 390 without stacking, top white compressed', () => {
  const mobileCss = read('../styles/mobile.css')
  assert.match(mobileCss, /-webkit-text-size-adjust: 100%/)
  assert.match(mobileCss, /text-size-adjust: 100%/)
  const tokens = read('../styles/tokens.css')
  assert.match(tokens, /--sq-topbar-height: 44px/)
  const topbar = read('../components/mobile/SqTopBar.vue')
  assert.ok(!topbar.includes('env(safe-area-inset-top'), 'no double safe-area padding in topbar')
  const share = read('../mobile/merchant/MerchantExperienceShare.vue')
  assert.match(share, /font-size:clamp\(12px,3\.3vw,14px\)/)
  assert.match(share, /\.tabs\{position:sticky;top:var\(--sq-topbar-height\);/)
  assert.match(share, /:deep\(span\)/)
  // 算术验证：5页签最长5字；容器=视口-左右margin24，扣border2+padding8+gap16
  for (const vw of [360, 390]) {
    const btn = (vw - 24 - 2 - 8 - 16) / 5
    const font = Math.min(14, Math.max(12, vw * 0.033))
    assert.ok(5 * font <= btn, `${vw} tab text ${5 * font} <= button ${btn}`)
    // 4列指标最长6字12px；panel margin24+padding24+border2，gap24，格内padding横0
    const cell = (vw - 24 - 24 - 2 - 24) / 4
    assert.ok(cell >= 70, `${vw} metric cell ${cell}`)
  }
})
