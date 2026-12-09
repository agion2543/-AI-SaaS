<template>
  <div class="merchant-layout" :class="{ 'merchant-layout--collapsed': collapsed, 'merchant-layout--mobile-menu-open': mobileMenuOpen }">
    <button v-if="mobileMenuOpen" type="button" class="mobile-menu-backdrop" aria-label="关闭菜单" @click="mobileMenuOpen = false"></button>
    <aside class="merchant-sidebar">
      <div class="merchant-brand">
        <div class="merchant-brand-title">商擎</div>
        <div class="merchant-brand-subtitle">{{ text.subtitle }}</div>
      </div>
      <div class="brand-mark" aria-hidden="true">商</div>

      <el-menu
        router
        mode="vertical"
        :collapse="collapsed && !isNarrow"
        :default-active="activeMenuPath"
        class="merchant-menu"
        @select="mobileMenuOpen = false"
        popper-class="layout-menu-popper"
        background-color="transparent"
        text-color="#cfe4ef"
        active-text-color="#ffffff"
      >
        <div class="menu-section">{{ text.sectionOrders }}</div>
        <el-menu-item index="/merchant/table-board" :disabled="navigationLocked"><el-icon class="menu-icon"><Grid /></el-icon><span>{{ text.tableBoard }}</span></el-menu-item>
        <el-menu-item index="/merchant/orders" :disabled="navigationLocked"><el-icon class="menu-icon"><List /></el-icon><span>{{ text.orders }}</span><span v-if="orderAlertBadgeText" class="order-alert-badge" data-testid="merchant-order-alert-badge">{{ orderAlertBadgeText }}</span></el-menu-item>
        <el-menu-item v-if="!isStaff" index="/merchant/finance" :disabled="navigationLocked"><el-icon class="menu-icon"><Wallet /></el-icon><span>{{ text.finance }}</span><span v-if="basicFree" class="growth-badge">增长版</span></el-menu-item>
        <div v-if="!isStaff" class="menu-section">{{ text.sectionStores }}</div>
        <el-menu-item v-if="!isStaff" index="/merchant/stores" :disabled="navigationLocked"><el-icon class="menu-icon"><Shop /></el-icon><span>{{ text.stores }}</span></el-menu-item>
        <el-menu-item v-if="!isStaff" index="/merchant/quick-onboarding" :disabled="navigationLocked"><el-icon class="menu-icon"><Tools /></el-icon><span>{{ text.quickOnboarding }}</span></el-menu-item>
        <div v-if="!isStaff" class="menu-section">{{ text.sectionActivity }}</div>
        <el-menu-item v-if="!isStaff" index="/merchant/dashboard" :disabled="navigationLocked"><el-icon class="menu-icon"><Odometer /></el-icon><span>{{ text.dashboard }}</span></el-menu-item>
        <el-menu-item v-if="!isStaff" index="/merchant/ops-dashboard" :disabled="navigationLocked || subscriptionExpired"><el-icon class="menu-icon"><DataBoard /></el-icon><span>{{ text.opsDashboard }}</span><span v-if="basicFree" class="growth-badge">增长版</span></el-menu-item>
        <el-menu-item v-if="!isStaff" index="/merchant/customers" :disabled="navigationLocked"><el-icon class="menu-icon"><User /></el-icon><span>{{ text.customers }}</span><span v-if="basicFree" class="growth-badge">增长版</span></el-menu-item>
        <el-menu-item v-if="!isStaff" index="/merchant/ai" :disabled="navigationLocked || subscriptionExpired"><el-icon class="menu-icon"><DataAnalysis /></el-icon><span>{{ text.ai }}</span><span v-if="basicFree" class="growth-badge">增长版</span></el-menu-item>
        <el-menu-item v-if="!isStaff" index="/merchant/promotions" :disabled="navigationLocked"><el-icon class="menu-icon"><Promotion /></el-icon><span>{{ text.promotions }}</span><span v-if="basicFree" class="growth-badge">增长版</span></el-menu-item>
        <el-menu-item v-if="!isStaff" index="/merchant/share" :disabled="navigationLocked || subscriptionExpired"><el-icon class="menu-icon"><Share /></el-icon><span>{{ text.share }}</span><span v-if="basicFree" class="growth-badge">增长版</span></el-menu-item>
        <el-menu-item index="/merchant/coupons" :disabled="navigationLocked"><el-icon class="menu-icon"><Discount /></el-icon><span>{{ text.coupons }}</span><span v-if="basicFree" class="growth-badge">增长版</span></el-menu-item>
        <el-sub-menu v-if="!isStaff" index="merchant-tools">
          <template #title><el-icon class="menu-icon"><Tools /></el-icon><span>{{ text.tools }}</span></template>
          <el-menu-item index="/merchant/promotion-calculator" :disabled="navigationLocked">{{ text.promotionCalculator }}<span v-if="basicFree" class="growth-badge">增长版</span></el-menu-item>
          <el-menu-item index="/merchant/group-buy" :disabled="navigationLocked">{{ text.groupBuy }}<span v-if="basicFree" class="growth-badge">增长版</span></el-menu-item>
        </el-sub-menu>
        <el-sub-menu v-if="!isStaff" index="merchant-service">
          <template #title><el-icon class="menu-icon"><Service /></el-icon><span>{{ text.service }}</span></template>
          <el-menu-item index="/merchant/announcements">{{ text.announcements }}</el-menu-item>
          <el-menu-item index="/merchant/tickets">{{ text.tickets }}</el-menu-item>
          <el-menu-item index="/merchant/payment-settings" :disabled="navigationLocked">{{ text.paymentSettings }}</el-menu-item>
          <el-menu-item index="/merchant/profile" :disabled="subscriptionPaused">{{ text.profile }}</el-menu-item>
        </el-sub-menu>
        <div v-if="!isStaff" class="menu-section">{{ text.sectionSubscription }}</div>
        <el-menu-item v-if="!isStaff" index="/merchant/subscription"><el-icon class="menu-icon"><Coin /></el-icon><span>{{ text.subscription }}</span></el-menu-item>
      </el-menu>

      <div class="sidebar-settings" :data-order-alert-total="orderAlertTotal" :data-order-alert-sound-count="orderAlertSoundPlayCount">
        <button type="button" class="settings-entry" aria-label="打开设置" title="设置" @click="settingsOpen = true">
          <el-icon><Setting /></el-icon><span class="settings-entry-label">设置</span>
        </button>
      </div>
      <div v-if="navigationLocked" class="subscription-lock">
        {{ isPendingOnboarding ? text.pendingLockTip : text.lockTip }}
      </div>
    </aside>

    <main class="merchant-main">
      <header class="merchant-header">
        <button
          type="button"
          class="shell-collapse-btn"
          :aria-label="isNarrow ? (mobileMenuOpen ? '关闭菜单' : '打开菜单') : (collapsed ? '展开侧边栏' : '收起侧边栏')"
          :title="isNarrow ? '菜单' : (collapsed ? '展开侧边栏' : '收起侧边栏')"
          @click="toggleSidebar"
        >
          <el-icon><component :is="isNarrow ? Menu : (collapsed ? Expand : Fold)" /></el-icon>
        </button>
        <div class="header-text">
          <div class="merchant-title">{{ text.title }}</div>
          <div class="merchant-subtitle">{{ text.description }}</div>
        </div>
        <button type="button" class="notification-entry" aria-label="站内通知" @click="router.push('/merchant/notifications')"><el-icon><Bell /></el-icon><span v-if="notificationBadge" class="notification-badge">{{ notificationBadge }}</span></button>
        <el-button type="primary" plain @click="logout">{{ text.logout }}</el-button>
      </header>

      <section class="merchant-content">
        <el-alert
          v-if="maintenanceNotice"
          class="maintenance-notice"
          type="warning"
          show-icon
          :closable="false"
          :title="maintenanceNotice.title"
          :description="maintenanceNoticeDescription"
        />
        <el-alert
          v-if="orderAlertConnectionError && !navigationLocked"
          type="warning"
          show-icon
          :closable="false"
          :title="orderAlertConnectionError"
        >
          <template #default><el-button size="small" plain @click="refreshOrderAlerts">立即重试</el-button></template>
        </el-alert>
        <button
          v-if="orderAlertTotal > 0 && !navigationLocked && route.path !== '/merchant/dashboard'"
          type="button"
          class="order-alert-banner"
          data-testid="merchant-order-alert-banner"
          @click="openLatestOrderAlert"
        >
          <strong>待处理订单 {{ orderAlertTotal }} 单</strong>
          <span>{{ orderAlertText }}</span>
        </button>
        <el-alert
          v-if="basicFree && route.path !== '/merchant/subscription' && route.path !== '/merchant/dashboard'"
          type="success"
          show-icon
          :closable="false"
          title="基础免费版已开通：门店、商品、桌台、订单和近30天基础数据可直接使用；顾客、活动、AI/经营看板、裂变、团购和深度财务属于增长版。"
        />
        <div v-if="renewalHook && route.path !== '/merchant/subscription'" class="renewal-hook" data-testid="renewal-hook" role="status">
          <div><strong>{{ renewalHook.title }}</strong><span>{{ renewalHook.text }}</span></div>
          <el-button size="small" type="primary" plain @click="openRenewalHook">查看续费</el-button>
          <button type="button" aria-label="关闭续费提示" @click="closeRenewalHook">×</button>
        </div>
        <el-alert
          v-if="subscriptionExpired && !renewalHook && route.path !== '/merchant/subscription'"
          type="warning"
          show-icon
          :closable="false"
          :title="expiredMerchantReadOnlyNotice"
        />
        <div v-if="subscriptionPaused && route.path !== '/merchant/subscription' && !route.meta.allowNoSubscription" class="pause-lock-screen">
          <h2>商家业务已被平台安全暂停</h2>
          <p>暂停期间不能查看或操作经营数据。请前往订阅页查看状态及恢复方式。</p>
          <el-button type="primary" @click="router.push('/merchant/subscription')">查看订阅状态与恢复入口</el-button>
        </div>
        <router-view v-else :key="routeViewKey" />
      </section>
    </main>
    <LegalReconsentGate v-if="!isStaff" />
    <el-drawer v-model="settingsOpen" title="设置" direction="rtl" size="min(360px,100vw)" class="merchant-settings-drawer">
      <section class="settings-group">
        <h3>订单提醒</h3>
        <div class="settings-row">
          <div><strong>订单提示音</strong><p>页面打开时，新待处理订单播放提示音；非系统推送</p></div>
          <el-switch :model-value="orderAlertSoundEnabled" aria-label="商家全局订单提示音开关" @change="setOrderAlertSoundEnabled" />
        </div>
        <div class="settings-row">
          <div><strong>浏览器通知</strong><p>{{ notificationLabel }}</p></div>
          <el-button plain size="small" @click="enableBrowserNotification">开启</el-button>
        </div>
      </section>
      <section v-if="!isStaff" class="settings-group">
        <h3>店铺与收款</h3>
        <button type="button" class="settings-link" @click="goSettings('/merchant/payment-settings')">收款设置<span>›</span></button>
        <button type="button" class="settings-link" @click="goSettings('/merchant/profile')">商家信息<span>›</span></button>
        <button type="button" class="settings-link" @click="goSettings('/merchant/quick-onboarding')">快速开通<span>›</span></button>
      </section>
      <section v-if="staffDrawerAccess.visible" class="settings-group">
        <h3>店员账号</h3>
        <p class="settings-note">店员只能处理订单、桌台与核销，用手机号和初始密码登录；看不到财务、顾客名单和订阅状态。</p>
        <div v-for="staff in staffList" :key="staff.id" class="settings-row">
          <div><strong>{{ staff.display_name }}</strong><p>{{ staff.phone }} · {{ staff.status === 'active' ? '启用中' : '已停用' }}</p></div>
          <div class="staff-actions">
            <el-button plain size="small" @click="resetStaff(staff)">重置密码</el-button>
            <el-button plain size="small" :type="staff.status === 'active' ? 'danger' : 'success'" @click="toggleStaff(staff)">{{ staff.status === 'active' ? '停用' : '启用' }}</el-button>
          </div>
        </div>
        <p v-if="staffLoaded && !staffList.length" class="settings-note">暂无店员</p>
        <el-form :model="staffForm" label-position="top" class="staff-form" @submit.prevent="createStaff">
          <el-form-item label="店员姓名"><el-input v-model="staffForm.display_name" placeholder="店员姓名" /></el-form-item>
          <el-form-item label="手机号"><el-input v-model="staffForm.phone" maxlength="11" placeholder="11位手机号" /></el-form-item>
          <el-form-item label="初始密码"><el-input v-model="staffForm.password" type="password" show-password autocomplete="new-password" placeholder="至少6位" /></el-form-item>
          <el-button type="primary" native-type="submit" :loading="staffCreating">新建店员</el-button>
        </el-form>
      </section>
      <section v-if="!isStaff" class="settings-group">
        <h3>服务</h3>
        <button type="button" class="settings-link" @click="goSettings('/merchant/announcements')">平台公告<span>›</span></button>
        <button type="button" class="settings-link" @click="goSettings('/merchant/tickets')">我的工单<span>›</span></button>
        <button type="button" class="settings-link" @click="goSettings('/merchant/subscription')">订阅状态 / 升级<span>›</span></button>
      </section>
    </el-drawer>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  Coin,
  DataAnalysis,
  DataBoard,
  Discount,
  Expand,
  Fold,
  Grid,
  List,
  Menu,
  Odometer,
  Promotion,
  Service,
  Setting,
  Share,
  Shop,
  Tools,
  User,
  Wallet,
  Bell
} from '@element-plus/icons-vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { fetchMerchantInfo, fetchMerchantMaintenanceNotice, fetchMerchantNotifications, fetchMerchantStaff, createMerchantStaff, updateMerchantStaffStatus, resetMerchantStaffPassword, recordMerchantAnalyticsEvent } from '../api/modules'
import { useMerchantAuthStore } from '../stores/merchantAuth'
import { expiredMerchantReadOnlyNotice, merchantSubscriptionAccessState } from '../utils/merchantSubscriptionState'
import { getMerchantPcActivePath } from '../utils/navigation'
import { shouldPollMerchantOrderAlerts } from '../utils/merchantOrderAlerts'
import { useMerchantOrderAlerts } from '../utils/useMerchantOrderAlerts'
import { isMerchantStaff, loadMerchantStaffIfAllowed, merchantStaffDrawerAccess, toggleMerchantStaffStatusWithConfirmation } from '../utils/merchantStaff'
import { merchantNotificationBadge, unreadMerchantNotificationCount } from '../utils/merchantNotifications'
import LegalReconsentGate from '../components/LegalReconsentGate.vue'
import { renewalHookFromMerchant, hookDismissedRecently, dismissGrowthHook } from '../utils/growthHook'

