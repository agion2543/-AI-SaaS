<template>
  <div class="legal-page">
    <article v-if="doc" class="legal-card">
      <p class="legal-eyebrow">商擎 · 合规文件草案</p>
      <h1>{{ doc.title }}</h1>
      <p class="legal-meta">版本 {{ LEGAL_DOCS_VERSION }} · 生效日期 {{ LEGAL_DOCS_EFFECTIVE_DATE }} · 待律师审核</p>
      <p class="legal-summary">{{ doc.summary }}</p>
      <section v-for="[heading, body] in doc.sections" :key="heading">
        <h2>{{ heading }}</h2>
        <p>{{ body }}</p>
      </section>
      <nav class="legal-nav">
        <router-link v-for="item in legalDocs" :key="item.key" :to="`${basePath}/${item.key}`">{{ item.title }}</router-link>
      </nav>
    </article>
    <article v-else class="legal-card">
      <h1>文件不存在</h1>
      <p>请选择要查看的合规文件：</p>
      <nav class="legal-nav">
        <router-link v-for="item in legalDocs" :key="item.key" :to="`${basePath}/${item.key}`">{{ item.title }}</router-link>
      </nav>
    </article>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { LEGAL_DOCS_EFFECTIVE_DATE, LEGAL_DOCS_VERSION, legalDocByKey, legalDocs } from '../../utils/legalDocs'

const route = useRoute()
const doc = computed(() => legalDocByKey(route.params.doc))
const basePath = computed(() => (route.path.startsWith('/m/') ? '/m/legal' : '/legal'))
</script>

<style scoped>
.legal-page{min-height:100vh;background:#f5f7fb;padding:24px 16px;box-sizing:border-box}
.legal-card{max-width:820px;margin:0 auto;background:#fff;border:1px solid #e2eaf4;border-radius:12px;box-shadow:none;padding:28px;color:#172b4d}
.legal-eyebrow{margin:0;color:#2563eb;font-size:12px;font-weight:800}
.legal-card h1{margin:8px 0 6px;font-size:26px}
.legal-meta{margin:0;color:#b45309;font-size:13px}
.legal-summary{color:#64748b;line-height:1.7}
.legal-card h2{margin:22px 0 8px;font-size:16px}
.legal-card section p{margin:0;color:#334155;line-height:1.85;font-size:14px}
.legal-nav{display:flex;flex-wrap:wrap;gap:14px;margin-top:28px;padding-top:16px;border-top:1px solid #e2eaf4}
.legal-nav a{color:#2563eb;font-size:13px;text-decoration:none}
@media(max-width:650px){.legal-card{padding:20px 16px}.legal-card h1{font-size:22px}}
</style>
