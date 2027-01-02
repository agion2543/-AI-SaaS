import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
const read = p => readFileSync(new URL(p, import.meta.url), 'utf8')

test('unified login switches shangqing and zhongcaoka', () => {
  const s = read('./MerchantLogin.vue')
  assert.ok(s.includes("productLine === 'zhongcaoka'"))
  assert.ok(s.includes('>商擎</button>') && s.includes('>种草卡</button>'))
  assert.ok(s.includes("query: { product: productLine }"))
  assert.ok(s.includes("'/m/merchant/experience-share'"))
  const r = read('./MerchantRegister.vue')
  assert.ok(r.includes("route.query.product === 'zhongcaoka'"))
  assert.ok(r.includes('14 天免费试用'))
})

test('expired zhongcaoka customer sees thanks only', () => {
  const s = read('../customer/ExperienceSharePage.vue')
  assert.ok(s.includes('config?.paused'))
  assert.ok(s.includes('谢谢惠顾'))
  assert.ok(s.includes('!config.value.paused'))
})

test('merchant paused banner and unified material template', () => {
  const s = read('./MerchantExperienceShare.vue')
  assert.ok(s.includes('种草卡已到期，分享已暂停'))
  assert.ok(s.includes('配置、餐品与历史数据都保留'))
  assert.ok(s.includes('统一样式模板'))
  assert.ok(s.includes("materialSize === 'a5'") && s.includes("materialSize === 'a4'"))
  assert.ok(s.includes('自己去打印店制作'))
  assert.ok(s.includes('已到期，续费后下载'))
})
