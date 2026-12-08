import { createRouter, createWebHistory } from 'vue-router'
import { useAuthStore } from '../stores/auth'
import { useUserAuthStore } from '../stores/userAuth'
import { useMerchantAuthStore } from '../stores/merchantAuth'
import { fetchMerchantInfo, fetchAdminSession } from '../api/modules'
import { merchantSubscriptionAccessState, isMerchantRouteAllowedBySubscription } from '../utils/merchantSubscriptionState'
import { pcMobileFallbackUrl } from '../utils/mobileEntry'
import { isMerchantStaff, merchantStaffPCAllowed } from '../utils/merchantStaff'
const AdminLayout = () => import('../layout/AdminLayout.vue')
const MerchantLayout = () => import('../layout/MerchantLayout.vue')
const UserLayout = () => import('../layout/UserLayout.vue')
const LoginView = () => import('../views/auth/LoginView.vue')
const ForgotPasswordView = () => import('../views/auth/ForgotPasswordView.vue')
const UserLoginView = () => import('../views/auth/UserLoginView.vue')
const DashboardView = () => import('../views/dashboard/DashboardView.vue')
const UsersView = () => import('../views/users/UsersView.vue')
const UserProfileView = () => import('../views/users/UserProfileView.vue')
const PackagesView = () => import('../views/packages/PackagesView.vue')
const UserPackagesView = () => import('../views/packages/UserPackagesView.vue')
const OrdersView = () => import('../views/orders/OrdersView.vue')
const OrdersAnomaliesView = () => import('../views/orders/OrdersAnomaliesView.vue')
const SubscriptionPendingView = () => import('../views/orders/subscription-revenue/SubscriptionPendingView.vue')
const SubscriptionIncomeView = () => import('../views/orders/subscription-revenue/SubscriptionIncomeView.vue')
const SubscriptionExpiringView = () => import('../views/orders/subscription-revenue/SubscriptionExpiringView.vue')
const UserOrdersView = () => import('../views/orders/UserOrdersView.vue')
const UserPayView = () => import('../views/orders/UserPayView.vue')
const PaymentReturnView = () => import('../views/orders/PaymentReturnView.vue')
const CardsView = () => import('../views/cards/CardsView.vue')
const SystemConfigView = () => import('../views/system/system-config/SystemConfigView.vue')
const SystemPatrolView = () => import('../views/system/system-config/SystemPatrolView.vue')
const SystemAiView = () => import('../views/system/system-config/SystemAiView.vue')
const SystemHealthView = () => import('../views/system/SystemHealthView.vue')
const PlatformCostExpensesView = () => import('../views/system/platform-cost/PlatformCostExpensesView.vue')
const PlatformCostAiUsageView = () => import('../views/system/platform-cost/PlatformCostAiUsageView.vue')
const PlatformCostAiBudgetView = () => import('../views/system/platform-cost/PlatformCostAiBudgetView.vue')
const PlatformCostTimeLogsView = () => import('../views/system/platform-cost/PlatformCostTimeLogsView.vue')
const PlatformCostIncomeView = () => import('../views/system/platform-cost/PlatformCostIncomeView.vue')
const PlatformCostMrrView = () => import('../views/system/platform-cost/PlatformCostMrrView.vue')
const AnnouncementsView = () => import('../views/system/AnnouncementsView.vue')
const MaintenancePlansView = () => import('../views/system/MaintenancePlansView.vue')
const MerchantAnnouncementsView = () => import('../views/merchants/MerchantAnnouncementsView.vue')
const MerchantNotificationsView = () => import('../views/merchants/MerchantNotificationsView.vue')
const AuditLogsView = () => import('../views/system/AuditLogsView.vue')
const FollowUpTodosView = () => import('../views/system/FollowUpTodosView.vue')
const AdminAccessView = () => import('../views/system/AdminAccessView.vue')
const AdminAccessRestrictedView = () => import('../views/system/AdminAccessRestrictedView.vue')
const MerchantsView = () => import('../views/merchants/MerchantsView.vue')
const GroupBuyLinksView = () => import('../views/platform/GroupBuyLinksView.vue')
const RefundReconciliationView = () => import('../views/platform/RefundReconciliationView.vue')
const RefundReviewView = () => import('../views/platform/RefundReviewView.vue')
const MerchantReviewView = () => import('../views/platform/MerchantReviewView.vue')
const SupportTicketsView = () => import('../views/platform/SupportTicketsView.vue')
const MerchantTicketsView = () => import('../views/merchants/MerchantTicketsView.vue')
const MerchantDetailView = () => import('../views/merchants/MerchantDetailView.vue')
const MerchantLoginView = () => import('../views/merchants/MerchantLoginView.vue')
const MerchantDashboardView = () => import('../views/merchants/MerchantDashboardView.vue')
const MerchantProfileView = () => import('../views/merchants/MerchantProfileView.vue')
const MerchantAIView = () => import('../views/merchants/MerchantAIView.vue')
const MerchantOpsDashboardView = () => import('../views/merchants/MerchantOpsDashboardView.vue')
const MerchantMonthlyReviewView = () => import('../views/merchants/MerchantMonthlyReviewView.vue')
const StoreOpsOverviewView = () => import('../views/platform/StoreOpsOverviewView.vue')
const PlatformMatrixView = () => import('../views/platform/PlatformMatrixView.vue')
const PlatformReportView = () => import('../views/platform/PlatformReportView.vue')
const MerchantCustomersView = () => import('../views/merchants/MerchantCustomersView.vue')
const MerchantPromotionsView = () => import('../views/merchants/MerchantPromotionsView.vue')
const MerchantPromotionCalculatorView = () => import('../views/merchants/MerchantPromotionCalculatorView.vue')
const MerchantGroupBuyView = () => import('../views/merchants/MerchantGroupBuyView.vue')
const MerchantCouponsView = () => import('../views/merchants/MerchantCouponsView.vue')
const ShareOverviewView = () => import('../views/merchants/share/ShareOverviewView.vue')
const ShareSettingsView = () => import('../views/merchants/share/ShareSettingsView.vue')
const ShareReviewView = () => import('../views/merchants/share/ShareReviewView.vue')
const MerchantStoresView = () => import('../views/merchants/MerchantStoresView.vue')
const MerchantQuickOnboardingView = () => import('../views/merchants/MerchantQuickOnboardingView.vue')
const MerchantStoreProductsView = () => import('../views/merchants/MerchantStoreProductsView.vue')
const MerchantTableBoardView = () => import('../views/merchants/MerchantTableBoardView.vue')
const MerchantOrdersView = () => import('../views/merchants/MerchantOrdersView.vue')
const MerchantOrderDetailView = () => import('../views/merchants/MerchantOrderDetailView.vue')
const MerchantFinanceView = () => import('../views/merchants/MerchantFinanceView.vue')
const MerchantPaymentSettingsView = () => import('../views/merchants/MerchantPaymentSettingsView.vue')
const MerchantSubscriptionView = () => import('../views/merchants/MerchantSubscriptionView.vue')
const MerchantRegisterView = () => import('../views/merchants/MerchantRegisterView.vue')
const CustomerStoreView = () => import('../views/customer/CustomerStoreView.vue')
const CustomerOrderSuccessView = () => import('../views/customer/CustomerOrderSuccessView.vue')
const LegalDocPage = () => import('../views/legal/LegalDocPage.vue')

