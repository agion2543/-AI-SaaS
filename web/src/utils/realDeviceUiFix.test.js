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

test('real-device fix: compact hero, light metrics, thin funnel, brand grid', () => {
  const share = read('../mobile/merchant/MerchantExperienceShare.vue')
  assert.match(share, /\.hero\{padding:12px 16px 16px;/)
  assert.match(share, /\.hero h1\{font-size:20px;/)
  assert.ok(!/\.metrics\.today \.sq-metric\{background:var\(--sq-hero-gradient\)\}/.test(share.split('真机修复')[1] || ''))
  for (const tone of ['metric-tone-0','metric-tone-1','metric-tone-2','metric-tone-3']) assert.ok(share.includes(tone), tone)
  assert.match(share, /\.metrics \.sq-metric strong\{color:var\(--sq-navy\);font-size:24px;/)
  assert.match(share, /\.funnel-bar\{height:6px;/)
  assert.match(share, /\.complete-track\{height:6px;/)
  assert.match(share, /\.swatches\{display:grid;grid-template-columns:repeat\(4,minmax\(0,1fr\)\)/)
  // 已真机可见入口保留
  const home = read('../mobile/merchant/MerchantHome.vue')
  assert.match(home, /data-testid="home-experience-summary"/)
  assert.match(opsGrowth(), /种草卡配置与统计/)
  function opsGrowth(){ return read('../mobile/merchant/MerchantOperations.vue') }
})
