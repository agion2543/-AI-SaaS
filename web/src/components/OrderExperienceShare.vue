<template>
  <section v-if="config" class="entry">
    <div><strong>分享本次消费体验</strong><p>整理本次真实感受。</p></div>
    <SqButton variant="secondary" @click="visible = true; actions.recordEntry()">整理体验</SqButton>
    <van-popup v-model:show="visible" position="bottom" round class="share-popup">
      <div class="popup-close"><button type="button" aria-label="关闭分享" @click="visible = false">关闭</button></div>
      <CustomerExperienceShare
        v-if="visible"
        :key="storeId"
        :store-name="config.store_name"
      :logo-url="config.logo_url || ''"
      :intro="config.intro || ''"
      :brand-color="config.brand_color || ''"
      :order-entry-url="config.order_entry_url || ''"
        source="shangqing"
        :store-id="storeId"
        :items="items"
        :order-details="orderDetails"
        :platforms="experiencePlatforms(config.platforms)"
        @event="actions.onEvent"
        @open-platform="actions.openPlatform"
        @close="visible = false"
      />
    </van-popup>
  </section>
</template>

<script setup>
import { ref, watch } from 'vue'
import CustomerExperienceShare from '@/components/CustomerExperienceShare.vue'
import SqButton from '@/components/mobile/SqButton.vue'
import { fetchPublicExperienceShare } from '@/api/modules'
import { createExperienceActions, experiencePlatforms } from '@/utils/experienceShareClient'
const emit = defineEmits(['availability'])
const props = defineProps({
  storeId: { type: Number, required: true },
  items: { type: Array, default: () => [] },
  orderDetails: { type: Object, default: null },
})
const config = ref(null)
const visible = ref(false)
let version = 0
const actions = createExperienceActions(() => props.storeId, 'order')
watch(() => props.storeId, async (id) => {
  const current = ++version
  config.value = null
  visible.value = false
  emit('availability', null)
  if (!id) { emit('availability', false); return }
  try {
    const res = await fetchPublicExperienceShare(id)
    if (current === version) {
      config.value = res?.data || null
      emit('availability', Boolean(config.value))
    }
  } catch {
    // Disabled or unavailable: keep the optional entry hidden.
    if (current === version) emit('availability', false)
  }
}, { immediate: true })
</script>

<style scoped>
.entry{display:flex;align-items:center;justify-content:space-between;gap: 12px;margin-top: 8px;padding: 12px 16px;border:1px solid var(--sq-border);border-radius: var(--sq-radius-control);background:var(--sq-card-bg);color:var(--sq-text)}
.entry p{margin: 4px 0 0;color:var(--sq-text-secondary);font-size: 12px}
.share-popup{max-height:92dvh;overflow:auto;border-radius: var(--sq-radius-card-lg) var(--sq-radius-card-lg) 0 0}.popup-close{position:sticky;top:0;z-index:2;display:flex;justify-content:flex-end;padding: 8px 12px 0;background:var(--sq-page-bg)}.popup-close button{border:0;background:transparent;color:var(--sq-primary-dark);min-width:var(--sq-touch-min);min-height:var(--sq-touch-min);font:inherit;font-size: var(--sq-text-base)}
</style>
