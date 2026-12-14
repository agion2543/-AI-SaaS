<template>
  <main class="merchant-mine">
    <header class="mine-header">
      <van-image round width="48" height="48" :src="merchant.avatar || defaultAvatar" />
      <div class="mine-copy">
        <h1>{{ merchant.name || '商家' }}</h1>
        <p>{{ accountSummary }}</p>
      </div>
      <van-button v-if="!isStaff" size="small" plain type="primary" @click="router.push('/m/merchant/subscription')">
        {{ isBasicFree ? '升级增长版' : '订阅 / 续费' }}
      </van-button>
    </header>

    <section v-if="maintenanceNotice" class="layout-notice" role="status">
      <strong>{{ maintenanceNotice.title }}</strong><span>{{ maintenanceNotice.expected_impact }}</span>
    </section>

    <section v-for="group in groups" :key="group.key" class="mine-group" :data-mine-group="group.key">
      <h2>{{ group.title }}</h2>
      <div class="function-grid">
        <button v-for="item in group.items" :key="item.key" type="button" class="function-item" @click="openItem(item)">
          <van-icon :name="item.icon" />
          <span>{{ item.title }}</span>
          <small v-if="item.key === 'account'">{{ onboardingValue }}</small>
        </button>
      </div>
      <p v-if="group.key === 'settings' && onboardingLabel" class="group-note">{{ onboardingLabel }}</p>
    </section>
  </main>
</template>

<script setup>
import { computed, inject, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { fetchMerchantInfo, fetchMerchantSubscription } from '@/api/modules'
import { merchantAvatarDataUri } from '@/utils/merchantIdentity'
import { isMerchantOnboardingRejected, isMerchantPending } from '@/utils/merchantOnboarding'
import { merchantMobileMineGroups } from '@/utils/merchantMobileIA'
import { mobileMerchantSubscriptionState, mobileSubscriptionState, setMobileMerchantSubscriptionError, setMobileMerchantSubscriptionMerchant } from '@/utils/mobileMerchantSubscription'
import { isMerchantStaffByToken, merchantStaffSubscriptionSummary } from '@/utils/merchantStaff'

const router = useRouter()
const isStaff = isMerchantStaffByToken(window.localStorage)
const merchant = ref({})
const state = mobileSubscriptionState
const layoutNotices = inject('merchantLayoutNotices', {})
const maintenanceNotice = computed(() => layoutNotices.maintenanceNotice?.value || null)
const defaultAvatar = computed(() => merchantAvatarDataUri(merchant.value.name))
const isBasicFree = computed(() => !isStaff && (state.value === 'free' || merchant.value.subscription_status === 'free'))
const groups = computed(() => isStaff ? [
  { key: 'daily', title: '店员工作', items: [
    { key: 'orders', title: '订单', icon: 'orders-o', to: '/m/merchant/orders' },
    { key: 'tables', title: '桌台', icon: 'wap-home-o', to: '/m/merchant/table-board' },
    { key: 'coupons', title: '优惠券核销', icon: 'coupon-o', to: '/m/merchant/coupons' }
  ] },
  { key: 'settings', title: '设置', items: [{ key: 'notifications', title: '站内通知', icon: 'bell', to: '/m/merchant/notifications' }, { key: 'account-settings', title: '账户与设置', icon: 'setting-o', to: '/m/merchant/settings' }] }
] : merchantMobileMineGroups(state.value))
const accountSummary = computed(() => {
  if (isStaff) return merchantStaffSubscriptionSummary(merchant.value).summaryText
  if (isBasicFree.value) return '基础免费版 · 基础功能已开通'
  if (state.value === 'active') return '增长版服务中'
  if (state.value === 'expired') return '订阅已到期 · 只读模式'
  if (state.value === 'paused') return '业务已暂停'
  return '账号状态待确认'
})
const onboardingValue = computed(() => {
  if (isMerchantOnboardingRejected(merchant.value)) return '历史待处理'
  if (isMerchantPending(merchant.value)) return '待平台处置'
  if (isBasicFree.value) return '基础免费版'
  return '正常'
})
const onboardingLabel = computed(() => {
  if (isMerchantOnboardingRejected(merchant.value)) return `拒绝原因：${merchant.value.review_reason || '请联系平台'}`
  if (isMerchantPending(merchant.value)) return '历史账号需平台处置；新注册默认基础免费。'
  return ''
})
const openItem = (item) => router.push(item.to)

onMounted(async () => {
  const [infoRes, subscriptionRes] = await Promise.allSettled([fetchMerchantInfo(), isStaff ? Promise.reject(new Error('staff')) : fetchMerchantSubscription()])
  if (infoRes.status === 'fulfilled') {
    merchant.value = infoRes.value?.data?.merchant || infoRes.value?.data || {}
    if (isStaff) setMobileMerchantSubscriptionMerchant(merchant.value?.id ? merchant.value : null)
  } else if (isStaff) {
    setMobileMerchantSubscriptionError()
  }
  if (subscriptionRes.status === 'fulfilled') {
    const subscriptionMerchant = subscriptionRes.value?.data?.merchant
    setMobileMerchantSubscriptionMerchant(subscriptionMerchant || null)
    if (subscriptionMerchant) merchant.value = { ...merchant.value, ...subscriptionMerchant }
  } else if (!isStaff) {
    setMobileMerchantSubscriptionError()
  }
})
</script>

<style scoped>
.merchant-mine { min-height: calc(100vh - 50px); padding: 12px 12px 72px; background: #f5f7fa; color: #172033; box-sizing: border-box; }
.mine-header { display: flex; align-items: center; gap: 12px; padding: 14px; border: 1px solid #e5eaf2; border-radius: 12px; background: #fff; }
.mine-copy { flex: 1; min-width: 0; }
.mine-copy h1 { margin: 0; overflow: hidden; font-size: 18px; line-height: 1.3; text-overflow: ellipsis; white-space: nowrap; }
.mine-copy p { margin: 5px 0 0; color: #64748b; font-size: 12px; }
.layout-notice { display: flex; gap: 8px; margin-top: 10px; padding: 10px 12px; border: 1px solid #dbeafe; border-radius: 12px; background: #eff6ff; color: #334155; font-size: 12px; line-height: 1.5; }
.mine-group { margin-top: 12px; padding: 14px; border: 1px solid #e5eaf2; border-radius: 12px; background: #fff; }
.mine-group h2 { margin: 0 0 12px; font-size: 15px; }
.function-grid { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 8px; }
.function-item { display: flex; min-width: 0; min-height: 76px; flex-direction: column; align-items: center; justify-content: center; gap: 7px; padding: 10px 3px; border: 0; border-radius: 12px; background: #f8fafc; color: #334155; }
.function-item:active { background: #eff6ff; }
.function-item .van-icon { color: #2563eb; font-size: 23px; }
.function-item span { max-width: 100%; overflow: hidden; font-size: 12px; line-height: 1.3; text-overflow: ellipsis; white-space: nowrap; }
.function-item small { max-width: 100%; overflow: hidden; color: #94a3b8; font-size: 10px; text-overflow: ellipsis; white-space: nowrap; }
.group-note { margin: 10px 0 0; color: #92400e; font-size: 12px; line-height: 1.5; }
@media (max-width: 360px) { .function-grid { grid-template-columns: repeat(3, minmax(0, 1fr)); } .mine-header .van-button { padding-inline: 8px; } }
</style>
