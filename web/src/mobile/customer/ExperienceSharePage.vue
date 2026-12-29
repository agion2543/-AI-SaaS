<template>
  <div class="page">
    <p v-if="loading" role="status">正在读取门店分享入口…</p>
    <div v-else-if="error" class="message" role="alert">
      <h2>分享入口暂不可用</h2><p>门店可能尚未开启分享，请联系门店或稍后重试。</p>
      <button @click="load">重试</button>
    </div>
    <CustomerExperienceShare
      v-else-if="config"
      :store-name="config.store_name"
      source="self_selected"
      :items="config.items || []"
      :platforms="experiencePlatforms(config.platforms)"
      @event="actions.onEvent"
      @open-platform="actions.openPlatform"
      @close="goStore"
    />
  </div>
</template>

<script setup>
import { ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import CustomerExperienceShare from '@/components/CustomerExperienceShare.vue'
import { fetchPublicExperienceShare } from '@/api/modules'
import { createExperienceActions, experiencePlatforms } from '@/utils/experienceShareClient'

const route = useRoute()
const router = useRouter()
const config = ref(null)
const loading = ref(true)
const error = ref(false)
let version = 0
const actions = createExperienceActions(() => config.value?.store_id)
async function load() {
  const current = ++version
  loading.value = true
  error.value = false
  config.value = null
  try {
    const res = await fetchPublicExperienceShare(route.params.storeId, true)
    if (current === version) config.value = res?.data || null
    if (current === version && !config.value) error.value = true
  } catch {
    if (current === version) error.value = true
  } finally {
    if (current === version) loading.value = false
  }
}
function goStore() { router.push('/m/store/' + route.params.storeId) }
watch(() => route.params.storeId, load, { immediate: true })
</script>

<style scoped>
.page{min-height:100vh;background:#f4f7fc}.page>p,.message{padding:20px;color:#334155}.message button{padding:8px 16px;border:1px solid #cbd5e1;border-radius:8px;background:white}
</style>
