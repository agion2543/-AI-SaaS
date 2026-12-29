<template>
  <main class="merchant-mine">
    <header class="mine-hero">
      <h1>我的</h1>
      <button type="button" class="hero-gear" aria-label="设置" @click="router.push('/m/merchant/settings')"><van-icon name="setting-o" size="20" /></button>
    </header>

    <section class="identity-card">
      <van-image round width="56" height="56" :src="merchant.avatar || defaultAvatar" />
      <div class="mine-copy">
        <h2>{{ merchant.name || '商家' }} <span v-if="!isStaff" class="plan-tag">{{ isBasicFree ? '基础免费版' : '增长版' }}</span></h2>
        <p>{{ accountSummary }}</p>
        <p class="identity-sub">账号资料与门店身份</p>
      </div>
      <van-button v-if="!isStaff" size="small" plain type="primary" @click="router.push('/m/merchant/subscription')">
        {{ isBasicFree ? '升级增长版' : '订阅 / 续费' }}
      </van-button>
    </section>

    <section v-if="maintenanceNotice" class="layout-notice" role="status">
      <strong>{{ maintenanceNotice.title }}</strong><span>{{ maintenanceNotice.expected_impact }}</span>
    </section>
    <p v-if="onboardingLabel" class="group-note">{{ onboardingLabel }}</p>

    <section v-for="group in groups" :key="group.key" class="mine-group" :data-mine-group="group.key">
      <h2>{{ group.title }}</h2>
      <div v-if="group.layout === 'tiles'" class="tile-grid">
        <button v-for="item in group.items" :key="item.key" type="button" class="tile-item" @click="openItem(item)">
          <span class="tile-icon" :class="item.tone"><van-icon :name="item.icon" size="24" /></span>
          <span>{{ item.title }}</span>
          <small>{{ item.key === 'account' ? onboardingValue : item.desc }}</small>
        </button>
      </div>
      <div v-else class="row-list">
        <button v-for="item in group.items" :key="item.key" type="button" class="row-item" @click="openItem(item)">
          <span class="row-icon" :class="item.tone"><van-icon :name="item.icon" size="20" /></span>
          <span class="row-copy"><strong>{{ item.title }}</strong><small>{{ item.desc }}</small></span>
          <span v-if="item.badge" class="row-badge">{{ item.badge }}</span>
          <van-icon name="arrow" class="row-arrow" />
        </button>
      </div>
    </section>
  </main>
</template>


