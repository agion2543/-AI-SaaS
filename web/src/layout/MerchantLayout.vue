<template>
  <div class="merchant-layout" :class="{ 'merchant-layout--collapsed': collapsed }">
    <aside class="merchant-sidebar">
      <div class="merchant-brand">
        <div class="merchant-brand-title">Merchant</div>
        <div class="merchant-brand-subtitle">{{ text.subtitle }}</div>
      </div>
      <div class="brand-mark" aria-hidden="true">商</div>

      <el-menu
        router
        :mode="compactNavigation ? 'horizontal' : 'vertical'"
        :collapse="collapsed && !isNarrow"
        :default-active="activeMenuPath"
        class="merchant-menu"
        popper-class="layout-menu-popper"
        background-color="transparent"
        text-color="#cfe4ef"
        active-text-color="#ffffff"
      >
        <div class="menu-section">{{ text.sectionOrders }}</div>
        <el-menu-item index="/merchant/table-board" :disabled="navigationLocked"><el-icon class="menu-icon"><Grid /></el-icon><span>{{ text.tableBoard }}</span></el-menu-item>
        <el-menu-item index="/merchant/orders" :disabled="navigationLocked"><el-icon class="menu-icon"><List /></el-icon><span>{{ text.orders }}</span><span v-if="orderAlertBadgeText" class="order-alert-badge" data-testid="merchant-order-alert-badge">{{ orderAlertBadgeText }}</span></el-menu-item>
        <el-menu-item index="/merchant/finance" :disabled="navigationLocked"><el-icon class="menu-icon"><Wallet /></el-icon><span>{{ text.finance }}</span><span v-if="basicFree" class="growth-badge">增长版</span></el-menu-item>
        <div class="menu-section">{{ text.sectionStores }}</div>
        <el-menu-item index="/merchant/stores" :disabled="navigationLocked"><el-icon class="menu-icon"><Shop /></el-icon><span>{{ text.stores }}</span></el-menu-item>
        <el-menu-item index="/merchant/quick-onboarding" :disabled="navigationLocked"><el-icon class="menu-icon"><Tools /></el-icon><span>{{ text.quickOnboarding }}</span></el-menu-item>
        <div class="menu-section">{{ text.sectionActivity }}</div>
        <el-menu-item index="/merchant/dashboard" :disabled="navigationLocked"><el-icon class="menu-icon"><Odometer /></el-icon><span>{{ text.dashboard }}</span></el-menu-item>
        <el-menu-item index="/merchant/ops-dashboard" :disabled="navigationLocked || subscriptionExpired"><el-icon class="menu-icon"><DataBoard /></el-icon><span>{{ text.opsDashboard }}</span><span v-if="basicFree" class="growth-badge">增长版</span></el-menu-item>
        <el-menu-item index="/merchant/customers" :disabled="navigationLocked"><el-icon class="menu-icon"><User /></el-icon><span>{{ text.customers }}</span><span v-if="basicFree" class="growth-badge">增长版</span></el-menu-item>
        <el-menu-item index="/merchant/ai" :disabled="navigationLocked || subscriptionExpired"><el-icon class="menu-icon"><DataAnalysis /></el-icon><span>{{ text.ai }}</span><span v-if="basicFree" class="growth-badge">增长版</span></el-menu-item>
        <el-menu-item index="/merchant/promotions" :disabled="navigationLocked"><el-icon class="menu-icon"><Promotion /></el-icon><span>{{ text.promotions }}</span><span v-if="basicFree" class="growth-badge">增长版</span></el-menu-item>
        <el-menu-item index="/merchant/share" :disabled="navigationLocked || subscriptionExpired"><el-icon class="menu-icon"><Share /></el-icon><span>{{ text.share }}</span><span v-if="basicFree" class="growth-badge">增长版</span></el-menu-item>
        <el-menu-item index="/merchant/coupons" :disabled="navigationLocked"><el-icon class="menu-icon"><Discount /></el-icon><span>{{ text.coupons }}</span><span v-if="basicFree" class="growth-badge">增长版</span></el-menu-item>
        <el-sub-menu index="merchant-tools">
          <template #title><el-icon class="menu-icon"><Tools /></el-icon><span>{{ text.tools }}</span></template>
          <el-menu-item index="/merchant/promotion-calculator" :disabled="navigationLocked">{{ text.promotionCalculator }}<span v-if="basicFree" class="growth-badge">增长版</span></el-menu-item>
          <el-menu-item index="/merchant/group-buy" :disabled="navigationLocked">{{ text.groupBuy }}<span v-if="basicFree" class="growth-badge">增长版</span></el-menu-item>
        </el-sub-menu>
        <el-sub-menu index="merchant-service">
          <template #title><el-icon class="menu-icon"><Service /></el-icon><span>{{ text.service }}</span></template>
          <el-menu-item index="/merchant/announcements">{{ text.announcements }}</el-menu-item>
          <el-menu-item index="/merchant/tickets">{{ text.tickets }}</el-menu-item>
          <el-menu-item index="/merchant/payment-settings" :disabled="navigationLocked">{{ text.paymentSettings }}</el-menu-item>
          <el-menu-item index="/merchant/profile" :disabled="subscriptionPaused">{{ text.profile }}</el-menu-item>
        </el-sub-menu>
        <div class="menu-section">{{ text.sectionSubscription }}</div>
        <el-menu-item index="/merchant/subscription"><el-icon class="menu-icon"><Coin /></el-icon><span>{{ text.subscription }}</span></el-menu-item>
      </el-menu>

      <div v-if="navigationLocked" class="subscription-lock">
        {{ isPendingOnboarding ? text.pendingLockTip : text.lockTip }}
      </div>
    </aside>

    <main class="merchant-main">
      <header class="merchant-header">
        <button
          type="button"
          class="shell-collapse-btn"
          :aria-label="collapsed ? '展开侧边栏' : '收起侧边栏'"
          :title="collapsed ? '展开侧边栏' : '收起侧边栏'"
          @click="toggleSidebar"
        >
          <el-icon><component :is="collapsed ? Expand : Fold" /></el-icon>
        </button>
        <div class="header-text">
          <div class="merchant-title">{{ text.title }}</div>
          <div class="merchant-subtitle">{{ text.description }}</div>
        </div>
        <div class="order-alert-sound" :data-order-alert-total="orderAlertTotal" :data-order-alert-sound-count="orderAlertSoundPlayCount">
          <span>订单提示音</span>
          <el-switch
            :model-value="orderAlertSoundEnabled"
            aria-label="商家全局订单提示音开关"
            @change="setOrderAlertSoundEnabled"
          />
        </div>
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
          v-if="orderAlertTotal > 0 && !navigationLocked"
          type="button"
          class="order-alert-banner"
          data-testid="merchant-order-alert-banner"
          @click="openLatestOrderAlert"
        >
          <strong>待处理订单 {{ orderAlertTotal }} 单</strong>
          <span>{{ orderAlertText }}</span>
        </button>
        <el-alert
          v-if="basicFree && route.path !== '/merchant/subscription'"
          type="success"
          show-icon
          :closable="false"
          title="基础免费版已开通：门店、商品、桌台、订单和近30天基础数据可直接使用；顾客、活动、AI/经营看板、裂变、团购和深度财务属于增长版。"
        />
        <el-alert
          v-if="subscriptionExpired && route.path !== '/merchant/subscription'"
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
  Odometer,
  Promotion,
  Service,
  Share,
  Shop,
  Tools,
  User,
  Wallet
} from '@element-plus/icons-vue'
import { fetchMerchantInfo, fetchMerchantMaintenanceNotice } from '../api/modules'
import { useMerchantAuthStore } from '../stores/merchantAuth'
import { expiredMerchantReadOnlyNotice, merchantSubscriptionAccessState } from '../utils/merchantSubscriptionState'
import { getMerchantPcActivePath } from '../utils/navigation'
import { shouldPollMerchantOrderAlerts } from '../utils/merchantOrderAlerts'
import { useMerchantOrderAlerts } from '../utils/useMerchantOrderAlerts'

