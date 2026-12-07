import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const pages = [
  ['../views/auth/LoginView.vue', '平台管理'],
  ['../views/customer/CustomerStoreView.vue', '外部平台'],
  ['../views/customer/CustomerStoreView.vue', '为你推荐'],
  ['../views/customer/CustomerStoreView.vue', '扫码点单'],
  ['../views/merchants/MerchantRegisterView.vue', '免费开通'],
  ['../views/system/AdminAccessRestrictedView.vue', '权限未分配'],
  ['../views/users/UsersView.vue', '顾客档案']
]

test('visible eyebrow labels are Chinese, not raw English codes', () => {
  for (const [path, label] of pages) {
    const view = readFileSync(new URL(path, import.meta.url), 'utf8')
    assert.match(view, new RegExp(label))
    assert.doesNotMatch(view, />\s*[A-Z][A-Z ]{2,}\s*</)
  }
})
