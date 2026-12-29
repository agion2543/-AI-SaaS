<template>
  <main class="authorization-page">
    <van-nav-bar title="第三方与营销授权" left-arrow fixed placeholder @click-left="router.back()" />
    <p class="page-note">查看抖音、美团团购链接与营销消息的授权状态；撤销后停用对应团购链接并留存记录。</p>
    <AuthorizationPanel v-if="access.showAuthorizationPanel" />
    <section v-else class="state-card" role="status">
      <h2>当前账号暂不能管理授权</h2>
      <p>授权管理仅对商家管理员开放；店员账号和暂停、待处置状态下不可操作。</p>
    </section>
  </main>
</template>

<script setup>
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import AuthorizationPanel from '@/components/AuthorizationPanel.vue'
import { isMerchantStaffByToken } from '@/utils/merchantStaff'
import { mobileSubscriptionState } from '@/utils/mobileMerchantSubscription'
import { merchantSettingsAccess } from '@/utils/merchantSettingsAccess'

const router = useRouter()
const isStaff = isMerchantStaffByToken(window.localStorage)
const access = computed(() => merchantSettingsAccess(mobileSubscriptionState.value, isStaff))
</script>

<style scoped>
.authorization-page { min-height: 100vh; padding: 12px 12px 88px; background: #f7f8fa; box-sizing: border-box; }
.page-note { margin: 0 2px 4px; color: #64748b; font-size: 12px; line-height: 1.6; }
.state-card { margin-top: 12px; padding: 16px; border: 1px solid #e2e8f0; border-radius: 12px; background: #fff; }
.state-card h2 { margin: 0 0 8px; font-size: 16px; }
.state-card p { margin: 0; color: #64748b; font-size: 13px; line-height: 1.65; }
</style>
