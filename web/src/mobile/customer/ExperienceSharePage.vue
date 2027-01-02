<template>
  <div class="page">
    <div v-if="loading" class="loading" role="status"><div class="skeleton head"></div><div class="skeleton line"></div><div class="skeleton line short"></div><p>正在读取门店分享入口…</p></div>
    <div v-else-if="error" class="message">
      <h2>分享入口暂不可用</h2>
      <SqState type="error" text="门店可能尚未开启分享，请联系门店或稍后重试。" @retry="load" />
    </div>
    <section v-else-if="config?.paused" class="thanks" aria-label="谢谢惠顾">
      <small>{{ config.store_name }}</small>
      <h1>{{ config.thanks_title || '谢谢惠顾' }}</h1>
      <p>{{ config.thanks_message || '感谢您的光临，祝您用餐愉快。' }}</p>
    </section>
    <CustomerExperienceShare
      v-else-if="config"
      :store-name="config.store_name"
      :logo-url="config.logo_url || ''"
      :intro="config.intro || ''"
      :brand-color="config.brand_color || ''"
      :order-entry-url="config.order_entry_url || ''"
      :store-id="config.store_id"
      :entries="config.entries || []"
      :coupon-offer="config.coupon_offer || null"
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
import SqState from '@/components/mobile/SqState.vue'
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
    if (current === version) { config.value = res?.data || null; if (config.value && !config.value.paused) void actions.recordEntry() }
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
.page{min-height:100dvh;background:var(--sq-page-bg)}
.loading{max-width:520px;margin: 0 auto;padding: 16px;display:grid;gap: 12px;color:var(--sq-text-secondary);font-size: var(--sq-text-md)}
.skeleton{border-radius: var(--sq-radius-card);background:var(--sq-soft-blue-border)}
.skeleton.head{height:104px;background:var(--sq-hero-gradient);opacity:.85}
.skeleton.line{height:56px}.skeleton.short{width:60%}
.message{max-width:520px;margin: 0 auto;padding: 32px 20px;color:var(--sq-text);display:grid;gap: 10px}
.message h2{margin: 0;font-size: var(--sq-text-emphasis)}
.thanks{max-width:520px;margin:0 auto;padding:32px 20px;box-sizing:border-box}
.thanks small{color:var(--sq-text-secondary)}
.thanks h1{margin:12px 0 8px;padding:32px 20px;border-radius:var(--sq-radius-card);background:var(--sq-hero-gradient);color:white;text-align:center;font-size:28px}
.thanks p{margin:0;text-align:center;color:var(--sq-text-secondary);line-height:1.7}
</style>