<script setup>
import { computed, inject, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { fetchMerchantInfo, fetchMerchantSubscription } from '@/api/modules'
import { merchantAvatarDataUri } from '@/utils/merchantIdentity'
import { isMerchantOnboardingRejected, isMerchantPending } from '@/utils/merchantOnboarding'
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
  { key: 'daily', title: '店员工作', layout: 'tiles', items: [
    { key: 'orders', title: '订单', desc: '接单 · 处理', icon: 'orders-o', tone: 'tone-blue', to: '/m/merchant/orders' },
    { key: 'tables', title: '桌台', desc: '查看 · 管理', icon: 'wap-home-o', tone: 'tone-cyan', to: '/m/merchant/table-board' },
    { key: 'coupons', title: '优惠券核销', desc: '扫码 · 核销', icon: 'coupon-o', tone: 'tone-orange', to: '/m/merchant/coupons' }
  ] },
  { key: 'settings', title: '账户与服务', layout: 'rows', items: [
    { key: 'notifications', title: '站内通知', desc: '订单与系统消息', icon: 'bell', tone: 'tone-purple', to: '/m/merchant/notifications' },
    { key: 'account-settings', title: '账户与设置', desc: '密码、通知与偏好', icon: 'setting-o', tone: 'tone-blue', to: '/m/merchant/settings' }
  ] }
] : [
  // Original Mine layout/composition unchanged; only entry targets were
  // corrected so staff/payment/about open their own pages instead of the
  // generic settings page (or the quick-onboarding anchor).
  { key: 'team', title: '门店与团队', layout: 'tiles', items: [
    { key: 'stores', title: '门店管理', desc: merchant.value.name || '门店与桌码', icon: 'shop-o', tone: 'tone-blue', to: '/m/merchant/stores' },
    { key: 'staff', title: '员工账号', desc: '新建 · 停用 · 重置密码', icon: 'friends-o', tone: 'tone-cyan', to: '/m/merchant/staff' },
    { key: 'quick-onboarding', title: '快速开通', desc: '门店 · 商品 · 桌台', icon: 'passed', tone: 'tone-green', to: '/m/merchant/quick-onboarding' }
  ] },
  { key: 'account', title: '账户与服务', layout: 'rows', items: [
    { key: 'subscription', title: '订阅与版本', desc: '当前套餐、有效期、升级服务', icon: 'gem-o', tone: 'tone-yellow', badge: isBasicFree.value ? '基础免费版' : '增长版', to: '/m/merchant/subscription' },
    { key: 'payment', title: '收款配置', desc: '商家收款码状态与审核', icon: 'balance-o', tone: 'tone-blue', to: '/m/merchant/payment-config' },
    { key: 'account-settings', title: '账号与安全', desc: '商家名称、手机号、修改密码', icon: 'shield-o', tone: 'tone-purple', to: '/m/merchant/settings' }
  ] },
  { key: 'other', title: '其他', layout: 'rows', items: [
    { key: 'notifications', title: '站内通知', desc: '订单与系统消息', icon: 'bell', tone: 'tone-orange', to: '/m/merchant/notifications' },
    { key: 'tickets', title: '意见反馈与帮助', desc: '我的工单与平台支持', icon: 'service-o', tone: 'tone-cyan', to: '/m/merchant/tickets' },
    { key: 'about', title: '关于商擎', desc: '版本信息与协议', icon: 'info-o', tone: 'tone-blue', to: '/m/merchant/about' }
  ] }
])
const accountSummary = computed(() => {
  if (isStaff) return merchantStaffSubscriptionSummary(merchant.value).summaryText
  if (isBasicFree.value) return '基础免费版 · 基础功能已开通'
  if (state.value === 'active') return '增长版服务中'
  if (state.value === 'expired') return '订阅已到期 · 在途订单可处理'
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
.merchant-mine { min-height: calc(100vh - 50px); padding: 0 12px 84px; background: linear-gradient(180deg, #dbeafe 0, #eef4ff 220px, #f5f7fa 380px); color: #172033; box-sizing: border-box; }
.mine-hero { display: flex; align-items: center; justify-content: space-between; margin: 0 -12px 12px; padding: 16px 16px 34px; background: linear-gradient(135deg, #0b2a6b, #1559c7 70%, #2f7de1); color: #fff; border-radius: 0 0 22px 22px; }
.mine-hero h1 { margin: 0; font-size: 26px; }
.hero-gear { width: 38px; height: 38px; border: 0; border-radius: 50%; background: rgba(255,255,255,.16); color: #fff; display: grid; place-items: center; }
.identity-card { display: flex; align-items: center; gap: 12px; margin-top: -26px; padding: 16px 14px; border-radius: 18px; background: linear-gradient(120deg, #123a7d, #1d5fc4); color: #fff; box-shadow: 0 10px 24px rgba(15,42,107,.28); }
.mine-copy { flex: 1; min-width: 0; }
.mine-copy h2 { margin: 0; overflow: hidden; font-size: 18px; line-height: 1.35; text-overflow: ellipsis; white-space: nowrap; }
.plan-tag { font-size: 11px; font-weight: 600; padding: 2px 8px; border-radius: 999px; background: rgba(255,255,255,.22); vertical-align: 2px; }
.mine-copy p { margin: 4px 0 0; color: rgba(255,255,255,.88); font-size: 12px; }
.identity-sub { color: rgba(255,255,255,.66) !important; }
.identity-card .van-button { flex: none; background: rgba(255,255,255,.14); color: #fff; border-color: rgba(255,255,255,.45); }
.layout-notice { display: flex; gap: 8px; margin-top: 10px; padding: 10px 12px; border: 1px solid #dbeafe; border-radius: 12px; background: #eff6ff; color: #334155; font-size: 12px; line-height: 1.5; }
.group-note { margin: 10px 2px 0; color: #92400e; font-size: 12px; line-height: 1.5; }
.mine-group { margin-top: 16px; }
.mine-group > h2 { margin: 0 2px 10px; font-size: 17px; color: #0f2a5c; }
.tile-grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 10px; }
.tile-item { display: flex; min-width: 0; flex-direction: column; align-items: center; gap: 6px; padding: 16px 4px 13px; border: 1px solid #e5eaf2; border-radius: 18px; background: #fff; color: #1e293b; font-size: 14px; font-weight: 600; box-shadow: 0 6px 18px rgba(15,42,107,.06); }
.tile-item small { max-width: 100%; overflow: hidden; color: #94a3b8; font-size: 10px; font-weight: 400; text-overflow: ellipsis; white-space: nowrap; }
.tile-icon { width: 48px; height: 48px; border-radius: 15px; display: grid; place-items: center; }
.row-list { border: 1px solid #e5eaf2; border-radius: 18px; background: #fff; overflow: hidden; box-shadow: 0 6px 18px rgba(15,42,107,.06); }
.row-item { display: flex; align-items: center; gap: 12px; width: 100%; padding: 13px 14px; border: 0; border-bottom: 1px solid #eef2f7; background: #fff; text-align: left; color: #1e293b; }
.row-item:last-child { border-bottom: 0; }
.row-item:active { background: #eff6ff; }
.row-icon { flex: none; width: 40px; height: 40px; border-radius: 12px; display: grid; place-items: center; }
.row-copy { flex: 1; min-width: 0; display: grid; gap: 2px; }
.row-copy strong { font-size: 15px; }
.row-copy small { color: #94a3b8; font-size: 12px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.row-badge { flex: none; padding: 3px 9px; border-radius: 999px; background: #eff6ff; color: #2563eb; font-size: 11px; }
.row-arrow { color: #cbd5e1; }
.tone-blue { background: #dbeafe; color: #2563eb; } .tone-cyan { background: #cffafe; color: #0891b2; }
.tone-green { background: #dcfce7; color: #16a34a; } .tone-orange { background: #ffedd5; color: #ea580c; }
.tone-purple { background: #ede9fe; color: #7c3aed; } .tone-yellow { background: #fef9c3; color: #ca8a04; }
</style>