const text = {
  subtitle: '商家经营工作台',
  sectionOrders: '订单',
  sectionStores: '门店与商品',
  sectionActivity: '经营与营销',
  sectionSubscription: '订阅',
  tools: '经营工具',
  service: '服务与设置',
  dashboard: '经营概览',
  stores: '门店管理',
  quickOnboarding: '快速开通',
  tableBoard: '桌台看板',
  orders: '订单管理',
  finance: '财务对账',
  promotions: '优惠活动',
  promotionCalculator: '促销测算',
  groupBuy: '外部团购跳转入口',
  coupons: '券包 / 核销',
  ai: 'AI 营销助手',
  opsDashboard: '经营分析',
  customers: '顾客列表',
  announcements: '平台公告',
  tickets: '我的工单',
  share: '裂变效果报告',
  subscription: '订阅状态 / 升级',
  paymentSettings: '收款设置',
  profile: '商家信息',
  lockTip: '平台已暂停商家业务权限，请查看订阅状态和恢复方式',
  pendingLockTip: '历史待处理账号需平台处置后才能营业',
  title: '商家工作台',
  description: '查看商家信息与后续经营能力的统一入口',
  logout: '退出登录'
}

const router = useRouter()
const route = useRoute()
const authStore = useMerchantAuthStore()
const isStaff = isMerchantStaff(window.localStorage)
// A-3 fix: initialise from the merchant info the route guard already
// fetched into authStore, so an expired admin is known-expired on first
// render instead of racing the async refresh below with an empty state.
const merchant = ref(authStore.merchant || {})
const subscriptionConfirmed = ref(Boolean(authStore.merchant && Object.keys(authStore.merchant).length))
const maintenanceNotice = ref(null)
const notificationUnread = ref(0)
const notificationBadge = computed(() => merchantNotificationBadge(notificationUnread.value))
let maintenanceNoticeTimer
const subscriptionState = computed(() => merchantSubscriptionAccessState(merchant.value))
const subscriptionExpired = computed(() => subscriptionState.value === 'expired')
const staffDrawerAccess = computed(() => merchantStaffDrawerAccess({ isStaff, merchant: merchant.value, subscriptionConfirmed: subscriptionConfirmed.value }))
const basicFree = computed(() => subscriptionState.value === 'free')
const subscriptionPaused = computed(() => subscriptionState.value === 'paused')
const renewalDismissed = ref(false)
const renewalHook = computed(() => { const hook = !isStaff ? renewalHookFromMerchant(merchant.value) : null; return hook && !renewalDismissed.value && !hookDismissedRecently(window.localStorage, hook.source, Date.now(), 3) ? hook : null })
const openRenewalHook = () => { if (renewalHook.value) recordMerchantAnalyticsEvent('hook_click', renewalHook.value.source); router.push({ path: '/merchant/subscription', query: { source: renewalHook.value?.source || 'renewal_expired' } }) }
const closeRenewalHook = () => { if (!renewalHook.value) return; dismissGrowthHook(window.localStorage, renewalHook.value.source); recordMerchantAnalyticsEvent('hook_dismiss', renewalHook.value.source); renewalDismissed.value = true }
const isPendingOnboarding = computed(() => merchant.value?.status === 'pending')
const navigationLocked = computed(() => subscriptionPaused.value || isPendingOnboarding.value)
const orderAlertsEnabled = computed(() => shouldPollMerchantOrderAlerts({
  hasToken: Boolean(authStore.token),
  accessState: isStaff ? 'free' : subscriptionState.value,
  pendingOnboarding: isPendingOnboarding.value
}))
const {
  total: orderAlertTotal,
  badgeText: orderAlertBadgeText,
  alertText: orderAlertText,
  latestAlert: latestOrderAlert,
  soundEnabled: orderAlertSoundEnabled,
  soundPlayCount: orderAlertSoundPlayCount,
  connectionError: orderAlertConnectionError,
  refresh: refreshOrderAlerts,
  setSoundEnabled: setOrderAlertSoundEnabled
} = useMerchantOrderAlerts({
  enabled: orderAlertsEnabled,
  expired: subscriptionExpired,
  suppressSound: computed(() => route.path === '/merchant/table-board')
})
const openLatestOrderAlert = () => {
  if (latestOrderAlert.value?.id) router.push(`/merchant/orders/${latestOrderAlert.value.id}`)
  else router.push('/merchant/orders')
}
const routeViewKey = computed(() => route.fullPath)
const activeMenuPath = computed(() => getMerchantPcActivePath(route.path))
const maintenanceNoticeDescription = computed(() => {
  const notice = maintenanceNotice.value
  if (!notice) return ''
  return `维护窗口（北京时间）：${notice.window_start.replace('T', ' ')} 至 ${notice.window_end.replace('T', ' ')}。可能影响：${notice.expected_impact} 商家准备事项：${notice.preparation}`
})
const mobileMenuOpen = ref(false)
const settingsOpen = ref(false)
const notificationPermission = ref(typeof Notification === 'undefined' ? 'unsupported' : Notification.permission)
const notificationLabel = computed(() => notificationPermission.value === 'granted' ? '已开启，页面打开时提醒新订单' : notificationPermission.value === 'denied' ? '已被浏览器阻止，请在浏览器站点设置中允许' : notificationPermission.value === 'unsupported' ? '当前浏览器不支持通知' : '未开启，开启后页面打开时提醒新订单')
const enableBrowserNotification = async () => { if (typeof Notification === 'undefined') return; notificationPermission.value = await Notification.requestPermission() }
const goSettings = (path) => { settingsOpen.value = false; mobileMenuOpen.value = false; router.push(path) }
const staffList = ref([])
const staffLoaded = ref(false)
const staffCreating = ref(false)
const staffForm = ref({ display_name: '', phone: '', password: '' })
const loadStaff = async () => {
  if (!staffDrawerAccess.value.canLoad) return
  try {
    const result = await loadMerchantStaffIfAllowed({ access: staffDrawerAccess.value, fetchStaff: fetchMerchantStaff })
    if (result.loaded) staffList.value = result.staff
  } catch { staffList.value = [] } finally { staffLoaded.value = true }
}
const createStaff = async () => {
  if (staffCreating.value) return
  staffCreating.value = true
  try {
    await createMerchantStaff(staffForm.value)
    ElMessage.success('店员已创建')
    staffForm.value = { display_name: '', phone: '', password: '' }
    await loadStaff()
  } catch (e) { ElMessage.error(e.response?.data?.message || '创建失败') } finally { staffCreating.value = false }
}
const toggleStaff = async (staff) => {
  try {
    const result = await toggleMerchantStaffStatusWithConfirmation({
      staff,
      confirmDisable: (row) => ElMessageBox.confirm(`停用后，${row.display_name} 将无法登录商家端。确定停用该店员账号吗？`, '停用店员账号', { type: 'warning', confirmButtonText: '确定停用', cancelButtonText: '取消' }),
      updateStatus: updateMerchantStaffStatus
    })
    if (!result.changed) return
    ElMessage.success(staff.status === 'active' ? '店员已停用' : '店员已启用')
    await loadStaff()
  } catch (e) { ElMessage.error(e.response?.data?.message || '操作失败') }
}
const resetStaff = async (staff) => {
  try {
    const { value } = await ElMessageBox.prompt('请输入新密码（至少6位）', '重置店员密码', { inputType: 'password', inputValidator: (v) => (v && v.length >= 6) || '密码至少6位' })
    await resetMerchantStaffPassword(staff.id, value)
    ElMessage.success('密码已重置')
  } catch (e) { if (e !== 'cancel' && e !== 'close') ElMessage.error(e.response?.data?.message || '重置失败') }
}
watch(settingsOpen, (open) => { if (open) loadStaff() })
watch(() => staffDrawerAccess.value.canLoad, (canLoad) => { if (canLoad && settingsOpen.value && !staffLoaded.value) loadStaff() })
// Guard re-fetches merchant info on every navigation; keep layout state in
// sync so a newly-expired admin cannot open the drawer on stale state.
watch(() => authStore.merchant, (value) => {
  if (value && Object.keys(value).length) {
    merchant.value = value
    subscriptionConfirmed.value = true
  }
})
/* 外壳收起：组件内状态，不持久化；窄屏（≤960px）下侧栏变顶栏，收起不生效。
   图标只放顶级菜单项与二级菜单标题：收起态子项进弹出层显示全文，展开态
   沿用原缩进排版；announcements/tickets 两项保持原样（测试钉住其写法）。 */
