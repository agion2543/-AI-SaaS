import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
const read = (p) => readFileSync(new URL(p, import.meta.url), 'utf8')

test('二级页按 route meta.parent 回一级菜单', () => {
  const r = read('../router/mobile.js')
  assert.ok(r.includes("parent: '/m/merchant/operations'"))
  assert.ok(r.includes("parent: '/m/merchant/orders'"))
  assert.ok(r.includes("parent: '/m/merchant/mine'"))
  const s = read('../components/mobile/SqTopBar.vue')
  assert.ok(s.includes('route.meta.parent'))
  assert.ok(s.includes('zhongcaokaAllowedPaths'))
})

test('van-nav-bar 页固定返回一级', () => {
  assert.ok(read('../mobile/merchant/MerchantTableBoard.vue').includes("router.push('/m/merchant/operations')"))
  assert.ok(read('../mobile/merchant/MerchantAIChat.vue').includes("router.push('/m/merchant/home')"))
  assert.ok(!read('../mobile/merchant/MerchantOrderDetail.vue').includes('router.back()'))
})

test('桌台强色与新增桌台', () => {
  const s = read('../mobile/merchant/MerchantTableBoard.vue')
  assert.ok(s.includes('.tone-dining .status-pill { background: #16a34a; }'))
  assert.ok(s.includes('border-left: 6px solid'))
  assert.ok(s.includes('configureMerchantStoreTables'))
  assert.ok(s.includes('+ 新增桌台'))
})

test('顾客概览在列表前、折叠在列表后，hero 压缩', () => {
  const s = read('../mobile/merchant/MerchantCustomers.vue')
  assert.ok(s.includes('customer-summary') && s.includes('customer-avatar'))
  assert.ok(s.indexOf('customer-summary') < s.indexOf('</van-list>'))
  assert.ok(s.indexOf('customers-fold') > s.indexOf('</van-list>'))
  assert.ok(read('../mobile/merchant/MerchantOperations.vue').includes('calc(12px + var(--sq-safe-top)) 16px 16px'))
  assert.ok(!read('../mobile/merchant/MerchantTasks.vue').includes('padding: 20px 16px 24px'))
})
