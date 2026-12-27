import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'

const ops = readFileSync(new URL('../mobile/merchant/MerchantOperations.vue', import.meta.url), 'utf8')

test('batch H operations page mirrors reference layout with honest data', () => {
  assert.match(ops, /今日经营概览/)
  assert.match(ops, /经营小提示/)
  assert.match(ops, /常用功能/)
  assert.match(ops, /经营分析/)
  assert.match(ops, /实时动态/)
  assert.match(ops, /接单 · 处理/)
  assert.match(ops, /活动方案 · 复盘/)
  assert.doesNotMatch(ops, /\+\d+%|较昨日|AI营销助手|AI运营助手/)
  assert.match(ops, /系统记录，不代表渠道实际到账/)
})

test('batch H analysis entry is growth-only and points at real finance page', () => {
  assert.match(ops, /v-if="!isStaff && !isBasicFree" type="button" class="analysis-card" @click="router\.push\('\/m\/merchant\/finance'\)"/)
})
