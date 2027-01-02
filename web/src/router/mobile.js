// Mobile Router - 移动端路由配置
import { createRouter, createWebHistory } from 'vue-router'
import { fetchMerchantInfo, fetchMerchantSubscription } from '../api/modules'
import { classifyMobileMerchantInfoError, setMobileMerchantSubscriptionError, setMobileMerchantSubscriptionMerchant } from '../utils/mobileMerchantSubscription'
import { isMerchantRouteAllowedBySubscription } from '../utils/merchantSubscriptionState'
import { normalizeLegacyMobileHashUrl } from '../utils/mobileEntry'
import { isZhongcaokaOnly, zhongcaokaAllowedPaths } from '../utils/productLine'
import { merchantMobileRole, merchantStaffMobileRouteDecision } from '../utils/merchantStaff'

// 商家端页面（需要认证）
const MerchantLayout = () => import('../mobile/merchant/MerchantLayout.vue')
const MerchantHome = () => import('../mobile/merchant/MerchantHome.vue')
const MerchantTableBoard = () => import('../mobile/merchant/MerchantTableBoard.vue')
const MerchantOrders = () => import('../mobile/merchant/MerchantOrders.vue')
const MerchantCounterOrder = () => import('../mobile/merchant/MerchantCounterOrder.vue')
const MerchantOrderDetail = () => import('../mobile/merchant/MerchantOrderDetail.vue')
const MerchantProducts = () => import('../mobile/merchant/MerchantProducts.vue')
const MerchantStores = () => import('../mobile/merchant/MerchantStores.vue')
const MerchantQuickOnboarding = () => import('../mobile/merchant/MerchantQuickOnboarding.vue')
const MerchantFinance = () => import('../mobile/merchant/MerchantFinance.vue')
const MerchantCoupons = () => import('../mobile/merchant/MerchantCoupons.vue')
const MerchantCustomers = () => import('../mobile/merchant/MerchantCustomers.vue')
const MerchantAI = () => import('../mobile/merchant/MerchantAI.vue')
const MerchantAIChat = () => import('../mobile/merchant/MerchantAIChat.vue')
const MerchantTasks = () => import('../mobile/merchant/MerchantTasks.vue')
const MerchantExperienceShare = () => import('../mobile/merchant/MerchantExperienceShare.vue')
const MerchantGroupBuy = () => import('../mobile/merchant/MerchantGroupBuy.vue')
const MerchantMine = () => import('../mobile/merchant/MerchantMine.vue')
const MerchantOperations = () => import('../mobile/merchant/MerchantOperations.vue')
const MerchantBusinessData = () => import('../mobile/merchant/MerchantBusinessData.vue')
const MerchantTickets = () => import('../mobile/merchant/MerchantTickets.vue')
const MerchantNotifications = () => import('../mobile/merchant/MerchantNotifications.vue')
const MerchantSettings = () => import('../mobile/merchant/MerchantSettings.vue')
const MerchantSubscription = () => import('../mobile/merchant/MerchantSubscription.vue')
const MerchantSubscriptionPay = () => import('../mobile/merchant/MerchantSubscriptionPay.vue')
const MerchantStaff = () => import('../mobile/merchant/MerchantStaff.vue')
const MerchantPaymentConfig = () => import('../mobile/merchant/MerchantPaymentConfig.vue')
const MerchantAuthorization = () => import('../mobile/merchant/MerchantAuthorization.vue')
const MerchantAbout = () => import('../mobile/merchant/MerchantAbout.vue')

// 顾客端页面（无需登录）
const CustomerStore = () => import('../mobile/customer/CustomerStore.vue')
const CustomerOrderConfirm = () => import('../mobile/customer/CustomerOrderConfirm.vue')
const CustomerOrderStatus = () => import('../mobile/customer/CustomerOrderStatus.vue')

// 商家登录/注册页面
const MerchantLogin = () => import('../mobile/merchant/MerchantLogin.vue')
const MerchantRegister = () => import('../mobile/merchant/MerchantRegister.vue')
const LegalDocPage = () => import('../views/legal/LegalDocPage.vue')

