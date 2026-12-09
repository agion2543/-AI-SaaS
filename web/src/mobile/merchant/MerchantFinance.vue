<template>
  <div class="merchant-finance">
    <van-nav-bar title="订单汇总" left-arrow fixed placeholder @click-left="router.back()">
      <template #right><van-button size="small" plain @click="showDatePicker = true">{{ currentMonth }}</van-button></template>
    </van-nav-bar>

    <div v-if="loading" class="loading-container"><van-loading type="spinner" size="36px">加载中...</van-loading></div>

    <main v-else class="finance-content">
      <section class="summary-card" aria-label="所选月份订单汇总">
        <div class="summary-head"><h1>所选月份订单汇总</h1><span>{{ currentMonth }}</span></div>
        <div class="summary-grid">
          <div><strong>¥{{ formatPrice(stats.paidAmount) }}</strong><span>系统确认交易 L1</span></div>
          <div><strong>{{ stats.monthOrders }}</strong><span>订单数</span></div>
          <div><strong>¥{{ formatPrice(stats.avgPaidOrderAmount) }}</strong><span>系统确认客单价</span></div>
        </div>
        <button type="button" class="scope-toggle" :aria-expanded="scopeExpanded" @click="scopeExpanded = !scopeExpanded">
          <span>统计口径</span><van-icon :name="scopeExpanded ? 'arrow-up' : 'arrow-down'" />
        </button>
        <p v-if="scopeExpanded" class="scope-note">与 PC 经营分析同一口径：系统确认交易 L1=商家确认 L2+渠道验证 L3+来源未核实 L0，按确认收款时间归月；系统记录退款 R1=商家登记+渠道确认+来源未核实，按退款记录时间归月；系统记录净额=L1−R1，可为负。渠道验证/渠道确认未接入，不显示为 0。金额为系统记录，不等于渠道到账、营业额或净利润。</p>
      </section>

      <section class="finance-card">
        <h2>金额证据分级</h2>
        <div class="detail-row"><span>商家确认 L2</span><strong>¥{{ formatPrice(stats.merchantConfirmedAmount) }}</strong></div>
        <div class="detail-row"><span>来源未核实 L0</span><strong>¥{{ formatPrice(stats.unverifiedAmount) }}</strong></div>
        <div class="detail-row"><span>渠道验证 L3</span><strong>未接入</strong></div>
        <div class="detail-row"><span>系统记录退款 R1</span><strong class="expense">-¥{{ formatPrice(stats.refundAmount) }}</strong></div>
        <div class="detail-row"><span>商家登记退款</span><strong>¥{{ formatPrice(stats.manualRefundAmount) }}</strong></div>
        <div class="detail-row"><span>来源未核实退款</span><strong>¥{{ formatPrice(stats.unverifiedRefundAmount) }}</strong></div>
        <div class="detail-row"><span>渠道确认退款</span><strong>未接入</strong></div>
        <div class="detail-row"><span>系统记录净额</span><strong>¥{{ formatPrice(stats.netAmount) }}</strong></div>
      </section>

      <section class="finance-card">
        <div class="card-head"><h2>系统确认交易趋势</h2><span>月末14天</span></div>
        <div class="trend-chart">
          <div v-for="(day, index) in dailyStats" :key="index" class="trend-bar">
            <div class="bar-fill" :style="{ height: `${getBarHeight(day.orders)}%` }"><span>{{ day.orders }}</span></div>
            <small>{{ day.day }}</small>
          </div>
        </div>
      </section>

      <section class="finance-card">
        <h2>订单统计</h2>
        <div class="detail-row"><span>付款订单</span><strong>{{ stats.paidCount }}</strong></div>
        <div class="detail-row"><span>已完成订单</span><strong>{{ orderStats.completed }}</strong></div>
        <div class="detail-row"><span>有退款记录订单</span><strong>{{ orderStats.refunded }}</strong></div>
        <div class="detail-row"><span>有退款记录订单占比</span><strong>{{ orderStats.refundRate }}%</strong></div>
      </section>
    </main>

    <van-popup v-model:show="showDatePicker" position="bottom" style="height: 50%;">
      <van-date-picker v-model="currentDate" type="year-month" title="选择月份" @confirm="onDateConfirm" @cancel="showDatePicker = false" />
    </van-popup>
  </div>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { showToast } from 'vant'
import { fetchMerchantFinanceMonthly } from '@/api/modules'
import { emptyMerchantFinanceMonthly, normalizeMerchantFinanceMonthly } from '@/utils/merchantAggregation'

const router = useRouter()

