import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile} from 'node:fs/promises'
import { merchantInitial, merchantAvatarDataUri, DEFAULT_MERCHANT_LOGO} from './merchantIdentity.js'
import { fetchAllMerchantOrders} from './merchantOrdersPagination.js'

const read = (path) => readFile(new URL(path, import.meta.url), 'utf8')

test('merchant default avatar is inline first-character SVG', () => {
assert.equal(merchantInitial('河岸生活馆'), '河')
assert.equal(merchantInitial(''), '商')
assert.ok(merchantAvatarDataUri('山风咖啡馆').startsWith('data:image/svg+xml'))
assert.ok(!DEFAULT_MERCHANT_LOGO.includes('placeholder'))
})

test('fetchAllMerchantOrders pages at backend-safe size until total', async () => {
const calls = []
const rows = await fetchAllMerchantOrders(async (params) => {
calls.push(params)
const start = (params.page - 1) * params.page_size
return { data: { total: 205, list: Array.from({ length: Math.min(100, 205 - start)}, (_, i) => start + i)}}
}, { status: ''})
assert.equal(rows.length, 205)
assert.deepEqual(calls.map((c) => [c.page, c.page_size]), [[1, 100], [2, 100], [3, 100]])
})

test('mobile detail pages watch route identity and reload', async () => {
const merchant = await read('../mobile/merchant/MerchantOrderDetail.vue')
const customer = await read('../mobile/customer/CustomerOrderStatus.vue')
const store = await read('../mobile/customer/CustomerStore.vue')
assert.match(merchant, /const orderId = computed\(\(\) => route\.params\.id\)/)
assert.match(merchant, /watch\(orderId,/)
assert.match(customer, /const orderNo = computed\(\(\) => route\.params\.orderNo\)/)
assert.match(customer, /watch\(orderNo,/)
assert.match(store, /const storeId = computed\(\(\) => route\.params\.storeId\)/)
assert.match(store, /watch\(\[storeId, tableNo, tableCode\]/)
})

test('customer review entry is removed and external placeholders are gone', async () => {
const customer = await read('../mobile/customer/CustomerOrderStatus.vue')
const customerPc = await read('../views/customer/CustomerOrderSuccessView.vue')
const api = await read('../api/modules.js')
for (const source of [customer, customerPc, api]) {
assert.doesNotMatch(source, /reviewCustomerOrder/)
assert.doesNotMatch(source, /提交评价|给商家一个评价|我的评价/)
}
for (const path of [
'../mobile/merchant/MerchantHome.vue',
'../mobile/merchant/MerchantSettings.vue',
'../mobile/merchant/MerchantLogin.vue',
'../mobile/merchant/MerchantProducts.vue'
]) {
assert.doesNotMatch(await read(path), /via\.placeholder\.com/, path)
}
})

test('my orders action column is narrow and phone readable', async () => {
const view = await read('../views/orders/UserOrdersView.vue')
assert.match(view, /label="操作" width="148"/)
assert.match(view, /@media \(max-width: 640px\)/)
})