const routes = [
  // 根路径重定向到商家登录
  { path: '/', redirect: '/m/merchant/login' },

  // ===== 商家端移动端 =====
  {
    path: '/m/merchant',
    component: MerchantLayout,
    meta: { requiresAuth: true },
    children: [
      { path: '', redirect: '/m/merchant/home' },
      { path: 'home', component: MerchantHome, name: 'MerchantHome', meta: { allowBasicFree: true, allowExpiredReadOnly: true } },
      { path: 'mine', component: MerchantMine, name: 'MerchantMine', meta: { allowBasicFree: true, allowExpiredReadOnly: true } },
      { path: 'operations', component: MerchantOperations, name: 'MerchantOperations', meta: { allowBasicFree: true, allowExpiredReadOnly: true } },
      { path: 'business-data', component: MerchantBusinessData, name: 'MerchantBusinessData', meta: { parent: '/m/merchant/operations', allowBasicFree: true, allowExpiredReadOnly: true } },
      { path: 'table-board', component: MerchantTableBoard, name: 'MerchantTableBoard', meta: { parent: '/m/merchant/operations', allowBasicFree: true, allowExpiredReadOnly: true } },
      { path: 'orders', component: MerchantOrders, name: 'MerchantOrders', meta: { parent: '/m/merchant/operations', allowBasicFree: true, allowExpiredReadOnly: true } },
      { path: 'counter-order', component: MerchantCounterOrder, name: 'MerchantCounterOrder', meta: { parent: '/m/merchant/operations', allowBasicFree: true } },
      { path: 'orders/:id', component: MerchantOrderDetail, name: 'MerchantOrderDetail', meta: { parent: '/m/merchant/orders', allowBasicFree: true, allowExpiredReadOnly: true } },
      { path: 'products', component: MerchantProducts, name: 'MerchantProducts', meta: { parent: '/m/merchant/operations', allowBasicFree: true, allowExpiredReadOnly: true } },
      { path: 'stores', component: MerchantStores, name: 'MerchantStores', meta: { parent: '/m/merchant/mine', allowBasicFree: true, allowExpiredReadOnly: true } },
      { path: 'quick-onboarding', component: MerchantQuickOnboarding, name: 'MerchantQuickOnboarding', meta: { parent: '/m/merchant/mine', allowBasicFree: true, allowExpiredReadOnly: true } },
      { path: 'finance', component: MerchantFinance, name: 'MerchantFinance', meta: { parent: '/m/merchant/operations', allowExpiredReadOnly: true } },
      { path: 'group-buy', component: MerchantGroupBuy, name: 'MerchantGroupBuy', meta: { parent: '/m/merchant/operations', allowExpiredReadOnly: true } },
      { path: 'coupons', component: MerchantCoupons, name: 'MerchantCoupons', meta: { parent: '/m/merchant/operations', allowExpiredReadOnly: true } },
      { path: 'customers', component: MerchantCustomers, name: 'MerchantCustomers', meta: { parent: '/m/merchant/operations', allowExpiredReadOnly: true } },
      { path: 'ai', component: MerchantAI, name: 'MerchantAI' , meta: { parent: '/m/merchant/operations' } },
      { path: 'ai/chat', component: MerchantAIChat, name: 'MerchantAIChat' , meta: { parent: '/m/merchant/home' } },
      { path: 'tasks', component: MerchantTasks, name: 'MerchantTasks' },
      { path: 'experience-share', component: MerchantExperienceShare, name: 'MerchantExperienceShare', meta: { parent: '/m/merchant/operations', allowBasicFree: true } },
      { path: 'settings', component: MerchantSettings, name: 'MerchantSettings', meta: { parent: '/m/merchant/mine', allowBasicFree: true, allowExpiredReadOnly: true } },
      { path: 'notifications', component: MerchantNotifications, name: 'MerchantNotifications', meta: { parent: '/m/merchant/mine', allowBasicFree: true, allowExpiredReadOnly: true, allowNoSubscription: true } },
      { path: 'tickets', component: MerchantTickets, name: 'MerchantTickets', meta: { parent: '/m/merchant/mine', allowBasicFree: true, allowExpiredReadOnly: true, allowNoSubscription: true } },
      { path: 'subscription', component: MerchantSubscription, name: 'MerchantSubscription', meta: { parent: '/m/merchant/mine', allowSubscriptionLanding: true } },
      { path: 'subscription/pay', component: MerchantSubscriptionPay, name: 'MerchantSubscriptionPay', meta: { parent: '/m/merchant/subscription', allowSubscriptionLanding: true } },
      { path: 'staff', component: MerchantStaff, name: 'MerchantStaff', meta: { parent: '/m/merchant/mine', allowBasicFree: true, allowExpiredReadOnly: true } },
      { path: 'payment-config', component: MerchantPaymentConfig, name: 'MerchantPaymentConfig', meta: { parent: '/m/merchant/mine', allowBasicFree: true, allowExpiredReadOnly: true } },
      { path: 'authorization', component: MerchantAuthorization, name: 'MerchantAuthorization', meta: { parent: '/m/merchant/settings', allowBasicFree: true, allowExpiredReadOnly: true } },
      { path: 'about', component: MerchantAbout, name: 'MerchantAbout', meta: { parent: '/m/merchant/mine', allowBasicFree: true, allowExpiredReadOnly: true } },
    ]
  },
  { path: '/m/merchant/login', component: MerchantLogin, name: 'MerchantLogin' },
  { path: '/m/merchant/register', component: MerchantRegister, name: 'MerchantRegister' },
  { path: '/m/legal/:doc', component: LegalDocPage, name: 'LegalDoc' },

  // ===== 顾客端移动端（扫码点单） =====
  { path: '/m/store/:storeId', component: CustomerStore, name: 'CustomerStore' },
  { path: '/m/cart/:storeId', name: 'CustomerCart', redirect: (to) => ({ path: '/m/order/confirm', query: { ...to.query, storeId: to.params.storeId } }) }, // 批3：孤儿购物车路由合并入确认页，旧链接兼容
  { path: '/m/order/confirm', component: CustomerOrderConfirm, name: 'CustomerOrderConfirm' },
  { path: '/m/order/:orderNo', component: CustomerOrderStatus, name: 'CustomerOrderStatus' },
  { path: '/m/experience/:storeId', component: () => import('../mobile/customer/ExperienceSharePage.vue'), name: 'CustomerExperienceShare' },
  { path: '/m/experience-order/:code', component: () => import('../mobile/customer/ExperienceOrderPage.vue'), name: 'ExternalExperienceOrder' },
  ...(import.meta.env.DEV ? [{
    path: '/m/dev/experience-share',
    component: () => import('../mobile/customer/ExperienceSharePreview.vue'),
    name: 'ExperienceSharePreview',
  }] : []),
]

