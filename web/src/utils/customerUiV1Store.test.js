import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
const page = await readFile(new URL('../mobile/customer/CustomerStore.vue', import.meta.url), 'utf8')
test('UI V1 customer store keeps compact facade and purchase path', () => {
  assert.ok(page.includes('class="store-hero"'))
  assert.ok(page.includes(':thumb="product.image_url'))
  assert.ok(page.includes('button-text="去结算"'))
  assert.ok(page.includes('border-radius: var(--sq-radius-control)')) // 批3令牌化
  assert.doesNotMatch(page, /评分|月售|好评率/) // 批3深蓝品牌头用令牌 hero 渐变，不编造评分月售
})
