<template><span class="sq-pill" :class="tone"><slot /></span></template>
<script setup>defineProps({ tone: { type: String, default: 'neutral' } })</script>
<style scoped>
.sq-pill { display: inline-flex; align-items: center; padding: 2px 8px; border-radius: var(--sq-radius-pill); font-size: var(--sq-text-sm); background: var(--sq-soft-blue-bg); color: var(--sq-primary-dark); }
.sq-pill.success { background: var(--sq-success-bg); color: var(--sq-success); }
.sq-pill.warning { background: var(--sq-warning-bg); color: var(--sq-warning); }
.sq-pill.danger { background: var(--sq-danger-bg); color: var(--sq-danger); }
.sq-pill.neutral { background: var(--sq-page-bg); color: var(--sq-text-secondary); }
</style>
