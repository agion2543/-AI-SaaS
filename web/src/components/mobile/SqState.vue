<template>
  <div class="sq-state" :class="type" :role="type === 'error' ? 'alert' : undefined">
    <van-loading v-if="type === 'loading'" size="18" color="var(--sq-primary)" />
    <span>{{ text }}</span>
    <button v-if="type === 'error'" type="button" @click="$emit('retry')">重试</button>
  </div>
</template>
<script setup>
defineProps({ type: { type: String, default: 'empty' }, text: { type: String, required: true } })
defineEmits(['retry'])
</script>
<style scoped>
.sq-state { display: flex; align-items: center; justify-content: space-between; gap: 12px; margin-top: 12px; padding: 16px; border: 1px solid var(--sq-border-soft); border-radius: var(--sq-radius-card); background: var(--sq-card-bg); box-shadow: var(--sq-shadow-card); color: var(--sq-text-secondary); font-size: var(--sq-text-md); }
.sq-state.error { background: var(--sq-warning-bg); color: var(--sq-warning); }
.sq-state button { flex: none; min-height: var(--sq-touch-min); border: 0; background: none; color: var(--sq-primary); font-size: var(--sq-text-md); }
</style>
