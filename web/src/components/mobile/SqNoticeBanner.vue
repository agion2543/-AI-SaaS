<template><p class="sq-notice" :class="tone"><van-icon v-if="icon" :name="icon" /><span><slot /></span></p></template>
<script setup>defineProps({ tone: { type: String, default: 'info' }, icon: { type: String, default: '' } })</script>
<style scoped>
.sq-notice { display: flex; gap: 7px; align-items: flex-start; margin: 12px 0 0; padding: 10px 12px; border-radius: var(--sq-radius-control); background: var(--sq-soft-blue-bg); color: var(--sq-navy); font-size: var(--sq-text-md); line-height: var(--sq-line-height); }
.sq-notice.warning { background: var(--sq-warning-bg); color: var(--sq-warning); }
.sq-notice.danger { background: var(--sq-danger-bg); color: var(--sq-danger); }
</style>
