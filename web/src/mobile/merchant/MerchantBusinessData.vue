<template>
  <div class="business-data">
    <SqTopBar title="经营数据" back-to="/m/merchant/operations" />
    <main class="data-content">
      <div class="range-tabs" role="group" aria-label="时间范围">
        <button v-for="r in ranges" :key="r.key" type="button" :class="{ active: range === r.key }" @click="setRange(r.key)">{{ r.label }}</button>
      </div>
      <div v-if="range === 'custom'" class="custom-range">
        <label>开始<input v-model="customStart" type="date" aria-label="开始日期" /></label>
        <span>至</span>
        <label>结束<input v-model="customEnd" type="date" aria-label="结束日期" /></label>
        <button type="button" class="query-btn" :disabled="loading" @click="load">查询</button>
      </div>
      <p v-if="rangeError" class="range-error" role="alert">{{ rangeError }}</p>

      <SqState v-if="error && !data" type="error" :text="error" @retry="load" />
      <SqState v-else-if="loading && !data" type="loading" text="正在读取经营数据…" />
      <template v-if="data">
        <p v-if="error" class="range-error" role="alert">{{ error }}下方为上一次成功数据。</p>
        <section class="summary-card" :class="{ stale: loading }" aria-label="所选范围经营汇总">
          <div class="summary-head"><h2>{{ rangeLabel }}汇总</h2><span>{{ data.summary.start_date }} 至 {{ data.summary.end_date }}</span></div>
          <div class="summary-metrics">
            <div><span>有效订单（单）</span><strong>{{ data.summary.order_count }}</strong></div>
            <div><span>系统确认交易</span><strong>{{ formatCents(data.summary.trade_cents) }}</strong></div>
            <div><span>客单价</span><strong>{{ data.summary.order_count ? formatCents(data.summary.avg_order_cents) : '暂无' }}</strong></div>
          </div>
          <div class="summary-secondary">
            <span>系统记录退款 {{ formatCents(data.summary.refund_cents) }} · {{ data.summary.refund_count }} 笔</span>
            <span>系统记录净额 {{ formatCents(data.summary.net_cents) }}（非渠道到账）</span>
          </div>
          <p class="scope-note">全部门店 · 系统记录，按确认收款时间归集；不代表渠道实际到账、营业额或净利润。</p>
        </section>

        <SqCard large aria-labelledby="trend-title">
          <div class="card-head"><h2 id="trend-title">系统确认交易走势</h2><span>点柱看当日</span></div>
          <div class="trend" role="group" aria-label="逐日系统确认交易，可点选">
            <button v-for="(d, i) in bars" :key="d.date" type="button" class="bar"
              :class="{ selected: selectedDate === d.date }" :aria-pressed="selectedDate === d.date"
              :aria-label="`${d.date} 系统确认交易 ${formatCents(d.trade_cents)}，有效订单 ${d.order_count} 单`"
              @click="selectedDate = d.date">
              <em v-if="selectedDate === d.date">{{ formatCents(d.trade_cents) }}</em>
              <i :style="{ height: d.height + '%' }"></i>
              <span>{{ showBarLabel(i) ? d.date.slice(5) : '' }}</span>
            </button>
          </div>
          <p v-if="!trendHasData" class="scope-note">所选范围暂无系统确认交易。</p>
          <div v-if="selectedDay" class="day-detail" aria-live="polite">
            <strong>{{ selectedDay.date }}</strong>
            <span>有效订单 {{ selectedDay.order_count }} 单</span>
            <span>系统确认交易 {{ formatCents(selectedDay.trade_cents) }}</span>
            <span>客单价 {{ selectedDay.order_count ? formatCents(selectedDay.avg_order_cents) : '暂无' }}</span>
            <span>系统记录退款 {{ formatCents(selectedDay.refund_cents) }}</span>
            <span>系统记录净额 {{ formatCents(selectedDay.net_cents) }}</span>
          </div>
        </SqCard>

        <SqCard large aria-labelledby="daily-title">
          <div class="card-head"><h2 id="daily-title">逐日明细</h2><span>系统记录</span></div>
          <div class="daily-head"><span>日期</span><span>订单</span><span>系统确认交易</span><span>客单价</span></div>
          <button v-for="d in dailyRows" :key="d.date" type="button" class="daily-row" :class="{ selected: selectedDate === d.date }" @click="selectedDate = d.date">
            <span>{{ d.date.slice(5) }}</span><span>{{ d.order_count }} 单</span>
            <span>{{ formatCents(d.trade_cents) }}</span>
            <span>{{ d.order_count ? formatCents(d.avg_order_cents) : '暂无' }}</span>
          </button>
        </SqCard>

        <SqCard v-if="products.length" large aria-labelledby="products-title">
          <div class="card-head"><h2 id="products-title">商品表现</h2><span>按系统记录金额</span></div>
          <div v-for="p in products" :key="p.name" class="product-row">
            <span class="product-name">{{ p.name }}<small>{{ p.quantity }} 份 · {{ p.order_count }} 单</small></span>
            <strong>{{ formatCents(p.amount_cents) }}</strong>
          </div>
          <p class="scope-note">有效交易明细聚合，退款不回冲商品销量与金额。</p>
        </SqCard>
      </template>
    </main>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { fetchMerchantOverview } from '@/api/modules'