const text = {
  subtitle: '商家工作台',
  sectionOrders: '订单',
  sectionStores: '门店与商品',
  sectionActivity: '活动与效果报告',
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
  ai: 'AI 经营分析',
  opsDashboard: '经营看板',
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
const merchant = ref({})
const maintenanceNotice = ref(null)
let maintenanceNoticeTimer
const subscriptionState = computed(() => merchantSubscriptionAccessState(merchant.value))
const subscriptionExpired = computed(() => subscriptionState.value === 'expired')
const basicFree = computed(() => subscriptionState.value === 'free')
const subscriptionPaused = computed(() => subscriptionState.value === 'paused')
const isPendingOnboarding = computed(() => merchant.value?.status === 'pending')
const navigationLocked = computed(() => subscriptionPaused.value || isPendingOnboarding.value)
const orderAlertsEnabled = computed(() => shouldPollMerchantOrderAlerts({
  hasToken: Boolean(authStore.token),
  accessState: subscriptionState.value,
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
const compactNavigation = ref(false)
/* 外壳收起：组件内状态，不持久化；窄屏（≤960px）下侧栏变顶栏，收起不生效。
   图标只放顶级菜单项与二级菜单标题：收起态子项进弹出层显示全文，展开态
   沿用原缩进排版；announcements/tickets 两项保持原样（测试钉住其写法）。 */
const collapsed = ref(false)
const isNarrow = ref(false)
const updateNavigationMode = () => {
  compactNavigation.value = window.matchMedia('(max-width: 768px)').matches
  isNarrow.value = window.matchMedia('(max-width: 960px)').matches
  if (isNarrow.value) collapsed.value = false
}
const toggleSidebar = () => {
  collapsed.value = !collapsed.value
}

const refreshSubscriptionState = async () => {
  if (!authStore.token) {
    merchant.value = {}
    return
  }
  try {
    const res = await fetchMerchantInfo()
    merchant.value = res.data?.merchant || res.data || {}
    authStore.setMerchant(merchant.value)
  } catch {
    merchant.value = {}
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

watch(() => route.fullPath, refreshSubscriptionState)
onMounted(() => {
  updateNavigationMode()
  window.addEventListener('resize', updateNavigationMode, { passive: true })
  refreshSubscriptionState()
  refreshMaintenanceNotice()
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
  flex: none;
  width: 256px;
  height: 100vh;
  overflow-x: hidden;
  overflow-y: auto;
  padding: 24px 12px 16px;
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

.merchant-menu {
  border: none;
}

.merchant-menu :deep(.el-menu-item),
.merchant-menu :deep(.el-sub-menu__title) {
  height: 48px;
  margin: 4px 0;
  border-radius: 8px;
  font-size: 15px;
  font-weight: 600;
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
  height: 48px;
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
  align-content: start;
  gap: 20px;
  width: 100%;
  max-width: 1440px;
  margin: 0 auto;
  padding: 20px 24px 32px;
}

@media (max-width: 960px) {
  .merchant-layout {
    display: block;
    height: auto;
    overflow: visible;
  }

  .merchant-sidebar {
    width: auto;
    height: auto;
    max-height: none;
    padding: 16px 12px;
  }

  .merchant-main {
    display: block;
    height: auto;
  }

  .merchant-header {
    height: auto;
    min-height: 48px;
    flex-wrap: wrap;
    padding: 8px 12px;
  }

  .shell-collapse-btn {
    display: none;
  }

  .merchant-content {
    overflow: visible;
    padding: 16px 12px 24px;
  }
}

@media (max-width: 768px) {
  .merchant-layout {
    display: flex;
    flex-direction: column;
  }

  .merchant-sidebar {
    position: sticky;
    top: 0;
    z-index: 20;
    padding: 8px 12px 6px;
  }

  .merchant-brand {
    padding: 0 6px 4px;
  }

  .merchant-brand-title {
    font-size: 16px;
    line-height: 1.3;
  }

  .merchant-brand-subtitle {
    display: none;
  }

  .merchant-menu {
    width: 100%;
    min-width: 0;
    overflow-x: auto;
    overflow-y: hidden;
    white-space: nowrap;
    scrollbar-width: none;
  }

  .merchant-menu::-webkit-scrollbar {
    display: none;
  }

  .merchant-menu.el-menu--horizontal {
    border-bottom: 0;
  }

  .merchant-menu :deep(.el-menu-item),
  .merchant-menu :deep(.el-sub-menu__title) {
    flex: 0 0 auto;
    height: 40px;
    margin: 0 4px 0 0;
    padding: 0 12px;
    border-radius: 12px;
    font-size: 13px;
    border-bottom: 0;
  }

  .merchant-menu :deep(.el-sub-menu) {
    flex: 0 0 auto;
  }

  .menu-section {
    display: none;
  }

  .subscription-lock {
    margin: 4px 4px 0;
    padding: 8px;
    font-size: 12px;
    line-height: 1.35;
  }

  .merchant-main {
    min-width: 0;
  }

  .merchant-content {
    padding: 12px 12px 24px;
    gap: 12px;
  }

  .merchant-header {
    flex-direction: column;
    align-items: flex-start;
    gap: 8px;
    padding: 12px;
  }

  .merchant-title {
    font-size: 20px;
  }

  .merchant-subtitle {
    font-size: 12px;
    line-height: 1.4;
  }
}
.growth-badge{margin-left:auto;padding:1px 6px;border:1px solid rgba(147,197,253,.65);border-radius:999px;color:#bfdbfe;font-size:11px;line-height:18px;white-space:nowrap}
</style>