const collapsed = ref(false)
const isNarrow = ref(false)
const updateNavigationMode = () => {
  isNarrow.value = window.matchMedia('(max-width: 960px)').matches
  if (isNarrow.value) collapsed.value = false
  else mobileMenuOpen.value = false
}
const toggleSidebar = () => {
  if (isNarrow.value) mobileMenuOpen.value = !mobileMenuOpen.value
  else collapsed.value = !collapsed.value
}

const refreshSubscriptionState = async () => {
  if (!authStore.token) {
    merchant.value = {}
    subscriptionConfirmed.value = false
    return
  }
  try {
    const res = await fetchMerchantInfo()
    merchant.value = res.data?.merchant || res.data || {}
    subscriptionConfirmed.value = Boolean(Object.keys(merchant.value).length)
    authStore.setMerchant(merchant.value)
    const hook = !isStaff ? renewalHookFromMerchant(merchant.value) : null
    if (hook && !hookDismissedRecently(window.localStorage, hook.source, Date.now(), 3)) recordMerchantAnalyticsEvent('hook_impression', hook.source)
  } catch {
    merchant.value = {}
    subscriptionConfirmed.value = false
  }
}

const refreshMaintenanceNotice = async () => {
  try {
    const res = await fetchMerchantMaintenanceNotice()
    maintenanceNotice.value = res.data?.notice || null
  } catch {
    // 不让公告请求故障影响商家日常操作；保留已展示的上一条公告。
  }
}

