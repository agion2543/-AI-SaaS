<template>
  <div class="ops-chart">
    <div class="ops-chart__legend">
      <button v-for="s in series" :key="s.name" type="button" :class="{ off: hidden.has(s.name) }" @click="toggle(s.name)">
        <i :style="{ background: s.color }"></i>{{ s.name }}
      </button>
      <small>各线按自身峰值归一化看走势，悬停看真实值</small>
    </div>
    <svg :viewBox="`0 0 ${W} ${H}`" preserveAspectRatio="none" role="img">
      <line v-for="g in 4" :key="g" x1="0" :x2="W" :y1="H * g / 5" :y2="H * g / 5" class="ops-chart__grid" />
      <template v-for="s in visible" :key="s.name">
        <polyline :points="points(s)" fill="none" :stroke="s.color" stroke-width="2.5" stroke-linejoin="round" stroke-linecap="round" vector-effect="non-scaling-stroke" />
        <circle v-for="(v, i) in s.values" :key="i" :cx="x(i)" :cy="y(s, v)" r="3.5" :fill="s.color">
          <title>{{ labels[i] }} · {{ s.name }} {{ s.format ? s.format(v) : v }}</title>
        </circle>
      </template>
    </svg>
    <div class="ops-chart__labels"><span v-for="l in labels" :key="l">{{ l }}</span></div>
  </div>
</template>
<script setup>
import { computed, ref } from 'vue'
const props = defineProps({ labels: { type: Array, default: () => [] }, series: { type: Array, default: () => [] } })
const W = 720; const H = 180; const PAD = 14
const hidden = ref(new Set())
const toggle = (name) => { const next = new Set(hidden.value); next.has(name) ? next.delete(name) : next.add(name); hidden.value = next }
const visible = computed(() => props.series.filter(s => !hidden.value.has(s.name)))
const x = (i) => props.labels.length <= 1 ? W / 2 : PAD + i * (W - PAD * 2) / (props.labels.length - 1)
const y = (s, v) => { const max = Math.max(...s.values, 1); return H - PAD - (v / max) * (H - PAD * 2) }
const points = (s) => s.values.map((v, i) => `${x(i)},${y(s, v)}`).join(' ')
</script>
<style scoped>
.ops-chart svg { width: 100%; height: 180px; display: block; }
.ops-chart__grid { stroke: #e8eef6; stroke-width: 1; }
.ops-chart__legend { display: flex; flex-wrap: wrap; gap: 8px 14px; align-items: center; margin-bottom: 8px; }
.ops-chart__legend button { border: 0; background: none; cursor: pointer; font-size: 13px; color: var(--text); display: inline-flex; gap: 6px; align-items: center; padding: 2px 0; }
.ops-chart__legend button i { width: 18px; height: 3px; border-radius: 2px; display: inline-block; }
.ops-chart__legend button.off { opacity: .35; }
.ops-chart__legend small { color: var(--muted); font-size: 12px; }
.ops-chart__labels { display: flex; justify-content: space-between; color: var(--muted); font-size: 12px; margin-top: 4px; }
</style>
