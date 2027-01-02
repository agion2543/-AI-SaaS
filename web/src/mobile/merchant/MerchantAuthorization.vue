<template>
  <main class="authorization-page">
    <SqTopBar title="第三方与营销授权" />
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
import SqTopBar from '@/components/mobile/SqTopBar.vue'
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
.authorization-page { min-height: 100vh; padding: 0 0 88px; background: #f7f8fa; box-sizing: border-box; }
.authorization-page > .auth-panel { margin: 8px 12px 0; }
.page-note { margin: 12px 16px 4px; color: #64748b; font-size: 12px; line-height: 1.6; }
.state-card { margin: 12px 12px 0; padding: 16px; border: 1px solid #e2e8f0; border-radius: 12px; background: #fff; }
.state-card h2 { margin: 0 0 8px; font-size: 17px; }
.state-card p { margin: 0; color: #64748b; font-size: 14px; line-height: 1.65; }
</style>
