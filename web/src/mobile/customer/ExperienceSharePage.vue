<template>
  <div class="page">
    <div v-if="loading" class="loading" role="status"><div class="skeleton head"></div><div class="skeleton line"></div><div class="skeleton line short"></div><p>正在读取门店分享入口…</p></div>
    <div v-else-if="error" class="message" role="alert">
      <h2>分享入口暂不可用</h2><p>门店可能尚未开启分享，请联系门店或稍后重试。</p>
      <button @click="load">重试</button>
    </div>
    <CustomerExperienceShare
      v-else-if="config"
      :store-name="config.store_name"
      :logo-url="config.logo_url || ''"
      :intro="config.intro || ''"
      :brand-color="config.brand_color || ''"
      :order-entry-url="config.order_entry_url || ''"
      :store-address="config.store_address"
      :business-hours="config.business_hours"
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
const actions = createExperienceActions(() => config.value?.store_id, 'table')
async function load() {
  const current = ++version
  loading.value = true
  error.value = false
  config.value = null
  try {
    const res = await fetchPublicExperienceShare(route.params.storeId, true)
    if (current === version) { config.value = res?.data || null; if (config.value) void actions.recordEntry() }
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
.page{min-height:100vh;background:#f4f7fc}.loading{max-width:520px;margin:0 auto;padding:14px;display:grid;gap:12px;color:#64748b;font-size:13px}.skeleton{border-radius:14px;background:#e3e9f4}.skeleton.head{height:104px}.skeleton.line{height:56px}.skeleton.short{width:60%}.message{max-width:520px;margin:0 auto;padding:28px 20px;color:#334155;display:grid;gap:10px}.message button{padding:10px 16px;min-height:44px;border:1px solid #cbd5e1;border-radius:10px;background:white;justify-self:start}
</style>
