<template>
  <div class="ops-report">
    <PageHeader title="平台运营日报/月报" description="平台自身经营：注册、订阅、活跃、钩子转化、AI 成本、异常与门店健康分布。与商家经营月报、门店运营总览口径区分。">
      <template #actions>
        <el-radio-group v-model="period" @change="load"><el-radio-button value="day">日报</el-radio-button><el-radio-button value="month">月报</el-radio-button></el-radio-group>
        <el-date-picker v-if="period === 'day'" v-model="date" type="date" value-format="YYYY-MM-DD" placeholder="选择日期" @change="load" />
        <el-date-picker v-else v-model="date" type="month" value-format="YYYY-MM" placeholder="选择月份" @change="load" />
        <el-button type="primary" :loading="loading" @click="load">刷新</el-button>
      </template>
    </PageHeader>
    <template v-if="data">
      <section class="ops-hero">
        <div><div class="ops-hero__eyebrow">Platform {{ period === 'day' ? 'Daily' : 'Monthly' }} Report</div>
        <h2>本期新增注册 {{ data.new_merchants }} 家、活跃商家 {{ data.active_merchants }} 家{{ data.pending_confirm_orders + data.open_support_tickets ? `，先处理 ${data.pending_confirm_orders + data.open_support_tickets} 项异常` : '，暂无异常积压' }}。</h2>
        <p>平台自身经营口径，与商家经营月报、门店运营总览区分。</p></div>
        <div class="ops-hero__rail">
          <div class="ops-hero__stat"><span>商家总数</span><strong>{{ data.total_merchants }}</strong><small>免费版 {{ data.free_merchants }} · 订阅中 {{ data.active_subscriptions }}</small></div>
          <div class="ops-hero__stat"><span>异常待处理</span><strong>{{ data.pending_confirm_orders + data.open_support_tickets }}</strong></div>
        </div>
      </section>
      <div class="ops-cards">
        <article class="ops-card"><small>新增注册 / 商家总数</small><strong>{{ data.new_merchants }} / {{ data.total_merchants }}</strong><small>免费版 {{ data.free_merchants }} · 订阅中 {{ data.active_subscriptions }}</small></article>
        <article class="ops-card"><small>订阅单 / 已付</small><strong>{{ data.subscription_orders_created }} / {{ data.subscription_paid_count }}</strong><small>已付金额 {{ formatCents(data.subscription_paid_cents) }}（含人工确认）</small></article>
        <article class="ops-card"><small>活跃商家</small><strong>{{ data.active_merchants }}</strong><small>门店订单 {{ data.store_orders }} 单 · 流水 {{ formatCents(data.store_trade_cents) }}</small></article>
        <article class="ops-card"><small>钩子曝光→点击商家</small><strong>{{ data.hook_impression_merchants }} → {{ data.hook_click_merchants }}</strong><small>点击率 {{ data.hook_click_rate.toFixed(1) }}% · 关闭 {{ data.hook_dismiss_merchants }}</small></article>
        <article class="ops-card"><small>AI 调用 / 失败</small><strong>{{ data.ai_calls }} / {{ data.ai_failed_calls }}</strong><small>{{ data.ai_tokens }} Token · 估算成本 {{ formatCents(data.ai_estimated_cost_cents) }}</small></article>
        <article class="ops-card"><small>异常待处理</small><strong>{{ data.pending_confirm_orders + data.open_support_tickets }}</strong><small>待确认付款 {{ data.pending_confirm_orders }} · 未结工单 {{ data.open_support_tickets }} · 已过期订阅 {{ data.expired_subscriptions }} · 14天内到期 {{ data.expiring_in_14_days }}</small></article>
        <article class="ops-card"><small>门店健康分布（当月规则分）</small><strong>{{ data.health_healthy }} 健康 / {{ data.health_stable }} 平稳 / {{ data.health_watch }} 需关注</strong><div class="ops-segbar"><i :style="{ width: healthPct(data.health_healthy) + '%', background: 'var(--success)' }"></i><i :style="{ width: healthPct(data.health_stable) + '%', background: '#f0b429' }"></i><i :style="{ width: healthPct(data.health_watch) + '%', background: 'var(--danger)' }"></i></div><small>只与本店历史对比，无同行数据</small></article>
      </div>
      <div class="ops-grid2">
        <section class="ops-section">
          <div class="ops-section__head"><h3>趋势（{{ period === 'day' ? '近 14 天' : '近 6 个月' }}）</h3><small>多色线 · 点图例开关</small></div>
          <OpsTrendChart :labels="data.trend.map(p => p.label)" :series="trendSeries" />
        </section>
        <section class="ops-section" v-if="period === 'month' && data.daily?.length">
          <div class="ops-section__head"><h3>本月日历</h3><small>颜色深浅=门店流水</small></div>
          <OpsCalendarHeat :daily="data.daily" :format="formatCents" />
        </section>
        <section class="ops-section" v-else>
          <div class="ops-section__head"><h3>异常与健康</h3><small>当月规则分</small></div>
          <div class="ops-list">
            <div class="ops-list__row"><span>待确认付款</span><strong>{{ data.pending_confirm_orders }}</strong></div>
            <div class="ops-list__row"><span>未结工单</span><strong>{{ data.open_support_tickets }}</strong></div>
            <div class="ops-list__row"><span>14 天内到期订阅</span><strong>{{ data.expiring_in_14_days }}</strong></div>
            <div class="ops-list__row"><span>门店健康 / 平稳 / 需关注</span><strong>{{ data.health_healthy }} / {{ data.health_stable }} / {{ data.health_watch }}</strong></div>
          </div>
        </section>
      </div>
      <p class="ops-note">{{ data.note }}</p>
    </template>
  </div>
</template>
<script setup>
import { computed, onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import PageHeader from '../../components/design/PageHeader.vue'
import OpsTrendChart from '../../components/design/OpsTrendChart.vue'
import OpsCalendarHeat from '../../components/design/OpsCalendarHeat.vue'
import { fetchAdminPlatformReport } from '../../api/modules'
import { formatCents } from '../../utils/aiCostControl'
const healthPct = (n) => { const total = (data.value?.health_healthy || 0) + (data.value?.health_stable || 0) + (data.value?.health_watch || 0); return total ? n / total * 100 : 0 }
const trendSeries = computed(() => [
  { name: '门店流水', color: '#2563eb', values: (data.value?.trend || []).map(p => p.store_trade_cents), format: formatCents },
  { name: '新增注册', color: '#f97316', values: (data.value?.trend || []).map(p => p.new_merchants), format: v => `${v} 家` },
  { name: '订阅已付', color: '#22c55e', values: (data.value?.trend || []).map(p => p.subscription_paid_cents), format: formatCents },
  { name: 'AI 估算成本', color: '#06b6d4', values: (data.value?.trend || []).map(p => p.ai_estimated_cost_cents), format: formatCents }
])
const loading = ref(false); const data = ref(null); const period = ref('day'); const date = ref('')
const load = async () => { loading.value = true; try { const res = await fetchAdminPlatformReport({ period: period.value, ...(date.value ? { date: date.value } : {}) }); data.value = res.data } catch (e) { ElMessage.error(e?.response?.data?.message || '平台运营报表加载失败') } finally { loading.value = false } }
onMounted(load)
</script>