const routes = [
  { path: '/', redirect: '/admin/dashboard' },
  { path: '/login', component: LoginView },
  { path: '/dashboard', redirect: '/admin/dashboard' },
  { path: '/users', redirect: '/admin/users' },
  { path: '/packages', redirect: '/admin/packages' },
  { path: '/orders', redirect: '/admin/orders' },
  { path: '/cards', redirect: '/admin/cards' },
  { path: '/system', redirect: '/admin/system' },
  {
    path: '/admin',
    component: AdminLayout,
    children: [
      { path: '', redirect: '/admin/dashboard' },
      { path: 'dashboard', component: DashboardView, meta: { title: '运营总览' } },
      { path: 'todos', component: FollowUpTodosView, meta: { title: '平台待办中心' } },
      { path: 'merchants', component: MerchantsView, meta: { title: '商家运营' } },
      { path: 'store-ops', component: StoreOpsOverviewView, meta: { title: '门店运营总览' } },
      { path: 'platform-matrix', component: PlatformMatrixView, meta: { title: '平台矩阵与内容排期' } },
      { path: 'platform-report', component: PlatformReportView, meta: { title: '平台运营日报/月报' } },
      { path: 'group-buy-links', component: GroupBuyLinksView },
      { path: 'merchants/:id', component: MerchantDetailView },
      { path: 'users', component: UsersView },
      { path: 'packages', component: PackagesView },
      { path: 'subscriptions', redirect: '/admin/subscriptions/pending' },
      { path: 'subscriptions/pending', component: SubscriptionPendingView, meta: { title: '待确认收款' } },
      { path: 'subscriptions/income', component: SubscriptionIncomeView, meta: { title: '收入记录' } },
      { path: 'subscriptions/expiring', component: SubscriptionExpiringView, meta: { title: '到期与续费' } },
      { path: 'orders', component: OrdersView, meta: { title: '订单与支付' } },
      { path: 'orders/anomalies', component: OrdersAnomaliesView, meta: { title: '异常中心' } },
      { path: 'refund-reconciliations', component: RefundReconciliationView },
      { path: 'refund-reviews', component: RefundReviewView },
      { path: 'merchant-reviews', component: MerchantReviewView },
      { path: 'support-tickets', component: SupportTicketsView },
      { path: 'cards', component: CardsView },
      { path: 'audit-logs', component: AuditLogsView },
      { path: 'system', redirect: '/admin/system/config' },
      { path: 'system/config', component: SystemConfigView, meta: { title: '系统配置' } },
      { path: 'system/patrol', component: SystemPatrolView, meta: { title: '巡检与备份' } },
      { path: 'system/ai', component: SystemAiView, meta: { title: 'AI 模块' } },
      { path: 'system/health', component: SystemHealthView, meta: { title: '系统健康' } },
      { path: 'platform-costs', redirect: '/admin/platform-costs/expenses' },
      { path: 'platform-costs/expenses', component: PlatformCostExpensesView, meta: { title: '平台支出' } },
      { path: 'platform-costs/ai-usage', component: PlatformCostAiUsageView, meta: { title: 'AI 用量与账单' } },
      { path: 'platform-costs/ai-budget', component: PlatformCostAiBudgetView, meta: { title: 'AI 预算与风控' } },
      { path: 'platform-costs/time-logs', component: PlatformCostTimeLogsView, meta: { title: '时间成本' } },
      { path: 'platform-costs/income', component: PlatformCostIncomeView, meta: { title: '收入台账' } },
      { path: 'platform-costs/mrr', component: PlatformCostMrrView, meta: { title: 'MRR 与保本' } },
      { path: 'announcements', component: AnnouncementsView },
      { path: 'maintenance-plans', component: MaintenancePlansView },
      { path: 'access', component: AdminAccessView },
      { path: 'limited-access', component: AdminAccessRestrictedView }
    ]
  },
  {
    path: '/merchant',
    children: [
      { path: 'login', component: MerchantLoginView },
      { path: 'register', component: MerchantRegisterView },
      {
        path: '',
        component: MerchantLayout,
        children: [
          { path: 'dashboard', component: MerchantDashboardView, meta: { requiresMerchantAuth: true, allowExpiredReadOnly: true, allowBasicFree: true, title: '经营总览' } },
          { path: 'promotions', component: MerchantPromotionsView, meta: { requiresMerchantAuth: true, allowExpiredReadOnly: true } },
          { path: 'promotion-calculator', component: MerchantPromotionCalculatorView, meta: { requiresMerchantAuth: true, allowExpiredReadOnly: true } },
          { path: 'group-buy', component: MerchantGroupBuyView, meta: { requiresMerchantAuth: true, allowExpiredReadOnly: true } },
          { path: 'ai', component: MerchantAIView, meta: { requiresMerchantAuth: true, title: 'AI 经营分析' } },
          { path: 'ops-dashboard', component: MerchantOpsDashboardView, meta: { requiresMerchantAuth: true, title: '经营分析' } },
          { path: 'monthly-review', component: MerchantMonthlyReviewView, meta: { requiresMerchantAuth: true, title: '月度复盘' } },
          { path: 'customers', component: MerchantCustomersView, meta: { requiresMerchantAuth: true, allowExpiredReadOnly: true, title: '顾客运营' } },
          { path: 'notifications', component: MerchantNotificationsView, meta: { requiresMerchantAuth: true, allowExpiredReadOnly: true, allowBasicFree: true, allowNoSubscription: true, title: '站内通知' } },
          { path: 'announcements', component: MerchantAnnouncementsView, meta: { requiresMerchantAuth: true, allowExpiredReadOnly: true, allowNoSubscription: true } },
          { path: 'tickets', component: MerchantTicketsView, meta: { requiresMerchantAuth: true, allowExpiredReadOnly: true, allowNoSubscription: true } },
          { path: 'share', redirect: '/merchant/share/overview', meta: { requiresMerchantAuth: true } },
          { path: 'share/overview', component: ShareOverviewView, meta: { requiresMerchantAuth: true, title: '裂变效果 · 看数' } },
          { path: 'share/settings', component: ShareSettingsView, meta: { requiresMerchantAuth: true, title: '裂变效果 · 设置' } },
          { path: 'share/review', component: ShareReviewView, meta: { requiresMerchantAuth: true, title: '裂变效果 · 复盘' } },
          { path: 'subscription', component: MerchantSubscriptionView, meta: { requiresMerchantAuth: true, allowExpiredSubscription: true } },
          { path: 'profile', component: MerchantProfileView, meta: { requiresMerchantAuth: true, allowExpiredReadOnly: true, allowBasicFree: true } },
          { path: 'stores', component: MerchantStoresView, meta: { requiresMerchantAuth: true, allowExpiredReadOnly: true, allowBasicFree: true } },
          { path: 'quick-onboarding', component: MerchantQuickOnboardingView, meta: { requiresMerchantAuth: true, allowExpiredReadOnly: true, allowBasicFree: true, title: '快速开通' } },
          { path: 'table-board', component: MerchantTableBoardView, meta: { requiresMerchantAuth: true, allowExpiredReadOnly: true, allowBasicFree: true, title: '桌台看板' } },
          { path: 'orders', component: MerchantOrdersView, meta: { requiresMerchantAuth: true, allowExpiredReadOnly: true, allowBasicFree: true, title: '订单管理' } },
          { path: 'orders/:id', component: MerchantOrderDetailView, meta: { requiresMerchantAuth: true, allowExpiredReadOnly: true, allowBasicFree: true, title: '订单详情 / 订单小票' } },
          { path: 'finance', component: MerchantFinanceView, meta: { requiresMerchantAuth: true, allowExpiredReadOnly: true } },
          { path: 'coupons', component: MerchantCouponsView, meta: { requiresMerchantAuth: true, allowExpiredReadOnly: true } },
          { path: 'payment-settings', component: MerchantPaymentSettingsView, meta: { requiresMerchantAuth: true, allowExpiredReadOnly: true, allowBasicFree: true } },
          { path: 'stores/:storeId/products', component: MerchantStoreProductsView, meta: { requiresMerchantAuth: true, allowExpiredReadOnly: true, allowBasicFree: true, title: '商品管理' } }
        ]
      }
    ]
  },
  { path: '/m/:pathMatch(.*)*', component: LoginView },
  { path: '/legal/:doc', component: LegalDocPage },
  { path: '/customer/store/:storeId', component: CustomerStoreView },
  { path: '/customer/order-success', component: CustomerOrderSuccessView },
  { path: '/customer/orders/:orderNo', component: CustomerOrderSuccessView },
  {
    path: '/portal',
    component: UserLayout,
    children: [
      { path: '', redirect: '/portal/packages' },
      { path: 'login', component: UserLoginView },
      { path: 'forgot-password', component: ForgotPasswordView },
      { path: 'packages', component: UserPackagesView },
      { path: 'pay', component: UserPayView, meta: { requiresUserAuth: true } },
      { path: 'orders', component: UserOrdersView, meta: { requiresUserAuth: true } },
      { path: 'profile', component: UserProfileView, meta: { requiresUserAuth: true } }
    ]
  },
  { path: '/payment/return', component: PaymentReturnView, meta: { requiresUserAuth: true } }
]

