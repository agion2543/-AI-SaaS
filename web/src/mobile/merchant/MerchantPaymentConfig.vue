<template>
  <main class="payment-config-page">
    <van-nav-bar title="收款配置" left-arrow fixed placeholder @click-left="router.back()" />
    <p class="page-note">日常更换收款码、查看审核状态都在这里；快速开通只用于初次配置门店、商品与桌台。</p>
    <PaymentConfigPanel />
  </main>
</template>

<script setup>
import { useRouter } from 'vue-router'
import PaymentConfigPanel from '@/components/PaymentConfigPanel.vue'

const router = useRouter()
</script>

<style scoped>
.payment-config-page { min-height: 100vh; padding: 12px 12px 88px; background: #f7f8fa; box-sizing: border-box; }
.page-note { margin: 0 2px 12px; color: #64748b; font-size: 12px; line-height: 1.6; }
</style>
