import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'

const mine = readFileSync(new URL('../mobile/merchant/MerchantMine.vue', import.meta.url), 'utf8')
const settings = readFileSync(new URL('../mobile/merchant/MerchantSettings.vue', import.meta.url), 'utf8')

test('batch J mine page groups real entries only', () => {
  for (const label of ['门店与团队', '账户与服务', '门店管理', '员工账号', '快速开通', '订阅与版本', '收款配置', '账号与安全', '站内通知', '意见反馈与帮助', '关于商擎']) {
    assert.ok(mine.includes(label), label)
  }
  // Mine keeps its original layout/composition; only entry targets were
  // corrected: staff/payment/about open their own pages instead of the
  // generic settings page or the quick-onboarding anchor. Account &
  // security still opens Settings, where its section lives.
  for (const path of ['/m/merchant/staff', '/m/merchant/payment-config', '/m/merchant/about', '/m/merchant/quick-onboarding', '/m/merchant/tickets']) {
    assert.ok(mine.includes(path), path)
  }
  assert.doesNotMatch(mine, /quick-onboarding#payment/)
  assert.equal((mine.match(/to: '\/m\/merchant\/settings'/g) || []).length, 2) // staff account-settings + owner 账号与安全
  assert.doesNotMatch(mine, /权限管理|Pro 版|专业版|共 6 人/)
})

test('batch J settings groups link real pages only', () => {
  for (const label of ['账号与安全', '通知与偏好', '数据与隐私', '协议与帮助', '退出登录']) {
    assert.ok(settings.includes(label), label)
  }
  for (const path of ['/m/legal/privacy', '/m/legal/merchant-agreement', '/m/legal/subscription-rules', '/m/legal/data-processing', '/m/merchant/tickets', '/m/merchant/staff', '/m/merchant/payment-config', '/m/merchant/authorization', '/m/merchant/about']) {
    assert.ok(settings.includes(path), path)
  }
  // 注销 grouped under account; authorization entry lives in Settings so
  // the Mine page composition stays as originally designed.
  assert.ok(settings.includes('账号与安全 · 注销与数据'))
  assert.ok(settings.includes(':show-authorization-panel="false"'))
  assert.doesNotMatch(settings, /版本更新|V2\.3\.1|清除缓存|邮箱绑定/)
})
