<template>
  <nav class="share-subnav">
    <button type="button" :class="{ active: active === 'overview' }" :aria-current="active === 'overview' ? 'page' : undefined" @click="router.push('/merchant/share/overview')">看数</button>
    <button type="button" :class="{ active: active === 'settings' }" :aria-current="active === 'settings' ? 'page' : undefined" @click="router.push('/merchant/share/settings')">设置</button>
    <button type="button" :class="{ active: active === 'review' }" :aria-current="active === 'review' ? 'page' : undefined" @click="router.push('/merchant/share/review')">复盘</button>
  </nav>
</template>

<script setup>
import { useRouter } from 'vue-router'

defineProps({ active: { type: String, required: true } })
const router = useRouter()
</script>

<style scoped>
.share-subnav {
  --motion-ease: cubic-bezier(0.22, 1, 0.36, 1);
  display: flex;
  gap: 4px;
  padding: 4px;
  border: 1px solid #dce8f5;
  border-radius: 12px;
  background: #fff;
  box-shadow: none;
  width: fit-content;
  max-width: 100%;
  overflow-x: auto;
}

.share-subnav button {
  flex: none;
  border: none;
  border-radius: 8px;
  padding: 8px 20px;
  background: transparent;
  color: #475569;
  font-size: 14px;
  font-weight: 600;
  cursor: pointer;
  transition: transform 150ms var(--motion-ease);
}

.share-subnav button:active {
  transform: scale(0.98);
}

.share-subnav button.active {
  color: #fff;
  background: #2563eb;
}

@media (prefers-reduced-motion: reduce) {
  .share-subnav button { transition: none; }
}
</style>