const logout = () => {
  authStore.logout()
  router.push('/merchant/login')
}

const refreshNotifications = async () => { try { const res = await fetchMerchantNotifications(); notificationUnread.value = route.path === '/merchant/notifications' ? 0 : unreadMerchantNotificationCount(res.data?.items || [], window.localStorage) } catch {} }
watch(() => route.fullPath, () => { refreshSubscriptionState(); refreshNotifications() })
onMounted(() => {
  updateNavigationMode()
  window.addEventListener('resize', updateNavigationMode, { passive: true })
  refreshSubscriptionState()
  refreshMaintenanceNotice()
  refreshNotifications()
  maintenanceNoticeTimer = window.setInterval(refreshMaintenanceNotice, 5 * 60 * 1000)
})
onBeforeUnmount(() => {
  window.removeEventListener('resize', updateNavigationMode)
  window.clearInterval(maintenanceNoticeTimer)
})
</script>

<style scoped>
/* PC 视觉收敛批·外壳对齐：ProLayout side 模式转译——侧边栏 256px（收起 64px
   只留图标）、顶栏 48px、侧边栏满高、只滚动内容区、内容区 1440px 居中。
   去 AI 味：外壳渐变、发光、彩色阴影全部去掉，改纯色；选中项纯色高亮。 */
