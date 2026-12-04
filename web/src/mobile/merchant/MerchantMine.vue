<template>
  <main class="merchant-mine">
    <van-nav-bar title="我的" />

    <section class="mine-section" aria-label="账户与服务">
      <van-cell-group inset>
        <van-cell
          title="账号与版本"
          :value="onboardingValue"
          :label="onboardingLabel"
          is-link
          to="/m/merchant/subscription"
        />
        <van-cell
          title="快速开通"
          label="检查门店、商品、桌码、收款和提醒配置"
          is-link
          to="/m/merchant/quick-onboarding"
        />
        <van-cell
          title="我的工单"
          label="向平台提交问题，查看处理进度与回复"
          is-link
          to="/m/merchant/tickets"
        />
        <van-cell
          v-if="canWrite"
          title="账户与设置"
          label="商家资料、账号安全与其他设置"
          is-link
          to="/m/merchant/settings"
        />
        <van-cell
          title="订阅与业务状态"
          label="基础免费版可直接使用，增长功能可升级"
          is-link
          to="/m/merchant/subscription"
        />
        <van-cell
          title="顾客列表"
          :label="isBasicFree ? '增长版：顾客名单、复购与沉睡分层' : '查看顾客、复购与沉睡分层'"
          is-link
          to="/m/merchant/customers"
        />
      </van-cell-group>
    </section>
  </main>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { fetchMerchantInfo } from '@/api/modules'
import { isMerchantOnboardingRejected, isMerchantPending } from '@/utils/merchantOnboarding'
import { cachedMobileMerchantSubscriptionState, mobileSubscriptionActions } from '@/utils/mobileMerchantSubscription'

const merchant = ref({})
const cachedState = cachedMobileMerchantSubscriptionState()
const canWrite = mobileSubscriptionActions(cachedState).canWriteBusiness
const isBasicFree = computed(() => merchant.value.subscription_status === 'free' || cachedState === 'free')

const onboardingValue = computed(() => {
  if (isMerchantOnboardingRejected(merchant.value)) return '历史待处理'
  if (isMerchantPending(merchant.value)) return '待平台处置'
  if (isBasicFree.value) return '基础免费版'
  return '正常'
})

const onboardingLabel = computed(() => {
  if (isMerchantOnboardingRejected(merchant.value)) return `拒绝原因：${merchant.value.review_reason}`
  if (isMerchantPending(merchant.value)) return '历史账号需平台处置；新注册默认基础免费'
  if (isBasicFree.value) return '基础功能已开通，无需等待审核'
  return '账号状态正常'
})

onMounted(async () => {
  try {
    const response = await fetchMerchantInfo()
    merchant.value = response?.data?.merchant || {}
  } catch {
    merchant.value = {}
  }
})
</script>

<style scoped>
.merchant-mine {
  min-height: 100vh;
  padding: 12px 0 76px;
  background: #f7f8fa;
}

.mine-section {
  margin-top: 12px;
}
</style>
