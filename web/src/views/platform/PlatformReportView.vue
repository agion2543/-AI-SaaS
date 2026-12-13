<template>
  <div class="ops-report">
    <PageHeader title="平台运营日报/月报" :description="data ? `${data.label} · 平台自身经营，与商家月报口径分开` : '平台自身经营'">
      <template #actions>
        <el-radio-group v-model="period" @change="load"><el-radio-button value="day">日报</el-radio-button><el-radio-button value="month">月报</el-radio-button></el-radio-group>
        <el-date-picker v-if="period === 'day'" v-model="date" type="date" value-format="YYYY-MM-DD" placeholder="选择日期" @change="load" />
        <el-date-picker v-else v-model="date" type="month" value-format="YYYY-MM" placeholder="选择月份" @change="load" />
        <el-button type="primary" :loading="loading" @click="load">刷新</el-button>
      </template>
    </PageHeader>
    <el-alert v-if="loadError" :type="data ? 'warning' : 'error'" :closable="false" show-icon :title="data ? `报表刷新失败，以下为上次成功加载的数据（${data.label}）` : '平台运营报表加载失败'" description="未取得所选周期的真实接口数据，不以空白、0 或旧周期数据冒充。">
      <template #default><el-button size="small" plain :loading="loading" @click="load">重试</el-button></template>
    </el-alert>
    <el-skeleton v-if="loading && !data" :rows="6" animated />
    <template v-else-if="data">
      <section class="report-strip" aria-label="本期平台汇总">
        <div class="report-strip__main">
          <span>商家总数</span>
          <strong>{{ data.total_merchants }} 家</strong>
          <small>本期新增注册 {{ data.new_merchants }} 家</small>
        </div>
        <div class="report-strip__metrics">
          <div><span>订阅中</span><strong>{{ data.active_subscriptions }} 家</strong><small>免费版 {{ data.free_merchants }} 家</small></div>
          <div><span>活跃商家</span><strong>{{ data.active_merchants }} 家</strong><small>有订单或用过 AI</small></div>
          <div><span>平台订阅付费</span><strong>{{ formatCents(data.subscription_paid_cents) }}</strong><small>{{ data.subscription_paid_count }} 单，含人工确认，非渠道到账</small></div>
          <div><span>待处理</span><strong>{{ data.pending_confirm_orders + data.open_support_tickets }} 项</strong><small>待确认付款与未结工单</small></div>
        </div>
      </section>
      <div class="ops-grid2">
        <section class="ops-section">
          <div class="ops-section__head"><h3>{{ renderPeriod === 'day' ? '近 14 天' : '近 6 个月' }}走势</h3><small>点图例可开关</small></div>
          <OpsTrendChart :labels="data.trend.map(p => p.label)" :series="trendSeries" />
        </section>
        <section class="ops-section">
          <div class="ops-section__head"><h3>异常与待办</h3><small>先处理积压</small></div>
          <div class="ops-list">
            <div class="ops-list__row"><span>待确认付款</span><strong>{{ data.pending_confirm_orders }} 单</strong></div>
            <div class="ops-list__row"><span>未结工单</span><strong>{{ data.open_support_tickets }} 项</strong></div>
            <div class="ops-list__row"><span>已过期订阅</span><strong>{{ data.expired_subscriptions }} 家</strong></div>
            <div class="ops-list__row"><span>14 天内到期</span><strong>{{ data.expiring_in_14_days }} 家</strong></div>
          </div>
          <h4>门店状态</h4>
          <div class="ops-segbar"><i :style="{ width: statusPct(data.health_healthy) + '%', background: 'var(--success)' }"></i><i :style="{ width: statusPct(data.health_stable) + '%', background: '#f0b429' }"></i><i :style="{ width: statusPct(data.health_watch) + '%', background: 'var(--danger)' }"></i></div>
          <p class="ops-note">运行正常 {{ data.health_healthy }} 家 · 一般 {{ data.health_stable }} 家 · 需关注 {{ data.health_watch }} 家（按当月订单、待确认与活动划分）</p>
        </section>
      </div>
      <div class="ops-grid2">
        <section class="ops-section">
          <div class="ops-section__head"><h3>本期明细</h3><small>系统记录</small></div>
          <div class="report-rows">
            <div class="ops-list__row"><span>新增订阅单</span><strong>{{ data.subscription_orders_created }} 单</strong></div>
            <div class="ops-list__row"><span>全平台商家订单 / 系统确认交易（非平台收入）</span><strong>{{ data.store_orders }} 单 · {{ formatCents(data.store_trade_cents) }}</strong></div>
            <div class="ops-list__row"><span>升级提示曝光 → 点击</span><strong>{{ data.hook_impression_merchants }} → {{ data.hook_click_merchants }} 家</strong></div>
            <div class="ops-list__row"><span>提示点击率 / 关闭</span><strong>{{ data.hook_click_rate.toFixed(1) }}% · {{ data.hook_dismiss_merchants }} 家</strong></div>
            <div class="ops-list__row"><span>AI 调用 / 失败</span><strong>{{ data.ai_calls }} / {{ data.ai_failed_calls }} 次</strong></div>
            <template v-if="data.plan_sales?.length">
              <div class="ops-list__row" v-for="plan in data.plan_sales" :key="plan.plan_name + plan.price_cents"><span>套餐档位 · {{ plan.plan_name }}<template v-if="plan.price_cents">（{{ formatCents(plan.price_cents) }}）</template></span><strong>{{ plan.paid_count }} 单 · {{ formatCents(plan.paid_cents) }}</strong></div>
            </template>
            <div class="ops-list__row"><span>AI 用量 / 估算成本</span><strong>{{ data.ai_tokens }} Token · {{ formatCents(data.ai_estimated_cost_cents) }}</strong></div>
          </div>
        </section>
        <section class="ops-section" v-if="renderPeriod === 'month' && data.daily?.length">
          <div class="ops-section__head"><h3>本月每天全平台商家系统确认交易</h3><small>颜色深浅 = 当天商家交易合计，非平台订阅收入；点日期看当天订阅付费</small></div>
          <OpsCalendarHeat :daily="data.daily" :format="formatCents" />
        </section>
        <section class="ops-section" v-else>
          <div class="ops-section__head"><h3>说明</h3></div>
          <p class="ops-note">{{ data.note }}</p>
        </section>
      </div>
      <p v-if="renderPeriod === 'month'" class="ops-note">{{ data.note }}</p>
    </template>
  </div>