const router = createRouter({
  history: createWebHistory(),
  routes
})

router.beforeEach(async (to) => {
  const mobileFallback = pcMobileFallbackUrl(to.fullPath)
  if (mobileFallback) {
    window.location.replace(mobileFallback)
    return false
  }
  const adminStore = useAuthStore()
  const userStore = useUserAuthStore()
  const merchantStore = useMerchantAuthStore()

  if (to.meta.requiresUserAuth && !userStore.token) {
    return '/portal/login'
  }

  if (to.meta.requiresMerchantAuth && !merchantStore.token) {
    return { path: '/merchant/login', query: { redirect: to.fullPath } }
  }
  if (to.meta.requiresMerchantAuth && isMerchantStaff(localStorage)) {
    return merchantStaffPCAllowed(to.path) ? undefined : { path: '/merchant/orders' }
  }
  if (
    to.meta.requiresMerchantAuth &&
    !to.meta.allowExpiredSubscription
  ) {
    try {
      const res = await fetchMerchantInfo()
      const merchant = res.data?.merchant || res.data || {}
      merchantStore.setMerchant(merchant)
      // Historical rejected/pending accounts: only profile, subscription,
      // announcements and tickets are reachable. New registrations are
      // basic-free and do not enter this state.
      if (merchant.status === 'pending') {
        const pendingAllowed = ['/merchant/profile', '/merchant/subscription', '/merchant/announcements', '/merchant/tickets', '/merchant/notifications']
        if (pendingAllowed.includes(to.path)) return
        return { path: '/merchant/profile', query: { redirect: to.fullPath } }
      }
      const accessState = merchantSubscriptionAccessState(merchant)
      if (isMerchantRouteAllowedBySubscription(accessState, to.meta)) return
      return { path: '/merchant/subscription', query: { redirect: to.fullPath } }
    } catch {
      return { path: '/merchant/subscription', query: { redirect: to.fullPath } }
    }
  }

  if (to.path.startsWith('/portal')) {
    if (to.path === '/portal/login' && userStore.token) {
      return '/portal/packages'
    }
    return
  }

  if (to.path.startsWith('/merchant')) {
    if (to.path === '/merchant/login' && merchantStore.token) {
      return isMerchantStaff(localStorage) ? '/merchant/orders' : '/merchant/dashboard'
    }
    if (to.path === '/merchant/register' && merchantStore.token) {
      return '/merchant/dashboard'
    }
    return
  }

  if (to.path.startsWith('/customer')) {
    return
  }

  // Legal documents must be readable before registration/login.
  if (to.path.startsWith('/legal/')) {
    return
  }

  if (to.path !== '/login' && !adminStore.token) {
    return '/login'
  }

  if (to.path.startsWith('/admin') && adminStore.token) {
    try {
      const { data } = await fetchAdminSession()
      adminStore.setAdmin(data.admin)
    } catch (error) {
      if ([401, 403].includes(error?.response?.status)) {
        adminStore.logout()
        return '/login'
      }
    }
    const isSuperAdmin = adminStore.isSuperAdmin
    const hasAny = (...codes) => isSuperAdmin || codes.some(code => adminStore.hasPermission(code))
    const firstAllowedPath = () => {
      if (isSuperAdmin || adminStore.hasPermission('read_only')) return '/admin/dashboard'
      if (adminStore.hasPermission('operations')) return '/admin/todos'
      if (adminStore.hasPermission('finance')) return '/admin/packages'
      if (adminStore.hasPermission('system_admin')) return '/admin/audit-logs'
      return '/admin/limited-access'
    }
    let allowed = false
    if (to.path === '/admin/limited-access') allowed = true
    else if (to.path === '/admin/access') allowed = isSuperAdmin
    else if (/^\/admin\/platform-costs(\/|$)/.test(to.path)) allowed = isSuperAdmin
    else if (to.path === '/admin/announcements' || to.path === '/admin/maintenance-plans') allowed = isSuperAdmin
    else if (to.path === '/admin/refund-reviews') allowed = isSuperAdmin
    else if (to.path === '/admin/merchant-reviews') allowed = isSuperAdmin
    else if (to.path === '/admin/support-tickets') allowed = isSuperAdmin
    else if (['/admin/store-ops', '/admin/platform-matrix', '/admin/platform-report'].includes(to.path)) allowed = isSuperAdmin
    else if (to.path === '/admin/dashboard') allowed = hasAny('read_only')
    else if (to.path === '/admin/todos') allowed = hasAny('operations')
    else if (/^\/admin\/(merchants|group-buy-links|users)(\/|$)/.test(to.path)) allowed = hasAny('read_only', 'operations')
    else if (/^\/admin\/(packages|subscriptions|orders|refund-reconciliations|cards)(\/|$)/.test(to.path)) allowed = hasAny('finance')
    else if (/^\/admin\/(audit-logs|system)(\/|$)/.test(to.path)) allowed = hasAny('system_admin')
    if (!allowed) return firstAllowedPath()
  }

  if (to.path === '/login' && adminStore.token) {
    if (adminStore.isSuperAdmin || adminStore.hasPermission('read_only')) return '/admin/dashboard'
    if (adminStore.hasPermission('operations')) return '/admin/todos'
    if (adminStore.hasPermission('finance')) return '/admin/packages'
    if (adminStore.hasPermission('system_admin')) return '/admin/audit-logs'
    return '/admin/limited-access'
  }
})

export default router
