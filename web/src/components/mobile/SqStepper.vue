<template>
  <div class="sq-stepper">
    <button type="button" aria-label="减少" :disabled="modelValue <= min" @click="change(-1)">−</button>
    <span>{{ modelValue }}</span>
    <button type="button" aria-label="增加" :disabled="max !== undefined && modelValue >= max" @click="change(1)">＋</button>
  </div>
</template>
<script setup>
const props = defineProps({ modelValue: { type: Number, default: 0 }, min: { type: Number, default: 0 }, max: { type: Number, default: undefined } })
const emit = defineEmits(['update:modelValue', 'change'])
function change(delta) {
  const next = Math.max(props.min, props.max === undefined ? props.modelValue + delta : Math.min(props.max, props.modelValue + delta))
  if (next !== props.modelValue) { emit('update:modelValue', next); emit('change', delta) }
}
</script>
<style scoped>
.sq-stepper { display: flex; align-items: center; gap: 12px; }
.sq-stepper button { width: var(--sq-touch-min); height: var(--sq-touch-min); border-radius: 50%; border: 1px solid var(--sq-border); background: var(--sq-soft-blue-bg); color: var(--sq-primary); font-size: 20px; }
.sq-stepper button:disabled { opacity: .35; }
.sq-stepper span { min-width: 20px; text-align: center; font-variant-numeric: tabular-nums; color: var(--sq-text); }
</style>