</template>
<script setup>
import { computed, onMounted, ref } from 'vue'
import PageHeader from '../../components/design/PageHeader.vue'
import OpsTrendChart from '../../components/design/OpsTrendChart.vue'
import OpsCalendarHeat from '../../components/design/OpsCalendarHeat.vue'
import { fetchAdminPlatformReport } from '../../api/modules'
import { formatCents } from '../../utils/aiCostControl'
const statusPct = (n) => { const total = (data.value?.health_healthy || 0) + (data.value?.health_stable || 0) + (data.value?.health_watch || 0); return total ? n / total * 100 : 0 }
const trendSeries = computed(() => [
  { name: '全平台商家系统确认交易', color: '#2563eb', values: (data.value?.trend || []).map(p => p.store_trade_cents), format: formatCents },
  { name: '新增注册', color: '#f97316', values: (data.value?.trend || []).map(p => p.new_merchants), format: v => `${v} 家` },
  { name: '平台订阅付费（含人工确认）', color: '#22c55e', values: (data.value?.trend || []).map(p => p.subscription_paid_cents), format: formatCents },
  { name: 'AI 估算成本', color: '#06b6d4', values: (data.value?.trend || []).map(p => p.ai_estimated_cost_cents), format: formatCents }
])
const loading = ref(false); const data = ref(null); const period = ref('day'); const date = ref('')
const loadError = ref(false); const renderPeriod = ref('day'); let loadSeq = 0
const load = async () => {
  const seq = ++loadSeq; const requestedPeriod = period.value
  loading.value = true
  try {
    const res = await fetchAdminPlatformReport({ period: requestedPeriod, ...(date.value ? { date: date.value } : {}) })
    if (seq !== loadSeq) return
    if (!res.data) throw new Error('empty report')
    data.value = res.data; renderPeriod.value = requestedPeriod; loadError.value = false
  } catch {
    if (seq === loadSeq) loadError.value = true
  } finally {
    if (seq === loadSeq) loading.value = false
  }
}
onMounted(load)
</script>
<style scoped>h4 { margin: 16px 0 8px; font-size: 14px; }</style>