.merchant-layout {
  display: flex;
  height: 100vh;
  overflow: hidden;
  background: var(--bg);
}

.merchant-sidebar {
  display: flex;
  flex-direction: column;
  flex: none;
  width: 256px;
  height: 100vh;
  overflow-x: hidden;
  overflow: hidden;
  padding: 20px 12px 12px;
  background: #0f2747;
  color: #fff;
  border-right: 1px solid rgba(148, 163, 184, 0.12);
  transition: width 150ms var(--motion-ease);
}

.merchant-layout--collapsed .merchant-sidebar {
  width: 64px;
  padding-left: 0;
  padding-right: 0;
}

.merchant-brand {
  padding: 8px 12px 16px;
}

.merchant-brand-title {
  font-size: 20px;
  font-weight: 600;
  letter-spacing: -0.02em;
}

.merchant-brand-subtitle {
  margin-top: 8px;
  font-size: 12px;
  color: #9ec5d8;
}

.brand-mark {
  display: none;
}

.merchant-layout--collapsed .merchant-brand {
  display: none;
}

.merchant-layout--collapsed .brand-mark {
  display: grid;
  place-items: center;
  width: 32px;
  height: 32px;
  margin: 8px auto 16px;
  border-radius: 8px;
  background: var(--brand);
  color: #fff;
  font-size: 16px;
  font-weight: 600;
}

