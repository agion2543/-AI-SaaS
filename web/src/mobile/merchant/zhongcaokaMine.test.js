import test from 'node:test'; import assert from 'node:assert/strict'; import {readFileSync} from 'node:fs'
const read=(f)=>readFileSync(new URL(f,import.meta.url),'utf8')
test('mine zhongcaoka branch hides 2.0 entries',()=>{const s=read('./MerchantMine.vue');const branch=s.slice(s.indexOf('zhongcaokaOnly.value ? ['),s.indexOf(': isStaff ? ['));assert.ok(branch.includes('种草卡订阅'));for(const k of ['staff','quick-onboarding','payment-config'])assert.ok(!branch.includes(k),k)})
test('settings hides staff/payment/authorization for zhongcaoka',()=>{const s=read('./MerchantSettings.vue');assert.ok(s.includes('canManageStaff: false'));assert.ok(s.includes('showPaymentEntry: false'));assert.ok(s.includes('showAuthorizationPanel: false'))})
test('register checkbox enlarged and trust copy',()=>{const s=read('./MerchantRegister.vue');assert.ok(s.includes('width:20px;height:20px'));assert.ok(!s.includes('门店经营责任由我方自行承担'));assert.ok(s.includes('数据归你所有'))})
test('experience hero compressed',()=>{const s=read('./MerchantExperienceShare.vue');assert.ok(s.includes('.hero{padding: 8px 16px 12px}'))})
