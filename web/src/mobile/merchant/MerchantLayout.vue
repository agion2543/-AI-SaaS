<template>
  <div class="merchant-layout" :data-order-alert-total="orderAlertTotal" :data-order-alert-sound-count="orderAlertSoundPlayCount">
    <section v-if="maintenanceNotice && !isMerchantHeaderPage" class="maintenance-notice" role="status">
      <div class="notice-heading">
        <van-icon name="info-o" />
        <strong>{{ maintenanceNotice.title }}</strong>
      </div>
      <p>维护窗口（北京时间）：{{ maintenanceNotice.window_start.replace('T', ' ') }} 至 {{ maintenanceNotice.window_end.replace('T', ' ') }}</p>
      <p><strong>可能影响：</strong>{{ maintenanceNotice.expected_impact }}</p>
      <p><strong>准备事项：</strong>{{ maintenanceNotice.preparation }}</p>
    </section>
    <section v-if="renewalHook && route.path !== '/m/merchant/subscription'" class="expired-readonly-banner" data-testid="renewal-hook" role="status">
      <span><strong>{{ renewalHook.title }}</strong> {{ renewalHook.text }}</span>
      <van-button v-if="!isStaff" size="small" type="warning" plain @click="openRenewalHook">查看续费</van-button>
      <button type="button" aria-label="关闭续费提示" class="renewal-close" @click="closeRenewalHook">×</button>
    </section>
    <section v-if="subscriptionExpired && !renewalHook && !isMerchantHeaderPage && route.path !== '/m/merchant/subscription'" class="expired-readonly-banner" role="status">
      <span>{{ isStaff ? '订阅已到期：可继续处理在途订单，其他功能只读，请联系老板续费。' : expiredMerchantReadOnlyNotice }}</span>
      <van-button v-if="!isStaff" size="small" type="warning" plain @click="router.push('/m/merchant/subscription')">查看续费</van-button>
    </section>
    <section v-if="staffStatusNotice" class="expired-readonly-banner" :class="{ 'staff-status-notice-offset': !isMerchantHeaderPage }" data-testid="staff-status-notice" role="status">
      <span>{{ staffStatusNotice }}</span>
      <van-button size="small" type="warning" plain :loading="staffStatusRetrying" @click="retryStaffStatus">重新确认状态</van-button>
    </section>
    <LegalReconsentGate v-if="!isStaff" />
    <router-view />

    <!-- 底部导航栏 -->
    <van-tabbar
      :model-value="activeTab"
      fixed
      placeholder
      safe-area-inset-bottom
    >
      <template v-if="zhongcaokaOnly">
        <van-tabbar-item to="/m/merchant/experience-share" icon="like-o">种草卡</van-tabbar-item>
        <van-tabbar-item to="/m/merchant/products" icon="goods-collect-o">餐品</van-tabbar-item>
      </template>
      <template v-else>
      <van-tabbar-item to="/m/merchant/home" icon="chat-o">助手</van-tabbar-item>
      <van-tabbar-item to="/m/merchant/operations" icon="shop-o">经营</van-tabbar-item>
      <van-tabbar-item :to="isStaff ? '/m/merchant/orders' : '/m/merchant/tasks'" icon="todo-list-o" :badge="(isStaff ? orderAlertBadgeText : taskBadgeText) || undefined">{{ isStaff ? '订单' : '任务' }}</van-tabbar-item>
      </template>
      <van-tabbar-item to="/m/merchant/mine" icon="manager-o" :badge="notificationBadge || undefined">
        我的
      </van-tabbar-item>
    </van-tabbar>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, provide, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { fetchMerchantInfo, fetchMerchantMaintenanceNotice, fetchMerchantNotifications, fetchMerchantSuggestionExecutions, recordMerchantAnalyticsEvent } from '../../api/modules'
