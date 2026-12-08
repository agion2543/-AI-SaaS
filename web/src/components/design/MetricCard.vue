<template>
  <article class="ds-metric-card" :class="tone">
    <span>{{ label }}</span>
    <strong>{{ value }}</strong>
    <small v-if="hint">{{ hint }}</small>
  </article>
</template>

<script setup>
defineProps({
  label: { type: String, required: true },
  value: { type: [String, Number], required: true },
  hint: { type: String, default: '' },
  tone: { type: String, default: '' }
})
</script>

<style scoped>
.ds-metric-card {
  min-height: 104px;
  padding: 14px 16px;
  border: 1px solid #dce8f5;
  border-radius: 12px;
  background: #fff;
  box-shadow: none;
}

.ds-metric-card.primary {
  background: #eff6ff;
}

.ds-metric-card.cyan {
  background: #eff6ff;
}

.ds-metric-card.success {
  background: #f0fdf4;
}

.ds-metric-card.warning {
  background: #fff7ed;
}

span {
  display: block;
  color: #64748b;
  font-size: 12px;
  line-height: 1.4;
}

strong {
  display: block;
  margin: 8px 0 6px;
  color: #0f172a;
  font-size: 26px;
  letter-spacing: 0;
  line-height: 1.1;
}

small {
  display: block;
  color: #64748b;
  line-height: 1.5;
  font-size: 12px;
}
</style>
