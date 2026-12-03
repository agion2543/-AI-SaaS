<template>
  <div class="merchant-layout">
    <section v-if="maintenanceNotice" class="maintenance-notice" role="status">
      <div class="notice-heading">
        <van-icon name="info-o" />
        <strong>{{ maintenanceNotice.title }}</strong>
      </div>
      <p>维护窗口（北京时间）：{{ maintenanceNotice.window_start.replace('T', ' ') }} 至 {{ maintenanceNotice.window_end.replace('T', ' ') }}</p>
      <p><strong>可能影响：</strong>{{ maintenanceNotice.expected_impact }}</p>
      <p><strong>准备事项：</strong>{{ maintenanceNotice.preparation }}</p>
    </section>
    <section v-if="subscriptionExpired && route.path !== '/m/merchant/subscription'" class="expired-readonly-banner" role="status">
      <span>{{ expiredMerchantReadOnlyNotice }}</span>
      <van-button size="small" type="warning" plain @click="router.push('/m/merchant/subscription')">查看续费</van-button>
    </section>
    <section
      v-if="orderAlertsEnabled"
      class="order-alert-panel"
      :data-order-alert-total="orderAlertTotal"
      :data-order-alert-sound-count="orderAlertSoundPlayCount"
    >
      <div v-if="orderAlertConnectionError" class="order-alert-error" role="alert">
        <span>{{ orderAlertConnectionError }}</span>
        <van-button size="small" plain type="warning" @click="refreshOrderAlerts">立即重试</van-button>
      </div>
      <button
        v-if="orderAlertTotal > 0"
        type="button"
        class="order-alert-banner"
        data-testid="merchant-order-alert-banner"
        @click="openLatestOrderAlert"
      >
        <strong>待处理订单 {{ orderAlertTotal }} 单</strong>
        <span>{{ orderAlertText }}</span>
      </button>
      <div class="order-alert-sound">
        <span>订单提示音</span>
        <van-switch
          :model-value="orderAlertSoundEnabled"
          size="20"
          aria-label="商家全局订单提示音开关"
          @change="setOrderAlertSoundEnabled"
        />
      </div>
    </section>
    <router-view />

    <!-- 底部导航栏 -->
    <van-tabbar
      :model-value="activeTab"
      fixed
      placeholder
      safe-area-inset-bottom
    >
      <van-tabbar-item to="/m/merchant/home" icon="home-o">
        首页
      </van-tabbar-item>
      <van-tabbar-item to="/m/merchant/orders" icon="orders-o" :badge="orderAlertBadgeText || undefined">
        订单
      </van-tabbar-item>
      <van-tabbar-item to="/m/merchant/products" icon="shop-o">
        商品
      </van-tabbar-item>
      <van-tabbar-item to="/m/merchant/mine" icon="manager-o">
        我的
      </van-tabbar-item>
    </van-tabbar>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { fetchMerchantMaintenanceNotice } from '../../api/modules'
import { getMerchantMobileActiveTab } from '../../utils/navigation'
import { expiredMerchantReadOnlyNotice } from '../../utils/merchantSubscriptionState'
import { cachedMobileMerchantSubscriptionState } from '../../utils/mobileMerchantSubscription'
import { shouldPollMerchantOrderAlerts } from '../../utils/merchantOrderAlerts'
import { useMerchantOrderAlerts } from '../../utils/useMerchantOrderAlerts'

const route = useRoute()
const router = useRouter()
const subscriptionExpired = computed(() => {
  void route.fullPath
  return cachedMobileMerchantSubscriptionState() === 'expired'
})
const activeTab = computed(() => getMerchantMobileActiveTab(route.path))
const orderAlertsEnabled = computed(() => {
  void route.fullPath
  let pendingOnboarding = false
  try {
    pendingOnboarding = JSON.parse(localStorage.getItem('merchant_current') || 'null')?.status === 'pending'
  } catch {
    pendingOnboarding = false
  }
  return shouldPollMerchantOrderAlerts({
    hasToken: Boolean(localStorage.getItem('merchant_token')),
    accessState: cachedMobileMerchantSubscriptionState(),
    pendingOnboarding
  })
})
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
  suppressSound: computed(() => route.path === '/m/merchant/table-board')
})
const openLatestOrderAlert = () => {
  if (latestOrderAlert.value?.id) router.push(`/m/merchant/orders/${latestOrderAlert.value.id}`)
  else router.push('/m/merchant/orders')
}
const maintenanceNotice = ref(null)
let maintenanceNoticeTimer

const refreshMaintenanceNotice = async () => {
  try {
    const res = await fetchMerchantMaintenanceNotice()
    maintenanceNotice.value = res.data?.notice || null
  } catch {
    // 公告服务暂时不可用时不阻断商家操作，并保留已展示内容。
  }
}

onMounted(() => {
  refreshMaintenanceNotice()
  maintenanceNoticeTimer = window.setInterval(refreshMaintenanceNotice, 5 * 60 * 1000)
})

onBeforeUnmount(() => window.clearInterval(maintenanceNoticeTimer))
</script>

<style scoped>
.merchant-layout {
  min-height: 100vh;
  background: #f7f8fa;
}
.order-alert-panel {
  display: grid;
  gap: 8px;
  margin: 12px 12px 0;
}
.order-alert-banner {
  display: grid;
  gap: 4px;
  width: 100%;
  padding: 12px;
  border: 1px solid #fecaca;
  border-radius: 12px;
  background: #fff1f2;
  color: #991b1b;
  text-align: left;
}
.order-alert-banner strong { font-size: 15px; }
.order-alert-banner span { font-size: 13px; line-height: 1.5; }
.order-alert-error { display: flex; align-items: center; justify-content: space-between; gap: 10px; padding: 12px; border: 1px solid #f3dfb8; border-radius: 12px; background: #fff7e8; color: #8a5b13; font-size: 13px; line-height: 1.5; }
.order-alert-error span { flex: 1; }
.order-alert-sound {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 8px 12px;
  border-radius: 12px;
  background: #fff;
  color: #646566;
  font-size: 13px;
}
.expired-readonly-banner {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  margin: 12px 12px 0;
  padding: 12px;
  border: 1px solid #f3dfb8;
  border-radius: 12px;
  background: #fff7e8;
  color: #8a5b13;
  font-size: 12px;
  line-height: 1.6;
}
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
  margin-top: 2px;
  flex: 0 0 auto;
}
.maintenance-notice p {
  margin: 4px 0 0;
  overflow-wrap: anywhere;
}
</style>