import { getMerchantMobileActiveTab } from '../../utils/navigation'
import { expiredMerchantReadOnlyNotice } from '../../utils/merchantSubscriptionState'
import { classifyMobileMerchantInfoError, mobileSubscriptionMerchant, mobileSubscriptionState, setMobileMerchantSubscriptionError, setMobileMerchantSubscriptionMerchant } from '../../utils/mobileMerchantSubscription'
import { shouldPollMerchantOrderAlerts } from '../../utils/merchantOrderAlerts'
import { useMerchantOrderAlerts } from '../../utils/useMerchantOrderAlerts'
import { isMerchantStaffByToken, merchantStaffMobileRouteDecision } from '../../utils/merchantStaff'
import { merchantNotificationBadge, unreadMerchantNotificationCount } from '../../utils/merchantNotifications'
import { aiTaskBadgeText } from '../../utils/aiTaskCenter'
import { watch } from 'vue'
import LegalReconsentGate from '../../components/LegalReconsentGate.vue'
import { isZhongcaokaOnly } from '../../utils/productLine'
import { renewalHookFromMerchant, hookDismissedRecently, dismissGrowthHook } from '../../utils/growthHook'

const route = useRoute()
const isStaff = isMerchantStaffByToken(window.localStorage)
const router = useRouter()
const subscriptionExpired = computed(() => mobileSubscriptionState.value === 'expired')
// M-B1 follow-up: shared staff account/subscription status notice. Pending
// and paused explain why business pages are closed; error/unknown say the
// state cannot be confirmed (never 未开通) and offer a real /info retry.
const staffStatusNotice = computed(() => {
  if (!isStaff) return ''
  if (mobileSubscriptionState.value === 'pending') return '商家账号待审核/待确认，确认通过前不能进入正常营业业务，请联系老板或平台确认。'
  if (mobileSubscriptionState.value === 'paused') return '商家账号已暂停或不可用，当前不能进行营业操作，请联系老板或平台确认。'
  if (mobileSubscriptionState.value === 'error' || mobileSubscriptionState.value === 'unknown') return '订阅状态暂时无法确认，当前仅可只读查看，不能进行写操作。'
  return ''
})
const staffStatusRetrying = ref(false)
const retryStaffStatus = async () => {
  if (staffStatusRetrying.value) return
  staffStatusRetrying.value = true
  try {
    const res = await fetchMerchantInfo()
    const merchant = res?.data?.merchant
    const state = merchant ? setMobileMerchantSubscriptionMerchant(merchant) : setMobileMerchantSubscriptionError()
    const decision = merchantStaffMobileRouteDecision(route.path, state)
    if (!decision.allowed) router.replace(decision.redirect)
  } catch (error) {
    if (classifyMobileMerchantInfoError(error) === 'auth') {
      localStorage.removeItem('merchant_token')
      localStorage.removeItem('merchant_profile')
      localStorage.removeItem('merchant_current')
      setMobileMerchantSubscriptionError()
      router.replace('/m/merchant/login')
    } else {
      setMobileMerchantSubscriptionError()
    }
  } finally {
    staffStatusRetrying.value = false
  }
}
const isMerchantHeaderPage = computed(() => ['/m/merchant/home', '/m/merchant/mine'].includes(route.path))
const renewalDismissed = ref(false)
const renewalHook = computed(() => { const hook = !isStaff ? renewalHookFromMerchant(mobileSubscriptionMerchant.value || {}) : null; return hook && !renewalDismissed.value && !hookDismissedRecently(window.localStorage, hook.source, Date.now(), 3) ? hook : null })
const openRenewalHook = () => { if (renewalHook.value) recordMerchantAnalyticsEvent('hook_click', renewalHook.value.source); router.push({ path: '/m/merchant/subscription', query: { source: renewalHook.value?.source || 'renewal_expired' } }) }
const closeRenewalHook = () => { if (!renewalHook.value) return; dismissGrowthHook(window.localStorage, renewalHook.value.source); recordMerchantAnalyticsEvent('hook_dismiss', renewalHook.value.source); renewalDismissed.value = true }
const zhongcaokaOnly = computed(() => isZhongcaokaOnly(mobileSubscriptionMerchant.value))
const activeTab = computed(() => getMerchantMobileActiveTab(route.path))
const orderAlertsEnabled = computed(() => {
  return shouldPollMerchantOrderAlerts({
    hasToken: Boolean(localStorage.getItem('merchant_token')),
    accessState: mobileSubscriptionState.value,
    pendingOnboarding: mobileSubscriptionMerchant.value?.status === 'pending'
  })
})
const {
  summary: orderAlertSummary,
  total: orderAlertTotal,
  badgeText: orderAlertBadgeText,
  alertText: orderAlertText,
  latestAlert: latestOrderAlert,
  soundPlayCount: orderAlertSoundPlayCount,
  connectionError: orderAlertConnectionError,
  refreshing: orderAlertRefreshing,
  rawDataValid: orderAlertRawDataValid,
  rawCategories: orderAlertRawCategories,
  lastSuccessAt: orderAlertLastSuccessAt,
  refresh: refreshOrderAlerts,
} = useMerchantOrderAlerts({
  enabled: orderAlertsEnabled,
  expired: subscriptionExpired,
  suppressSound: computed(() => route.path === '/m/merchant/table-board')
})
provide('merchantOrderAlerts', {
  summary: orderAlertSummary,
  total: orderAlertTotal,
  alertText: orderAlertText,
  latestAlert: latestOrderAlert,
  connectionError: orderAlertConnectionError,
  refreshing: orderAlertRefreshing,
  rawDataValid: orderAlertRawDataValid,
  rawCategories: orderAlertRawCategories,
  lastSuccessAt: orderAlertLastSuccessAt,
  refresh: refreshOrderAlerts,
  openLatest: () => openLatestOrderAlert()
})
const openLatestOrderAlert = () => {
  if (latestOrderAlert.value?.id) router.push(`/m/merchant/orders/${latestOrderAlert.value.id}`)
  else router.push('/m/merchant/orders')
}
const maintenanceNotice = ref(null)
const notificationUnread = ref(0)
// Boss task-tab badge = unfinished task count. Order alerts only badge
// the staff order tab; they must not pose as the task count.
const taskUnfinished = ref(0)
const taskBadgeText = computed(() => aiTaskBadgeText(taskUnfinished.value))
const refreshTaskBadge = async () => {
  if (isStaff) return
  try {
    const res = await fetchMerchantSuggestionExecutions({ page_size: 1 })
    taskUnfinished.value = Number(res?.data?.unfinished_count || 0)
  } catch { /* keep last known count */ }
}
watch(() => route.path, () => { refreshTaskBadge() })
const notificationBadge = computed(() => merchantNotificationBadge(notificationUnread.value))
provide('merchantLayoutNotices', { maintenanceNotice, subscriptionExpired })
let maintenanceNoticeTimer

