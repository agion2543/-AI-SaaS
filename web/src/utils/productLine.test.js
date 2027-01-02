import test from 'node:test'; import assert from 'node:assert/strict'
import {isZhongcaokaOnly,zhongcaokaAllowedPaths,registerSuccessMessage} from './productLine.js'
test('zhongcaoka only nav',()=>{assert.equal(isZhongcaokaOnly({subscription_plan:'种草卡独立版'}),true);assert.ok(zhongcaokaAllowedPaths.includes('/m/merchant/products'));assert.ok(!zhongcaokaAllowedPaths.includes('/m/merchant/home'))})
test('register success message names the chosen plan',()=>{assert.equal(registerSuccessMessage('zhongcaoka'),'种草卡独立版已开通，正在进入工作台');assert.equal(registerSuccessMessage('shangqing'),'基础免费版已开通，正在进入工作台');assert.equal(registerSuccessMessage(undefined),'基础免费版已开通，正在进入工作台')})
