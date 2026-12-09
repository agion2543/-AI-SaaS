<template>
  <div>
    <div class="ops-cal">
      <button v-for="d in daily" :key="d.date" type="button" class="ops-cal__day"
        :class="{ weekend: d.is_weekend, selected: selected?.date === d.date }"
        :style="{ background: heat(d) }" :title="tip(d)" @click="selected = d">
        <span>{{ d.day }}</span><small>{{ short(d) }}</small>
        <i v-if="d.promotions?.length" class="dot" />
      </button>
    </div>
    <p v-if="selected" class="ops-note ops-cal__detail">{{ tip(selected) }}</p>
    <p v-else class="ops-note">点任意一天看当天情况；圆点=当天有进行中活动，深色边框=周末。</p>
  </div>
</template>
<script setup>
import { ref, watch } from 'vue'
const props = defineProps({ daily: { type: Array, default: () => [] }, format: { type: Function, default: (v) => v } })
const selected = ref(null)
watch(() => props.daily, (v) => { selected.value = [...v].sort((a, b) => b.trade_cents - a.trade_cents)[0] || null }, { immediate: true })
const heat = (d) => { const max = Math.max(...props.daily.map(x => x.trade_cents), 1); const a = d.trade_cents / max; return a === 0 ? '#f4f8fc' : `rgba(37,99,235,${0.12 + a * 0.68})` }
const short = (d) => d.trade_cents ? props.format(d.trade_cents) : '—'
const tip = (d) => {
  const parts = [`${d.date} ${d.weekday}${d.is_weekend ? '（周末）' : ''}`, `系统确认交易 ${props.format(d.trade_cents)}`, `${d.order_count} 单`, `客单 ${props.format(d.avg_order_cents)}`]
  if (d.promotions?.length) parts.push(`活动：${d.promotions.join('、')}`)
  if (d.group_buy_manual_count) parts.push(`团购手工录入 ${d.group_buy_manual_count} 份 ${props.format(d.group_buy_manual_cents)}`)
  if (d.new_merchants != null && d.new_merchants) parts.push(`新增注册 ${d.new_merchants} 家`)
  if (d.subscription_paid_cents) parts.push(`平台订阅付费 ${props.format(d.subscription_paid_cents)}（含人工确认）`)
  return parts.join(' · ')
}
</script>
<style scoped>
.ops-cal { display: grid; grid-template-columns: repeat(7, 1fr); gap: 6px; }
.ops-cal__day { position: relative; border: 1px solid var(--border); border-radius: 8px; padding: 8px 4px; cursor: pointer; display: grid; gap: 2px; color: var(--text); font-variant-numeric: tabular-nums; }
.ops-cal__day span { font-size: 13px; font-weight: 600; }
.ops-cal__day small { font-size: 11px; color: inherit; opacity: .75; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.ops-cal__day.weekend { border-color: #94a3b8; border-width: 2px; }
.ops-cal__day.selected { outline: 2px solid var(--brand-strong); outline-offset: 1px; }
.ops-cal__day .dot { position: absolute; top: 5px; right: 5px; width: 6px; height: 6px; border-radius: 50%; background: var(--warning); }
.ops-cal__detail { margin-top: 10px; color: var(--text); }
@media (max-width: 520px) { .ops-cal__day small { display: none; } }
</style>
