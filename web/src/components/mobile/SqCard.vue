<template><section class="sq-card" :class="{ large }"><slot /></section></template>
<script setup>defineProps({ large: Boolean })</script>
<style scoped>
.sq-card { box-sizing: border-box; width: 100%; max-width: 100%; min-width: 0; padding: var(--sq-card-padding); margin-bottom: var(--sq-card-gap); border: 1px solid var(--sq-border); border-radius: var(--sq-radius-card); background: var(--sq-card-bg); box-shadow: var(--sq-shadow-card); color: var(--sq-text); }
.sq-card.large { border-radius: var(--sq-radius-card-lg); }
</style>