import { BUSINESS_DATA_RANGES, businessDataBars, businessDataRequest } from '@/utils/businessData'
import { overviewScopeMatches } from '@/utils/merchantHomeMetrics'
import { createLatestRequestGuard } from '@/utils/latestRequest'
import { formatCents } from '@/utils/productPricing'
import SqTopBar from '@/components/mobile/SqTopBar.vue'
import SqCard from '@/components/mobile/SqCard.vue'
import SqState from '@/components/mobile/SqState.vue'

const ranges = BUSINESS_DATA_RANGES
const range = ref('today')
const customStart = ref('')
const customEnd = ref('')
const data = ref(null)
const loading = ref(false)
const error = ref('')
const rangeError = ref('')
const selectedDate = ref('')
const guard = createLatestRequestGuard()

const rangeLabel = computed(() => ranges.find(r => r.key === range.value)?.label || '')
const bars = computed(() => businessDataBars(data.value?.trend || []))
const trendHasData = computed(() => bars.value.some(d => Number(d.trade_cents || 0) > 0))
const selectedDay = computed(() => bars.value.find(d => d.date === selectedDate.value) || null)
const dailyRows = computed(() => [...bars.value].reverse())
const products = computed(() => (data.value?.summary?.products || []).slice(0, 10))
// 30 天柱下日期隔 5 天标一个，避免 360 宽堆叠；首尾必标。
function showBarLabel(i) {
  const n = bars.value.length
  if (n <= 8) return true
  return i === 0 || i === n - 1 || i % 5 === 4
}

async function load() {
  const req = businessDataRequest(range.value, { startDate: customStart.value, endDate: customEnd.value })
  if (req.error) { rangeError.value = req.error; return }
  rangeError.value = ''
  loading.value = true
  const token = guard.begin()
  try {
    const res = await fetchMerchantOverview(req.params)
    if (!guard.isCurrent(token)) return
    const payload = res?.data || null
    if (!payload || !overviewScopeMatches(payload.summary, req.scope) || !Array.isArray(payload.trend)) {
      throw new Error('经营数据响应范围无法确认')
    }
    data.value = payload
    error.value = ''
    // 默认选中范围最后一天（今日/昨日即当日，近7/30天即今天）。
    selectedDate.value = payload.trend[payload.trend.length - 1]?.date || ''
  } catch {
    if (!guard.isCurrent(token)) return
    error.value = '经营数据加载失败，请重试。'
  } finally {
    if (guard.isCurrent(token)) loading.value = false
  }
}
function setRange(key) {
  range.value = key
  if (key !== 'custom') load()
  else if (customStart.value && customEnd.value) load()
}
onMounted(load)
</script>

