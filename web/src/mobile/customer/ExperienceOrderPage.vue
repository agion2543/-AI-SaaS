<template>
  <main class="page">
    <p v-if="loading" role="status">正在读取订单分享信息…</p>
    <div v-else-if="error" class="message" role="alert">
      <h2>订单分享暂不可用</h2><p>请联系门店确认分享链接。</p><button @click="load">重试</button>
    </div>
    <CustomerExperienceShare
      v-else-if="order"
      :store-name="order.store_name"
      :logo-url="order.logo_url || ''"
      :intro="order.intro || ''"
      :brand-color="order.brand_color || ''"
      :order-entry-url="order.order_entry_url || ''"
      source="external"
      :store-id="order.store_id"
      :items="externalExperienceItems(order.items)"
      :order-details="{ orderedAt: order.ordered_at, totalCents: order.total_cents }"
      :platforms="experiencePlatforms(order.platforms)"
      @event="actions.onEvent"
      @open-platform="actions.openPlatform"
      @close="goStore"
    />
  </main>
</template>

<script setup>
import { ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import CustomerExperienceShare from '@/components/CustomerExperienceShare.vue'
import { fetchPublicExperienceOrder } from '@/api/modules'
import { createExperienceActions, experiencePlatforms } from '@/utils/experienceShareClient'
import { externalExperienceItems } from '@/utils/experienceOrderDisplay'
const route = useRoute()
const router = useRouter()
const order = ref(null)
const loading = ref(true)
const error = ref(false)
let version = 0
const actions = createExperienceActions(() => order.value?.store_id, 'external')
async function load() {
  const current = ++version
  loading.value = true
  error.value = false
  order.value = null
  try {
    const res = await fetchPublicExperienceOrder(route.params.code)
    if (current === version) {
      order.value = res?.data || null
      if (!order.value) error.value = true
      else void actions.recordEntry()
    }
  } catch { if (current === version) error.value = true }
  finally { if (current === version) loading.value = false }
}
function goStore() { if (order.value?.store_id) router.push('/m/store/' + order.value.store_id) }
watch(() => route.params.code, load, { immediate: true })
</script>

<style scoped>
.page{min-height:100vh;background:#f4f7fc}.page>p,.message{padding:20px;color:#334155}
</style>
