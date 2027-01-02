<template>
  <div class="sq-metric"><span>{{ label }}</span><strong>{{ value }}</strong><small v-if="hint">{{ hint }}</small></div>
</template>
<script setup>defineProps({ label: { type: String, required: true }, value: { type: [String, Number], required: true }, hint: { type: String, default: '' } })</script>
<style scoped>
.sq-metric { min-width: 0; }
.sq-metric span { display: block; color: var(--sq-text-secondary); font-size: var(--sq-text-sm); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.sq-metric strong { display: block; margin-top: 8px; font-size: var(--sq-text-page-title); color: var(--sq-navy); font-variant-numeric: tabular-nums; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.sq-metric small { display: block; margin-top: 4px; color: var(--sq-text-weak); font-size: var(--sq-text-xs); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
