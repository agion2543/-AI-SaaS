<template>
  <div v-if="visible" class="ai-first-notice" role="dialog" aria-label="AI 服务告知">
    <div class="ai-first-notice__card">
      <strong>AI 服务告知</strong>
      <p>AI 仅提供辅助建议、文案草稿与数据分析参考，输出可能存在错误；请人工审核后再对外发布或使用，发布内容的合规责任由商家承担。</p>
      <div class="ai-first-notice__actions">
        <router-link :to="legalPath">查看《AI 服务告知》</router-link>
        <button type="button" @click="acknowledge">我知道了</button>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, ref } from 'vue'
import { useRoute } from 'vue-router'
import { AI_NOTICE_STORAGE_KEY, LEGAL_DOCS_VERSION } from '../utils/legalDocs'

const route = useRoute()
const visible = ref(localStorage.getItem(AI_NOTICE_STORAGE_KEY) !== LEGAL_DOCS_VERSION)
const legalPath = computed(() => (route.path.startsWith('/m/') ? '/m/legal/ai-notice' : '/legal/ai-notice'))
const acknowledge = () => {
  localStorage.setItem(AI_NOTICE_STORAGE_KEY, LEGAL_DOCS_VERSION)
  visible.value = false
}
</script>

<style scoped>
.ai-first-notice{position:fixed;inset:0;z-index:3000;display:grid;place-items:center;background:rgba(15,23,42,.45);padding:20px;box-sizing:border-box}
.ai-first-notice__card{width:min(440px,100%);background:#fff;border-radius:12px;box-shadow:none;padding:22px;color:#172b4d}
.ai-first-notice__card p{color:#475569;line-height:1.75;font-size:14px}
.ai-first-notice__actions{display:flex;justify-content:space-between;align-items:center;gap:12px;margin-top:16px}
.ai-first-notice__actions a{color:#2563eb;font-size:13px;text-decoration:none}
.ai-first-notice__actions button{border:0;border-radius:8px;background:#2563eb;color:#fff;padding:9px 18px;cursor:pointer}
</style>
