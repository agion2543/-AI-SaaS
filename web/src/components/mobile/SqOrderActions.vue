<template>
  <div v-if="actions.length" class="sq-order-actions" :class="layout" @click.stop>
    <button
      v-for="action in actions"
      :key="action.key"
      type="button"
      class="sq-order-action"
      :class="[action.tone || 'plain', { block: layout === 'stack' }]"
      :disabled="action.disabled || action.loading"
      @click="$emit('action', action.key)"
    >{{ action.loading ? '处理中…' : action.label }}</button>
  </div>
</template>
<script setup>
// 订单动作统一渲染（UI批4）：可见条件/权限/状态机由调用方算好传入，本组件只渲染。
defineProps({
  actions: { type: Array, default: () => [] },
  layout: { type: String, default: 'row' }
})
defineEmits(['action'])
</script>
<style scoped>
.sq-order-actions { display: flex; flex-wrap: wrap; gap: 8px; justify-content: flex-end; }
.sq-order-actions.stack { flex-direction: column; flex-wrap: nowrap; justify-content: stretch; }
.sq-order-action { min-height: var(--sq-touch-min); padding: 0 16px; border-radius: var(--sq-radius-control); border: 1px solid transparent; font-size: var(--sq-text-base); font-weight: var(--sq-weight-medium); cursor: pointer; background: var(--sq-card-bg); color: var(--sq-text); }
.sq-order-action.block { width: 100%; min-height: var(--sq-button-height); }
.sq-order-action.primary { background: var(--sq-primary); color: var(--sq-card-bg); }
.sq-order-action.success { background: var(--sq-success); color: var(--sq-card-bg); }
.sq-order-action.warning { background: var(--sq-warning); color: var(--sq-card-bg); }
.sq-order-action.danger { color: var(--sq-danger); border-color: var(--sq-border); }
.sq-order-action.plain { color: var(--sq-text-secondary); border-color: var(--sq-border); }
.sq-order-action:disabled { background: var(--sq-disabled); color: var(--sq-card-bg); border-color: transparent; cursor: default; }
</style>