const refreshMaintenanceNotice = async () => {
  try {
    const res = await fetchMerchantMaintenanceNotice()
    maintenanceNotice.value = res.data?.notice || null
  } catch {
    // 公告服务暂时不可用时不阻断商家操作，并保留已展示内容。
  }
}

const refreshNotifications = async () => { try { const res = await fetchMerchantNotifications(); notificationUnread.value = route.path === '/m/merchant/notifications' ? 0 : unreadMerchantNotificationCount(res.data?.items || [], window.localStorage) } catch {} }
onMounted(() => {
  if (renewalHook.value) recordMerchantAnalyticsEvent('hook_impression', renewalHook.value.source)
  refreshMaintenanceNotice()
  refreshNotifications()
  refreshTaskBadge()
  maintenanceNoticeTimer = window.setInterval(refreshMaintenanceNotice, 5 * 60 * 1000)
})

onBeforeUnmount(() => window.clearInterval(maintenanceNoticeTimer))
</script>

<style scoped>
.merchant-layout {
  min-height: 100vh;
  background: #f7f8fa;
}
.expired-readonly-banner {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  margin: 12px 12px 0;
  padding: 12px;
  border: 1px solid #f3dfb8;
  border-radius: 12px;
  background: #fff7e8;
  color: #8a5b13;
  font-size: 12px;
  line-height: 1.6;
}
.staff-status-notice-offset { margin-top: 56px; }
.expired-readonly-banner span { flex: 1; }
.expired-readonly-banner .van-button { flex: none; }
.maintenance-notice {
  margin: 12px 12px 0;
  padding: 12px;
  border: 1px solid #f1d59b;
  border-radius: 12px;
  background: #fff8e8;
  color: #684d16;
  font-size: 12px;
  line-height: 1.55;
}
.notice-heading {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  margin-bottom: 4px;
  font-size: 14px;
}
.notice-heading :deep(.van-icon) {
  margin-top: 4px;
  flex: 0 0 auto;
}
.maintenance-notice p {
  margin: 4px 0 0;
  overflow-wrap: anywhere;
}
.renewal-close{border:0;background:transparent;font-size: 20px;color:#64748b}
</style>
