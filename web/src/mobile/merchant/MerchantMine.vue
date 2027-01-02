<template>
  <main class="merchant-mine">
    <header class="mine-hero">
      <h1>我的</h1>
      <button type="button" class="hero-gear" aria-label="设置" @click="router.push('/m/merchant/settings')"><van-icon name="setting-o" size="20" /></button>
    </header>

    <section class="identity-card">
      <van-image round width="56" height="56" :src="merchant.avatar || defaultAvatar" />
      <div class="mine-copy">
        <h2>{{ merchant.name || '商家' }} <span v-if="!isStaff" class="plan-tag">{{ zhongcaokaOnly ? '种草卡独立版' : isBasicFree ? '基础免费版' : '增长版' }}</span></h2>
        <p>{{ accountSummary }}</p>
        <p class="identity-sub">账号资料与门店身份</p>
      </div>
      <van-button v-if="!isStaff" size="small" plain type="primary" @click="router.push('/m/merchant/subscription')">
        {{ zhongcaokaOnly ? '升级商擎' : isBasicFree ? '升级增长版' : '订阅 / 续费' }}
      </van-button>
    </section>

    <section v-if="zhongcaokaOnly" class="layout-notice"><strong>升级商擎，数据保留</strong><span>餐品、顾客、券与反馈原地保留，种草码物料不变，开通点单与AI经营。</span></section>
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
import { isZhongcaokaOnly } from '@/utils/productLine'
import { isMerchantStaffByToken, merchantStaffSubscriptionSummary } from '@/utils/merchantStaff'