normalizeLegacyMobileHashUrl()

const router = createRouter({
  history: createWebHistory(),
  routes
})

// 路由守卫
router.beforeEach(async (to) => {
  // 商家端需要登录验证；状态页始终可达，以便在异常时重试或联系平台支持。
  if (to.meta.requiresAuth) {
    const token = localStorage.getItem('merchant_token')
    if (!token) {
      return { path: '/m/merchant/login', query: { redirect: to.fullPath } }
    }
    // M-B1: role from token claims only (display/entry); unknown roles
    // never default to admin. Backend remains the authorization source.
    const role = merchantMobileRole(localStorage)
    if (!role) {
      return { path: '/m/merchant/login', query: { redirect: to.fullPath } }
    }
    if (role === 'merchant_staff') {
      // Staff cannot call /subscription (not in the backend whitelist);
      // /info returns a read-only subscription summary for staff, so use
      // it to refresh the shared reactive state on every navigation.
      // M-B1 follow-up: 401/403 is an authentication failure (clear the
      // login, back to login page); network/5xx keeps the credential and
      // lands in read-only 'error' protection. Pending/paused accounts
      // are routed to Mine instead of normal business pages.
      let state
      try {
        const infoResponse = await fetchMerchantInfo()
        const merchant = infoResponse?.data?.merchant
        state = merchant
          ? setMobileMerchantSubscriptionMerchant(merchant)
          : setMobileMerchantSubscriptionError()
      } catch (error) {
        if (classifyMobileMerchantInfoError(error) === 'auth') {
          localStorage.removeItem('merchant_token')
          localStorage.removeItem('merchant_profile')
          localStorage.removeItem('merchant_current')
          setMobileMerchantSubscriptionError()
          return { path: '/m/merchant/login', query: { redirect: to.fullPath } }
        }
        state = setMobileMerchantSubscriptionError()
      }
      const decision = merchantStaffMobileRouteDecision(to.path, state)
      return decision.allowed ? true : { path: decision.redirect, query: { redirect: to.fullPath } }
    }
    if (to.meta.allowSubscriptionLanding) {
      try {
        const landingResponse = await fetchMerchantSubscription()
        setMobileMerchantSubscriptionMerchant(landingResponse?.data?.merchant || null)
      } catch {
        setMobileMerchantSubscriptionError()
      }
      return true
    }

    try {
      const response = await fetchMerchantSubscription()
      const payload = response?.data
      const merchant = payload?.merchant
      const state = setMobileMerchantSubscriptionMerchant(merchant || null)
      // Historical rejected/pending accounts: only home, mine, subscription
      // and tickets are reachable. New registrations are basic-free.
      if (merchant?.status === 'pending') {
        const pendingAllowed = ['/m/merchant/home', '/m/merchant/mine', '/m/merchant/subscription', '/m/merchant/tickets', '/m/merchant/notifications']
        if (pendingAllowed.includes(to.path)) return true
        return { path: '/m/merchant/mine', query: { redirect: to.fullPath } }
      }
      if (isZhongcaokaOnly(merchant)) {
        return zhongcaokaAllowedPaths.includes(to.path) ? true : { path: '/m/merchant/experience-share' }
      }
      if (isMerchantRouteAllowedBySubscription(state, to.meta)) return true
      return { path: '/m/merchant/subscription', query: { redirect: to.fullPath, state } }
    } catch {
      setMobileMerchantSubscriptionError()
      return { path: '/m/merchant/subscription', query: { redirect: to.fullPath, state: 'error' } }
    }
  }
  return true
})

export default router