.merchant-menu{border:none;flex:1;min-height:0;overflow-y:auto;overflow-x:hidden}
.sidebar-settings{flex:none;margin-top:8px;padding-top:8px;border-top:1px solid rgba(148,163,184,.18)}.settings-entry{display:flex;align-items:center;gap:12px;width:100%;height:44px;padding:0 12px;border:0;border-radius:8px;background:transparent;color:#cfe4ef;font-size:14px;cursor:pointer}.settings-entry:hover{background:rgba(37,99,235,.18);color:#fff}.settings-entry .el-icon{font-size:18px}.merchant-layout--collapsed .settings-entry{justify-content:center;padding:0}.merchant-layout--collapsed .settings-entry-label{display:none}.settings-group{padding:4px 0 18px}.settings-group h3{margin:0 0 8px;font-size:13px;color:#64748b}.settings-row{display:flex;align-items:center;justify-content:space-between;gap:16px;padding:12px 0;border-bottom:1px solid #eef2f7}.settings-row strong{font-size:14px}.settings-row p{margin:4px 0 0;color:#64748b;font-size:12px;line-height:1.5}.settings-link{display:flex;justify-content:space-between;width:100%;padding:13px 0;border:0;border-bottom:1px solid #eef2f7;background:#fff;color:#0f172a;font-size:14px;text-align:left;cursor:pointer}.settings-link span{color:#94a3b8}.settings-note{margin:0 0 8px;color:#64748b;font-size:12px;line-height:1.5}.staff-actions{display:flex;gap:6px;flex:none}.staff-form{margin-top:12px}.staff-form .el-form-item{margin-bottom:10px}

.merchant-menu :deep(.el-menu-item),
.merchant-menu :deep(.el-sub-menu__title) {
  height: 44px;
  margin: 4px 0;
  border-radius: 8px;
  font-size: 14px;
  font-weight: 500;
  gap: 12px;
}

.merchant-menu :deep(.el-menu-item:hover) {
  background: rgba(37, 99, 235, 0.18);
  color: #ffffff !important;
}

.merchant-menu :deep(.el-menu-item.is-active) {
  background: var(--brand);
  color: #ffffff !important;
}

.merchant-menu :deep(.el-sub-menu__title:hover) {
  background: rgba(37, 99, 235, 0.18);
  color: #ffffff !important;
}

.merchant-menu :deep(.el-sub-menu.is-active > .el-sub-menu__title) {
  background: var(--brand);
  color: #ffffff !important;
}

.merchant-menu :deep(.el-menu-item.is-disabled) {
  cursor: not-allowed;
  opacity: 0.38;
  background: transparent !important;
}

.merchant-menu :deep(.menu-icon) {
  flex: none;
  font-size: 18px;
}

.merchant-layout--collapsed .merchant-menu :deep(.el-menu-item),
.merchant-layout--collapsed .merchant-menu :deep(.el-sub-menu__title) {
  justify-content: center;
  padding-left: 0 !important;
  padding-right: 0 !important;
}

.subscription-lock {
  margin: 16px 12px 0;
  padding: 12px;
  border: 1px solid rgba(125, 211, 252, 0.22);
  border-radius: 12px;
  background: rgba(14, 165, 233, 0.1);
  color: #d7eef8;
  font-size: 13px;
  line-height: 1.6;
}

.merchant-layout--collapsed .subscription-lock {
  display: none;
}

.pause-lock-screen {
  display: grid;
  justify-items: start;
  gap: 12px;
  padding: 28px;
  border: 1px solid #fecaca;
  border-radius: 20px;
  background: #fff7f7;
  color: #7f1d1d;
}

.pause-lock-screen h2,
.pause-lock-screen p {
  margin: 0;
}

.pause-lock-screen p {
  color: #7f1d1d;
  line-height: 1.6;
}

.menu-section {
  margin: 16px 12px 8px;
  color: #79aabd;
  font-size: 12px;
  font-weight: 600;
  letter-spacing: 0.12em;
}

.merchant-layout--collapsed .menu-section {
  display: none;
}

.merchant-main {
  flex: 1;
  min-width: 0;
  height: 100vh;
  display: flex;
  flex-direction: column;
}

.merchant-header {
  flex: none;
  display: flex;
  align-items: center;
  gap: 12px;
  height: 44px;
  padding: 0 16px;
  background: #fff;
  border-bottom: 1px solid var(--border);
}

.header-text {
  flex: 1;
  min-width: 0;
}

.merchant-title {
  font-size: 16px;
  font-weight: 600;
  line-height: 1.25;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.merchant-subtitle {
  margin-top: 4px;
  color: var(--muted);
  font-size: 12px;
  line-height: 1.25;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.order-alert-badge {
  display: inline-grid;
  place-items: center;
  min-width: 20px;
  height: 20px;
  margin-left: auto;
  padding: 0 6px;
  border-radius: 999px;
  background: #dc2626;
  color: #fff;
  font-size: 12px;
  font-weight: 700;
  line-height: 1;
}

.order-alert-sound {
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--muted);
  font-size: 13px;
  white-space: nowrap;
}

.order-alert-banner {
  display: flex;
  align-items: center;
  gap: 12px;
  width: 100%;
  padding: 12px 16px;
  border: 1px solid #fecaca;
  border-radius: 12px;
  background: #fff1f2;
  color: #991b1b;
  text-align: left;
  cursor: pointer;
}

.order-alert-banner strong {
  flex: none;
  font-size: 15px;
}

.order-alert-banner span {
  line-height: 1.5;
}

.merchant-content {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  align-content: start;
  gap: 20px;
  width: 100%;
  max-width: 1440px;
  margin: 0 auto;
  padding: 20px 24px 32px;
}

@media (max-width: 960px) {
  .merchant-layout { display: block; height: auto; min-height: 100dvh; overflow-x: hidden; }
  .mobile-menu-backdrop { position: fixed; inset: 0; z-index: 1000; border: 0; background: rgba(15,23,42,.45); }
  .merchant-sidebar { position: fixed; inset: 0 auto 0 0; z-index: 1001; width: min(84vw,320px); height: 100dvh; padding: 20px 12px 16px; visibility: hidden; transform: translateX(-105%); transition: transform 180ms var(--motion-ease), visibility 180ms; box-shadow: 16px 0 40px rgba(15,23,42,.24); }
  .merchant-layout--mobile-menu-open .merchant-sidebar { visibility: visible; transform: translateX(0); }
  .merchant-main { display: block; height: auto; min-width: 0; }
  .merchant-header { position: sticky; top: 0; z-index: 100; height: auto; min-height: 52px; flex-wrap: wrap; padding: 8px 12px; }
  .merchant-title { font-size: 15px; }
  .order-alert-sound { margin-left: auto; }
  .merchant-content { overflow: visible; width: 100%; padding: 14px 12px 24px; gap: 14px; }
  .order-alert-banner { align-items: flex-start; flex-wrap: wrap; }
}
.growth-badge{margin-left:auto;padding:1px 6px;border:1px solid rgba(147,197,253,.65);border-radius:999px;color:#bfdbfe;font-size:11px;line-height:18px;white-space:nowrap}
.renewal-hook{display:flex;align-items:center;gap:10px;margin-bottom:12px;padding:10px 12px;border:1px solid #fde68a;border-radius:12px;background:#fffbeb;color:#92400e}.renewal-hook div{flex:1;display:grid;gap:2px}.renewal-hook span{font-size:12px}.renewal-hook>button{border:0;background:transparent;font-size:18px;color:#64748b;cursor:pointer}
</style>

<style scoped>.notification-entry{position:relative;display:grid;place-items:center;width:36px;height:36px;margin-left:auto;border:1px solid #dbeafe;border-radius:10px;background:#fff;color:#2563eb;cursor:pointer}.notification-badge{position:absolute;top:-6px;right:-6px;min-width:18px;height:18px;padding:0 4px;border-radius:999px;background:#dc2626;color:#fff;font-size:11px;line-height:18px;text-align:center}</style>