const router = useRouter()
const isStaff = isMerchantStaffByToken(window.localStorage)
const merchant = ref({})
const state = mobileSubscriptionState
const layoutNotices = inject('merchantLayoutNotices', {})
const maintenanceNotice = computed(() => layoutNotices.maintenanceNotice?.value || null)
const defaultAvatar = computed(() => merchantAvatarDataUri(merchant.value.name))
const zhongcaokaOnly = computed(() => isZhongcaokaOnly(merchant.value))
const isBasicFree = computed(() => !isStaff && (state.value === 'free' || merchant.value.subscription_status === 'free'))
const groups = computed(() => zhongcaokaOnly.value ? [
  // 独立种草卡只留门店基础/订阅/账号，不搬 2.0 的员工、快速开通、收款配置。
  { key: 'store', title: '门店基础', layout: 'rows', items: [
    { key: 'stores', title: '门店管理', desc: merchant.value.name || '门店名称与基础信息', icon: 'shop-o', tone: 'tone-blue', to: '/m/merchant/stores' }
  ] },
  { key: 'account', title: '账户与服务', layout: 'rows', items: [
    { key: 'subscription', title: '种草卡订阅', desc: '当前套餐、有效期、升级商擎', icon: 'gem-o', tone: 'tone-yellow', badge: '种草卡独立版', to: '/m/merchant/subscription' },
    { key: 'account-settings', title: '账号与安全', desc: '商家名称、手机号、修改密码', icon: 'shield-o', tone: 'tone-purple', to: '/m/merchant/settings' }
  ] },
  { key: 'other', title: '其他', layout: 'rows', items: [
    { key: 'notifications', title: '站内通知', desc: '系统消息', icon: 'bell', tone: 'tone-orange', to: '/m/merchant/notifications' },
    { key: 'tickets', title: '意见反馈与帮助', desc: '我的工单与平台支持', icon: 'service-o', tone: 'tone-cyan', to: '/m/merchant/tickets' },
    { key: 'about', title: '关于种草卡', desc: '版本信息与协议', icon: 'info-o', tone: 'tone-blue', to: '/m/merchant/about' }
  ] }
] : isStaff ? [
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
    { key: 'subscription', title: '订阅与版本', desc: '当前套餐、有效期、升级服务', icon: 'gem-o', tone: 'tone-yellow', badge: zhongcaokaOnly.value ? '种草卡独立版' : isBasicFree.value ? '基础免费版' : '增长版', to: '/m/merchant/subscription' },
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
  if (zhongcaokaOnly.value) return '种草卡独立版 · 评价宣传获客'
  if (isBasicFree.value) return '基础免费版 · 基础功能已开通'
  if (state.value === 'active') return '增长版服务中'
  if (state.value === 'expired') return '订阅已到期 · 在途订单可处理'
  if (state.value === 'paused') return '业务已暂停'
  return '账号状态待确认'
})
const onboardingValue = computed(() => {
  if (isMerchantOnboardingRejected(merchant.value)) return '历史待处理'
  if (isMerchantPending(merchant.value)) return '待平台处置'
  if (zhongcaokaOnly.value) return '种草卡独立版'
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
.merchant-mine { min-height: calc(100vh - 50px); padding: 0 var(--sq-page-padding) 88px; background: linear-gradient(180deg, var(--sq-tone-blue-bg) 0, var(--sq-soft-blue-bg) 220px, var(--sq-page-bg) 380px); color: var(--sq-text); box-sizing: border-box; font-family: var(--sq-font-family); }
.mine-hero { display: flex; align-items: center; justify-content: space-between; margin: 0 calc(-1 * var(--sq-page-padding)) var(--sq-card-gap); padding: calc(var(--sq-space-3) + var(--sq-safe-top)) var(--sq-page-padding) var(--sq-space-4); background: var(--sq-hero-gradient); color: #fff; border-radius: 0 0 var(--sq-radius-hero-bottom) var(--sq-radius-hero-bottom); }
.mine-hero h1 { margin: 0; font-size: var(--sq-font-display); line-height: var(--sq-leading-display); font-weight: var(--sq-weight-medium); }
.hero-gear { width: var(--sq-touch-min); height: var(--sq-touch-min); border: 0; border-radius: 50%; background: var(--sq-glass-on-hero); color: #fff; display: grid; place-items: center; }
.identity-card { display: flex; align-items: center; gap: var(--sq-space-3); margin-top: -24px; padding: var(--sq-card-padding); border-radius: var(--sq-radius-card); background: var(--sq-brief-gradient); color: #fff; box-shadow: var(--sq-shadow-raised); }
.mine-copy { flex: 1; min-width: 0; }
.mine-copy h2 { margin: 0; overflow: hidden; font-size: var(--sq-font-section); line-height: var(--sq-leading-section); font-weight: var(--sq-weight-medium); text-overflow: ellipsis; white-space: nowrap; }
.plan-tag { font-size: var(--sq-font-caption); font-weight: var(--sq-weight-medium); padding: 4px var(--sq-space-2); border-radius: var(--sq-radius-pill); background: var(--sq-glass-on-hero); vertical-align: 2px; }
.mine-copy p { margin: var(--sq-space-1) 0 0; color: rgba(255,255,255,.88); font-size: var(--sq-font-caption); line-height: var(--sq-leading-caption); }
.identity-sub { color: rgba(255,255,255,.72) !important; }
.identity-card .van-button { flex: none; min-height: var(--sq-touch-min); background: var(--sq-glass-on-hero); color: #fff; border-color: rgba(255,255,255,.45); }
.layout-notice { display: flex; gap: var(--sq-space-2); margin-top: var(--sq-space-3); padding: var(--sq-space-3); border: 1px solid var(--sq-soft-blue-border); border-radius: var(--sq-radius-control); background: var(--sq-soft-blue-bg); color: var(--sq-text); font-size: var(--sq-font-caption); line-height: var(--sq-leading-caption); }
.group-note { margin: var(--sq-space-3) 0 0; color: var(--sq-warning-strong); font-size: var(--sq-font-caption); line-height: var(--sq-leading-caption); }
.mine-group { margin-top: var(--sq-section-gap); }
.mine-group > h2 { margin: 0 0 var(--sq-space-3); font-size: var(--sq-font-section); line-height: var(--sq-leading-section); font-weight: var(--sq-weight-medium); color: var(--sq-navy); }
.tile-grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--sq-space-3); }
.tile-item { display: flex; min-width: 0; min-height: var(--sq-row-min-height); flex-direction: column; align-items: center; gap: var(--sq-space-2); padding: var(--sq-space-4) var(--sq-space-1) var(--sq-space-3); border: 1px solid var(--sq-border); border-radius: var(--sq-radius-card); background: var(--sq-card-bg); color: var(--sq-text); font-size: var(--sq-font-secondary); line-height: var(--sq-leading-secondary); font-weight: var(--sq-weight-medium); box-shadow: var(--sq-shadow-card); }
.tile-item small { max-width: 100%; overflow: hidden; color: var(--sq-text-secondary); font-size: var(--sq-font-caption); line-height: var(--sq-leading-caption); font-weight: var(--sq-weight-normal); text-overflow: ellipsis; white-space: nowrap; }
.tile-icon { width: 48px; height: 48px; border-radius: var(--sq-radius-control); display: grid; place-items: center; }
.row-list { border: 1px solid var(--sq-border); border-radius: var(--sq-radius-card); background: var(--sq-card-bg); overflow: hidden; box-shadow: var(--sq-shadow-card); }
.row-item { display: flex; align-items: center; gap: var(--sq-space-3); width: 100%; min-height: var(--sq-row-min-height); padding: var(--sq-space-3) var(--sq-card-padding); border: 0; border-bottom: 1px solid var(--sq-border-soft); background: var(--sq-card-bg); text-align: left; color: var(--sq-text); }
.row-item:last-child { border-bottom: 0; }
.row-item:active { background: var(--sq-soft-blue-bg); }
.row-icon { flex: none; width: 40px; height: 40px; border-radius: var(--sq-radius-control); display: grid; place-items: center; }
.row-copy { flex: 1; min-width: 0; display: grid; gap: 4px; }
.row-copy strong { font-size: var(--sq-font-body); line-height: var(--sq-leading-body); font-weight: var(--sq-weight-medium); }
.row-copy small { color: var(--sq-text-secondary); font-size: var(--sq-font-caption); line-height: var(--sq-leading-caption); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.row-badge { flex: none; padding: 4px var(--sq-space-2); border-radius: var(--sq-radius-pill); background: var(--sq-soft-blue-bg); color: var(--sq-primary-dark); font-size: var(--sq-font-caption); }
.row-arrow { color: var(--sq-text-weak); }
.tone-blue { background: var(--sq-tone-blue-bg); color: var(--sq-primary); } .tone-cyan { background: var(--sq-tone-cyan-bg); color: var(--sq-tone-cyan); }
.tone-green { background: var(--sq-tone-green-bg); color: var(--sq-success); } .tone-orange { background: var(--sq-tone-orange-bg); color: var(--sq-tone-orange); }
.tone-purple { background: var(--sq-tone-purple-bg); color: var(--sq-tone-purple); } .tone-yellow { background: var(--sq-tone-yellow-bg); color: var(--sq-tone-yellow); }
</style>
