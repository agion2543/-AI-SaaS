<template>
  <article class="sq-order-card" @click="$emit('click')">
    <div class="sq-order-head">
      <SqStatusPill :tone="statusTone">{{ statusText }}</SqStatusPill>
      <strong class="sq-order-title">{{ title }}</strong>
      <span v-if="amount" class="sq-order-amount">{{ amountLabel }} <strong>{{ amount }}</strong></span>
    </div>
    <p v-if="summary" class="sq-order-summary">{{ summary }}</p>
    <div v-if="meta.length" class="sq-order-meta"><span v-for="(item, i) in meta" :key="i">{{ item }}</span></div>
    <p v-if="refundText" class="sq-order-refund">{{ refundText }}</p>
    <slot name="actions" />
    <p v-if="hint" class="sq-order-hint">{{ hint }}</p>
  </article>
</template>
<script setup>
import SqStatusPill from './SqStatusPill.vue'
// 订单卡统一渲染（UI批4）：金额口径/状态文案由调用方传入，本组件只排版。
defineProps({
  statusText: { type: String, default: '' },
  statusTone: { type: String, default: 'neutral' },
  title: { type: String, default: '' },
  amountLabel: { type: String, default: '' },
  amount: { type: String, default: '' },
  summary: { type: String, default: '' },
  meta: { type: Array, default: () => [] },
  refundText: { type: String, default: '' },
  hint: { type: String, default: '' }
})
defineEmits(['click'])
</script>
<style scoped>
.sq-order-card { padding: 11px 12px 10px; border: 1px solid var(--sq-border); border-radius: var(--sq-radius-card); background: var(--sq-card-bg); box-shadow: var(--sq-shadow-card); color: var(--sq-text); box-sizing: border-box; cursor: pointer; }
.sq-order-head { display: flex; align-items: center; gap: 8px; min-width: 0; }
.sq-order-title { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: var(--sq-text-base); }
.sq-order-amount { margin-left: auto; flex: none; color: var(--sq-text-secondary); font-size: var(--sq-text-sm); font-variant-numeric: tabular-nums; }
.sq-order-amount strong { font-size: var(--sq-text-card-title); color: var(--sq-text); }
.sq-order-summary { margin: 7px 0 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: var(--sq-text-md); color: var(--sq-text-secondary); }
.sq-order-meta { display: flex; gap: 10px; margin-top: 6px; font-size: var(--sq-text-sm); color: var(--sq-text-weak); white-space: nowrap; overflow: hidden; }
.sq-order-refund { margin: 5px 0 0; text-align: right; font-size: var(--sq-text-sm); color: var(--sq-warning); }
.sq-order-card :deep(.sq-order-actions) { margin-top: 9px; }
.sq-order-hint { margin: 7px 0 0; font-size: var(--sq-text-sm); line-height: 1.5; color: var(--sq-warning-strong); }
</style>
