import axios from 'axios'
import { getCustomerOrderAccessToken } from '../utils/customerOrderAccess'

// 根据当前页面判断是否为移动端
const isMobile = window.location.pathname.includes('mobile.html') ||
  window.location.pathname === '/m' ||
  window.location.pathname.startsWith('/m/')

const currentRoutePath = () => (
  window.location.hash.startsWith('#/m/')
    ? window.location.hash.slice(1).split('?')[0]
    : window.location.pathname
)

// 移动端使用相对路径（走 Vite 代理，避免 CORS）
// 桌面端使用绝对路径
const http = axios.create({
  baseURL: isMobile
    ? '/api/v1'
    : (import.meta.env.VITE_API_BASE || 'http://localhost:8080/api/v1'),
  timeout: 10000
})

http.interceptors.request.use((config) => {
  const path = window.location.pathname
  const routePath = currentRoutePath()
  let token = localStorage.getItem('admin_token')
  const isMobilePage = path.includes('mobile.html') || path === '/m' || routePath.startsWith('/m/')

  if (path.startsWith('/portal') || path.startsWith('/payment') || routePath.startsWith('/m/store') || routePath.startsWith('/m/cart') || routePath.startsWith('/m/order')) {
    token = localStorage.getItem('user_token')
  }
  if (path.startsWith('/merchant') || routePath.startsWith('/m/merchant') || (isMobilePage && routePath === '/')) {
    token = localStorage.getItem('merchant_token')
  }
  if (token) {
    config.headers.Authorization = `Bearer ${token}`
  }
  const customerOrderMatch = String(config.url || '').match(/\/customer\/orders\/([^/?#]+)/)
  if (customerOrderMatch) {
    const orderNo = decodeURIComponent(customerOrderMatch[1])
    const accessToken = getCustomerOrderAccessToken(orderNo)
    if (accessToken) config.headers['X-Order-Access-Token'] = accessToken
  }
  return config
})

http.interceptors.response.use((response) => response.data, (error) => {
  const message = error.response?.data?.message || ''
  const path = window.location.pathname
  const routePath = currentRoutePath()
  const isMobilePage = path.includes('mobile.html') || path === '/m' || routePath.startsWith('/m/')

  if (error.response?.status === 401 || message === 'invalid token' || message === 'missing token') {
    if (path.startsWith('/merchant') || routePath.startsWith('/m/merchant')) {
      localStorage.removeItem('merchant_token')
      localStorage.removeItem('merchant_profile')
      localStorage.removeItem('merchant_current')
      if (!isMobilePage && path !== '/merchant/login') {
        window.location.href = `/merchant/login?redirect=${encodeURIComponent(path)}`
      } else if (isMobilePage && routePath !== '/m/merchant/login') {
        window.location.href = '/m/merchant/login'
      }
    } else if (path.startsWith('/portal') || routePath.startsWith('/m/store') || routePath.startsWith('/m/cart') || routePath.startsWith('/m/order')) {
      localStorage.removeItem('user_token')
      localStorage.removeItem('user_profile')
      if (!isMobilePage && path !== '/portal/login') {
        window.location.href = `/portal/login?redirect=${encodeURIComponent(path)}`
      }
    } else {
      localStorage.removeItem('admin_token')
      localStorage.removeItem('admin_profile')
      if (!isMobilePage && path !== '/login') {
        window.location.href = `/login?redirect=${encodeURIComponent(path)}`
      }
    }
  }

  if (error.response?.status === 403 && (message.includes('订阅已过期') || message.includes('增长版'))) {
    sessionStorage.setItem('merchant_subscription_message', message)
    if (isMobilePage && routePath !== '/m/merchant/subscription') {
      window.location.href = '/m/merchant/subscription'
    } else if (!isMobilePage && path !== '/merchant/subscription') {
      window.location.href = '/merchant/subscription'
    }
  }

  return Promise.reject(error)
})

export default http
