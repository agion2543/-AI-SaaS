import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const shareCss = await readFile(new URL('../views/merchants/share/share.css', import.meta.url), 'utf8')
const metricCard = await readFile(new URL('../components/design/MetricCard.vue', import.meta.url), 'utf8')
const pageHero = await readFile(new URL('../components/design/PageHero.vue', import.meta.url), 'utf8')

function assertUiV1(style, name) {
  assert.doesNotMatch(style, /gradient/, name)
  for (const m of style.matchAll(/box-shadow:\s*([^;]+);/g)) {
    assert.equal(m[1].trim(), 'none', `${name} shadow ${m[1]}`)
  }
  for (const m of style.matchAll(/border-radius:\s*(\d+)px/g)) {
    const v = Number(m[1])
    assert.ok(v <= 12 || v === 999, `${name} oversized radius ${v}px`)
  }
}

test('UI V1 share.css inner elements are 12px, no shadow or gradient', () => {
  assertUiV1(shareCss, 'share.css')
  assert.ok(shareCss.includes('box-shadow: none'))
})

test('UI V1 unreferenced design components converged before reuse', () => {
  assertUiV1(metricCard, 'MetricCard')
  assertUiV1(pageHero, 'PageHero')
  assert.ok(pageHero.includes('#2563eb'))
})
