const { apiBase } = require('./config')
// 共用现有后端 API 契约（/api/v1/customer/...），与 H5 相同。
function request(path, method = 'GET', data, headers = {}) {
  if (!apiBase) return Promise.reject(new Error('小程序接口域名未配置：待主体备案与 HTTPS 域名落地后填写 utils/config.js'))
  return new Promise((resolve, reject) => {
    wx.request({
      url: apiBase.replace(/\/$/, '') + '/api/v1' + path, method, data,
      header: { 'content-type': 'application/json', ...headers },
      success: (res) => {
        if (res.statusCode >= 200 && res.statusCode < 300) resolve(res.data)
        else reject(new Error((res.data && res.data.message) || ('请求失败 ' + res.statusCode)))
      },
      fail: (e) => reject(new Error(e.errMsg || '网络请求失败'))
    })
  })
}
const list = (res) => (res && res.data && Array.isArray(res.data.list) ? res.data.list : [])
module.exports = {
  list,
  fetchStore: (id) => request(`/customer/stores/${id}`),
  fetchProducts: (storeId) => request(`/customer/store/${storeId}/products`),
  fetchCoupons: (storeId, phone) => request(`/customer/store/${storeId}/coupons`, 'POST', { phone }),
  createOrder: (payload) => request('/customer/orders', 'POST', payload),
  fetchOrder: (orderNo, token) => request(`/customer/orders/${orderNo}`, 'GET', null, token ? { 'X-Order-Access-Token': token } : {}),
  markPaid: (orderNo, token) => request(`/customer/orders/${orderNo}/paid`, 'POST', {}, token ? { 'X-Order-Access-Token': token } : {}),
  cancelOrder: (orderNo, token) => request(`/customer/orders/${orderNo}/cancel`, 'POST', {}, token ? { 'X-Order-Access-Token': token } : {}),
  // 微信登录/JSAPI 骨架：后端未配置 AppID/密钥时返回 503 明确报错，前端原样提示。
  wechatLogin: (code) => request('/customer/wechat/login', 'POST', { code }),
  jsapiPay: (orderNo) => request('/customer/wechat/jsapi-pay', 'POST', { order_no: orderNo })
}
