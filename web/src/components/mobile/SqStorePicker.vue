<template>
  <div v-if="stores.length === 1" class="sq-store-single">
    <van-icon name="shop-o" size="18" /><span>{{ stores[0].name }}</span>
  </div>
  <SqFilterTabs
    v-else-if="stores.length > 1"
    class="sq-store-tabs"
    :label="label"
    :options="options"
    :model-value="modelValue"
    :disabled="disabled"
    @change="select"
  />
</template>
<script setup>
import { computed } from 'vue'
import SqFilterTabs from './SqFilterTabs.vue'
// 统一选门店（设计标准 v1）：单店只显店名、多店横滑页签选中深蓝、触控 44。
// value 保持门店 id 原类型（数字/字符串由调用方数据决定）。
const props = defineProps({
  stores: { type: Array, default: () => [] },
  modelValue: { type: [String, Number], default: '' },
  label: { type: String, default: '选择门店' },
  disabled: { type: Boolean, default: false }
})
const emit = defineEmits(['update:modelValue', 'change'])
const options = computed(() => props.stores.map(s => ({ value: s.id, label: s.name || `门店 ${s.id}` })))
function select(value) {
  emit('update:modelValue', value)
  emit('change', value)
}
</script>
<style scoped>
.sq-store-single { display: flex; align-items: center; gap: var(--sq-space-2); min-height: var(--sq-touch-min); padding: 0 var(--sq-page-padding); color: var(--sq-text); font-size: var(--sq-font-body); line-height: var(--sq-leading-body); font-weight: var(--sq-weight-medium); font-family: var(--sq-font-family); box-sizing: border-box; }
.sq-store-single .van-icon { color: var(--sq-primary); }
</style>
