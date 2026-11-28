<template>
  <nav class="share-subnav">
    <button type="button" :class="{ active: active === 'overview' }" @click="router.push('/merchant/share/overview')">看数</button>
    <button type="button" :class="{ active: active === 'settings' }" @click="router.push('/merchant/share/settings')">设置</button>
    <button type="button" :class="{ active: active === 'review' }" @click="router.push('/merchant/share/review')">复盘</button>
  </nav>
</template>

<script setup>
import { useRouter } from 'vue-router'

defineProps({ active: { type: String, required: true } })
const router = useRouter()
</script>

<style scoped>
.share-subnav {
  display: flex;
  gap: 8px;
  padding: 6px;
  border: 1px solid rgba(148, 163, 184, 0.18);
  border-radius: 999px;
  background: rgba(255, 255, 255, 0.9);
  box-shadow: 0 16px 36px rgba(15, 23, 42, 0.06);
  width: fit-content;
}

.share-subnav button {
  border: none;
  border-radius: 999px;
  padding: 10px 22px;
  background: transparent;
  color: #475569;
  font-size: 15px;
  font-weight: 700;
  cursor: pointer;
}

.share-subnav button.active {
  color: #fff;
  background: linear-gradient(90deg, #2563eb 0%, #06b6d4 100%);
  box-shadow: 0 10px 22px rgba(37, 99, 235, 0.3);
}
</style>
