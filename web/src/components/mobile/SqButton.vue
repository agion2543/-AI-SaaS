<template>
  <button type="button" class="sq-btn" :class="[variant, { block }]" :disabled="disabled" @click="$emit('click', $event)"><slot /></button>
</template>
<script setup>
defineProps({ variant: { type: String, default: 'primary' }, disabled: Boolean, block: Boolean })
defineEmits(['click'])
</script>
<style scoped>
.sq-btn { min-height: var(--sq-button-height); padding: 0 18px; border-radius: var(--sq-radius-control); font-size: var(--sq-text-base); font-weight: var(--sq-weight-medium); border: 1px solid transparent; cursor: pointer; }
.sq-btn.block { width: 100%; }
.sq-btn.primary { background: var(--sq-primary); color: #fff; }
.sq-btn.secondary { background: var(--sq-card-bg); color: var(--sq-primary); border-color: var(--sq-primary); }
.sq-btn.danger { background: var(--sq-card-bg); color: var(--sq-danger); border-color: var(--sq-border); }
.sq-btn.text { min-height: var(--sq-touch-min); padding: 0 4px; background: none; color: var(--sq-primary); font-weight: var(--sq-weight-normal); }
.sq-btn:disabled { background: var(--sq-disabled); color: #fff; border-color: transparent; }
.sq-btn.text:disabled { background: none; color: var(--sq-text-weak); }
</style>