const loading = ref(true)
const monthly = ref(emptyMerchantFinanceMonthly())
const showDatePicker = ref(false)
const scopeExpanded = ref(false)
const now = new Date()
const currentDate = ref([
  now.getFullYear().toString(),
  (now.getMonth() + 1).toString().padStart(2, '0')
])

const currentMonth = computed(() => {
  const [year, month] = currentDate.value
  return `${year}-${month}`
})

// Field names mirror MerchantFinanceMonthly in merchant_finance_aggregation.go.
const stats = computed(() => ({
  monthOrders: monthly.value.month_orders,
  paidCount: monthly.value.paid_count,
  paidAmount: monthly.value.paid_amount,
  avgPaidOrderAmount: monthly.value.avg_paid_order_amount,
  refundAmount: monthly.value.refund_amount,
  merchantConfirmedAmount: monthly.value.merchant_confirmed_amount,
  unverifiedAmount: monthly.value.unverified_amount,
  manualRefundAmount: monthly.value.manual_refund_amount,
  unverifiedRefundAmount: monthly.value.unverified_refund_amount,
  netAmount: monthly.value.net_amount
}))

const orderStats = computed(() => ({
  completed: monthly.value.completed_count,
  refunded: monthly.value.refunded_order_count,
  refundRate: monthly.value.refund_rate_percent.toFixed(1)
}))

const dailyStats = computed(() => monthly.value.daily)

function formatPrice(price) {
  return (Number(price || 0) / 100).toFixed(2)
}

function getBarHeight(orders) {
  const maxOrders = Math.max(...dailyStats.value.map(d => d.orders), 1)
  return (orders / maxOrders) * 100
}

function onDateConfirm({ selectedValues }) {
  currentDate.value = selectedValues
  showDatePicker.value = false
  loadMonthly()
}

async function loadMonthly() {
  loading.value = true
  try {
    const res = await fetchMerchantFinanceMonthly({ month: currentMonth.value })
    monthly.value = normalizeMerchantFinanceMonthly(res.data?.summary)
  } catch (e) {
    console.error('加载财务汇总失败:', e)
    showToast('加载失败')
  } finally {
    loading.value = false
  }
}

onMounted(loadMonthly)
</script>

<style scoped>
.merchant-finance { min-height: calc(100vh - 50px); padding-bottom: 72px; background: #f5f7fa; color: #172033; box-sizing: border-box; }
.loading-container { display: flex; align-items: center; justify-content: center; min-height: 45vh; }
.finance-content { display: grid; gap: 12px; padding: 12px; }
.summary-card, .finance-card { padding: 14px; border: 1px solid #e5eaf2; border-radius: 12px; background: #fff; }
.summary-head, .card-head { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
.summary-head h1, .finance-card h2 { margin: 0; font-size: 16px; }
.summary-head span, .card-head span { color: #64748b; font-size: 12px; }
.summary-grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 8px; margin-top: 14px; }
.summary-grid div { min-width: 0; padding: 12px 4px; border-radius: 12px; background: #f8fafc; text-align: center; }
.summary-grid strong, .summary-grid span { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.summary-grid strong { font-size: 18px; font-variant-numeric: tabular-nums; }
.summary-grid span { margin-top: 5px; color: #64748b; font-size: 11px; }
.scope-toggle { display: flex; align-items: center; justify-content: space-between; width: 100%; margin-top: 12px; padding: 10px 0 0; border: 0; border-top: 1px solid #eef2f7; background: none; color: #475569; font-size: 13px; }
.scope-note { margin: 10px 0 0; color: #64748b; font-size: 12px; line-height: 1.65; }
.finance-card h2 { margin-bottom: 8px; }
.detail-row { display: flex; align-items: center; justify-content: space-between; gap: 16px; padding: 10px 0; border-bottom: 1px solid #eef2f7; font-size: 14px; }
.detail-row:last-child { border-bottom: 0; padding-bottom: 2px; }
.detail-row span { color: #475569; }
.detail-row strong { font-variant-numeric: tabular-nums; }
.expense { color: #dc2626; }
.trend-chart { display: flex; align-items: flex-end; gap: 4px; height: 112px; padding-top: 14px; }
.trend-bar { display: flex; flex: 1; min-width: 0; height: 100%; flex-direction: column; align-items: center; justify-content: flex-end; gap: 5px; }
.bar-fill { display: flex; width: min(20px, 100%); min-height: 5px; align-items: flex-start; justify-content: center; border-radius: 5px 5px 2px 2px; background: #2563eb; }
.bar-fill span { padding-top: 2px; color: #fff; font-size: 9px; }
.trend-bar small { color: #94a3b8; font-size: 10px; }
</style>