<style scoped>
.business-data { min-height: 100dvh; background: var(--sq-page-bg); color: var(--sq-text); }
.data-content { padding: 12px var(--sq-page-padding) 80px; box-sizing: border-box; }
.range-tabs { display: grid; grid-template-columns: repeat(5, minmax(0, 1fr)); overflow: hidden; margin-bottom: 12px; border: 1px solid var(--sq-border); border-radius: var(--sq-radius-control); background: var(--sq-card-bg); }
.range-tabs button { min-height: var(--sq-touch-min); padding: 8px 0; border: 0; background: none; color: var(--sq-text-secondary); font-size: clamp(12px, 3.3vw, 14px); white-space: nowrap; }
.range-tabs button.active { background: var(--sq-primary); color: #fff; font-weight: var(--sq-weight-medium); }
.custom-range { display: flex; align-items: flex-end; gap: 8px; margin-bottom: 12px; }
.custom-range label { flex: 1; min-width: 0; color: var(--sq-text-secondary); font-size: var(--sq-text-xs); }
.custom-range input { box-sizing: border-box; width: 100%; min-height: var(--sq-touch-min); margin-top: 4px; padding: 8px; border: 1px solid var(--sq-border); border-radius: var(--sq-radius-control); background: var(--sq-card-bg); color: var(--sq-text); font-size: var(--sq-text-md); }
.custom-range > span { padding-bottom: 12px; color: var(--sq-text-weak); }
.query-btn { flex: none; min-height: var(--sq-touch-min); padding: 8px 16px; border: 0; border-radius: var(--sq-radius-control); background: var(--sq-primary); color: #fff; font-size: var(--sq-text-md); }
.range-error { margin: 0 0 12px; color: var(--sq-warning); font-size: var(--sq-text-sm); }
.summary-card { margin-bottom: var(--sq-card-gap); padding: 16px; border-radius: var(--sq-radius-card-lg); background: var(--sq-hero-gradient); color: #fff; }
.summary-card.stale { opacity: .55; }
.summary-head { display: flex; align-items: baseline; justify-content: space-between; gap: 8px; }
.summary-head h2 { margin: 0; font-size: var(--sq-text-emphasis); }
.summary-head span { color: var(--sq-text-on-hero); font-size: var(--sq-text-xs); white-space: nowrap; }
.summary-metrics { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); margin-top: 16px; }
.summary-metrics > div { min-width: 0; padding: 0 12px; }
.summary-metrics > div:first-child { padding-left: 0; }
.summary-metrics > div + div { border-left: 1px solid rgba(255, 255, 255, .25); }
.summary-metrics span { display: block; overflow: hidden; color: var(--sq-text-on-hero); font-size: var(--sq-text-sm); text-overflow: ellipsis; white-space: nowrap; }
.summary-metrics strong { display: block; margin-top: 8px; overflow: hidden; font-size: var(--sq-text-page-title); font-variant-numeric: tabular-nums; text-overflow: ellipsis; white-space: nowrap; }
.summary-secondary { display: flex; flex-wrap: wrap; gap: 8px 16px; margin-top: 12px; color: var(--sq-text-on-hero); font-size: var(--sq-text-sm); }
.scope-note { margin: 8px 0 0; color: var(--sq-text-weak); font-size: var(--sq-text-xs); line-height: 1.5; }
.summary-card .scope-note { color: var(--sq-text-on-hero); }
.card-head { display: flex; align-items: baseline; justify-content: space-between; gap: 8px; }
.card-head h2 { margin: 0; color: var(--sq-navy); font-size: 17px; }
.card-head span { color: var(--sq-text-weak); font-size: var(--sq-text-xs); }
.trend { display: flex; align-items: flex-end; gap: 4px; height: 120px; margin-top: 16px; border-bottom: 1px solid var(--sq-border); }
.bar { flex: 1; display: flex; flex-direction: column; align-items: center; justify-content: flex-end; gap: 4px; height: 100%; min-width: 0; padding: 0; border: 0; background: none; color: var(--sq-text-weak); font-size: var(--sq-text-xs); }
.bar em { max-width: 100%; overflow: hidden; color: var(--sq-primary-dark); font-size: var(--sq-text-xs); font-style: normal; font-weight: var(--sq-weight-medium); text-overflow: ellipsis; white-space: nowrap; }
.bar i { display: block; width: min(28px, 90%); border-radius: 4px 4px 0 0; background: var(--sq-trend-bar); }
.bar.selected i { background: var(--sq-primary); }
.bar.selected span { color: var(--sq-primary-dark); font-weight: var(--sq-weight-medium); }
.bar span { height: 16px; line-height: 16px; white-space: nowrap; }
.day-detail { display: flex; flex-wrap: wrap; gap: 8px 16px; margin-top: 12px; padding: 12px; border-radius: var(--sq-radius-control); background: var(--sq-soft-blue-bg); color: var(--sq-text-secondary); font-size: var(--sq-text-sm); }
.day-detail strong { color: var(--sq-navy); }
.daily-head, .daily-row { display: grid; grid-template-columns: 64px 64px minmax(0, 1fr) 80px; gap: 8px; align-items: center; }
.daily-head { margin-top: 12px; padding-bottom: 8px; border-bottom: 1px solid var(--sq-border); color: var(--sq-text-weak); font-size: var(--sq-text-xs); }
.daily-row { width: 100%; min-height: var(--sq-touch-min); padding: 8px 0; border: 0; border-bottom: 1px solid var(--sq-border-soft); background: none; color: var(--sq-text); font-size: var(--sq-text-md); text-align: left; font-variant-numeric: tabular-nums; }
.daily-row:last-child { border-bottom: 0; }
.daily-row.selected { color: var(--sq-primary-dark); font-weight: var(--sq-weight-medium); }
.daily-head span:nth-child(n+3), .daily-row span:nth-child(n+3) { text-align: right; }
.product-row { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 8px 0; border-bottom: 1px solid var(--sq-border-soft); }
.product-row:last-of-type { border-bottom: 0; }
.product-name { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.product-name small { display: block; margin-top: 4px; color: var(--sq-text-weak); font-size: var(--sq-text-xs); }
.product-row strong { flex: none; font-variant-numeric: tabular-nums; }
</style>
