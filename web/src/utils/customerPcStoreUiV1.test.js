import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
const page = await readFile(new URL('../views/customer/CustomerStoreView.vue', import.meta.url), 'utf8')
const style = page.split('<style scoped>')[1] || ''
test('UI V1 PC customer store is brand blue, 12px, no shadow or gradient', () => {
  assert.ok(style.includes('background: #2563eb'))
  assert.ok(style.includes('border-radius: 12px'))
  assert.doesNotMatch(style, /gradient|box-shadow/)
  for (const m of style.matchAll(/border-radius: (\d+)px/g)) {
    const v = Number(m[1])
    assert.ok(v <= 12 || v === 999, `oversized radius ${v}px`)
  }
})
test('PC customer store purchase path labels unchanged', () => {
  assert.ok(page.includes('满减活动'))
  assert.ok(page.includes('优惠券'))
  assert.ok(page.includes('提交订单'))
})
