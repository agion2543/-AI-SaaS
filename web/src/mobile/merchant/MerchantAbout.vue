<template>
  <main class="about-page">
    <SqTopBar title="关于商擎" />
    <section class="about-card">
      <van-image width="80" height="80" round :src="defaultAvatar" />
      <h1>商擎 AI 经营助手</h1>
      <p class="version">版本 1.0.0</p>
      <p>商擎为本地生活商家提供扫码点单、订单收款与 AI 经营助手。</p>
      <p>我们致力于帮助商家提升运营效率，降低经营成本，实现数字化转型升级。</p>
      <h2>核心功能</h2>
      <ul>
        <li>智能点单系统</li>
        <li>订单管理</li>
        <li>营销工具</li>
        <li>商擎 AI 经营助手</li>
        <li>数据分析</li>
      </ul>
    </section>
    <section class="link-card">
      <van-cell title="商家服务协议" is-link @click="router.push('/m/legal/merchant-agreement')" />
      <van-cell title="隐私政策" is-link @click="router.push('/m/legal/privacy')" />
      <van-cell title="订阅服务规则" is-link @click="router.push('/m/legal/subscription-rules')" />
    </section>
  </main>
</template>

<script setup>
import { computed } from 'vue'
import SqTopBar from '@/components/mobile/SqTopBar.vue'
import { useRouter } from 'vue-router'
import { merchantAvatarDataUri } from '@/utils/merchantIdentity'

const router = useRouter()
const defaultAvatar = computed(() => merchantAvatarDataUri('商擎'))
</script>

<style scoped>
.about-page { min-height: 100vh; padding: 0 0 88px; background: #f7f8fa; box-sizing: border-box; }
.about-card { margin: 12px 12px 0; padding: 16px 20px 16px; border-radius: 16px; background: #fff; text-align: center; }
.about-card h1 { margin: 16px 0 8px; font-size: 20px; }
.about-card .version { margin: 0 0 20px; color: #999; }
.about-card p { margin: 0 0 12px; color: #666; font-size: 14px; line-height: 1.8; text-align: left; }
.about-card h2 { margin: 20px 0 12px; font-size: 17px; text-align: left; }
.about-card ul { margin: 0; padding-left: 20px; color: #666; text-align: left; }
.about-card li { margin-bottom: 8px; }
.link-card { margin: 12px 12px 0; border-radius: 16px; background: #fff; overflow: hidden; }
</style>
