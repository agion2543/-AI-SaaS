<template>
  <div class="sq-filter-tabs" role="tablist" :aria-label="label">
    <button
      v-for="item in options"
      :key="String(item.value)"
      type="button"
      role="tab"
      :aria-selected="String(modelValue) === String(item.value)"
      :class="{ active: String(modelValue) === String(item.value) }"
      :disabled="disabled"
      @click="select(item.value)"
    >{{ item.label }}</button>
  </div>
</template>
<script setup>
// 统一筛选（设计标准 v1）：横滑页签、选中深蓝、触控高 44、相邻间距 8。
defineProps({
  options: { type: Array, required: true },
  modelValue: { type: [String, Number], default: '' },
  label: { type: String, default: '筛选' },
  disabled: { type: Boolean, default: false }
})
const emit = defineEmits(['update:modelValue', 'change'])
function select(value) {
  emit('update:modelValue', value)
  emit('change', value)
}
</script>
<style scoped>
.sq-filter-tabs { display: flex; gap: var(--sq-element-gap); overflow-x: auto; padding: var(--sq-space-2) var(--sq-page-padding); scrollbar-width: none; box-sizing: border-box; }
.sq-filter-tabs::-webkit-scrollbar { display: none; }
.sq-filter-tabs button { flex: none; min-height: var(--sq-touch-min); padding: 0 var(--sq-space-4); border: 1px solid var(--sq-border); border-radius: var(--sq-radius-pill); background: var(--sq-card-bg); color: var(--sq-text-secondary); font-size: var(--sq-font-secondary); line-height: var(--sq-leading-secondary); font-family: var(--sq-font-family); }
.sq-filter-tabs button.active { border-color: var(--sq-navy); background: var(--sq-navy); color: #fff; font-weight: var(--sq-weight-medium); }
.sq-filter-tabs button:disabled { opacity: .5; }
</style>
