<template>
  <div class="ops-report">
    <PageHeader title="月度复盘" description="用本店自有订单、顾客与活动数据生成月报：先给结论，再给指标与动作。数字为系统记录，估算单独标注。">
      <template #actions>
        <el-date-picker v-model="month" type="month" value-format="YYYY-MM" placeholder="选择月份" @change="load" />
        <el-button type="primary" :loading="loading" @click="load">刷新</el-button>
      </template>
    </PageHeader>
    <template v-if="data">
      <section class="ops-hero">
        <div><div class="ops-hero__eyebrow">Monthly Review · {{ data.month }}</div><h2>{{ data.conclusion }}</h2><p>来源：{{ data.source }} · 健康分只与本店历史对比</p></div>
        <div class="ops-hero__rail">
          <div class="ops-hero__stat"><span>健康分</span><strong>{{ data.health_score }}</strong><small>{{ data.health_label }}</small></div>
          <div class="ops-hero__stat"><span>可回收（估算）</span><strong>{{ formatCents(data.recoverable_estimated_cents) }}</strong></div>
        </div>
      </section>
      <section class="ops-cards">
        <article class="ops-card"><span>到店流水</span><strong>{{ formatCents(data.trade_cents) }}</strong><small v-if="data.trade_change_percent != null">环比 {{ data.trade_change_percent.toFixed(1) }}%</small><small v-else>暂无可比上月</small></article>
        <article class="ops-card"><span>订单</span><strong>{{ data.order_count }} 单</strong><small>客单 {{ formatCents(data.avg_order_cents) }}</small></article>
        <article class="ops-card"><span>新顾客</span><strong>{{ data.new_customers }} 人</strong><small>累计顾客 {{ data.customers }} 人</small></article>
        <article class="ops-card"><span>沉睡顾客</span><strong>{{ data.dormant_customers }} 人</strong><small>进行中活动 {{ data.active_promotions }} 个</small></article>
      </section>
      <section class="ops-section">
        <div class="ops-section__head"><h3>近 6 个月趋势</h3><small>到店流水 · 系统记录</small></div>
        <div v-for="p in data.trend" :key="p.month" class="ops-trend" :class="{ 'is-current': p.month === data.month }"><span>{{ p.month }}</span><div class="ops-trend__track"><i :style="{ width: barWidth(p) + '%' }"></i></div><strong>{{ formatCents(p.trade_cents) }}</strong><small>{{ p.order_count }} 单</small></div>
      </section>
      <section class="ops-section">
        <div class="ops-section__head"><h3>优先动作</h3><small>P0 先做 · 确认后再执行</small></div>
        <div v-for="a in data.actions" :key="a.title" class="ops-action"><el-tag size="small" :type="a.priority === 'P0' ? 'danger' : 'warning'">{{ a.priority }}</el-tag><div><strong>{{ a.title }}</strong><p>{{ a.action }}（{{ a.evidence }}）</p></div></div>
        <p v-if="!data.actions?.length" class="ops-note">暂无优先动作，保持当前节奏。</p>
        <p class="ops-note">{{ data.recoverable_note }}</p>
      </section>
    </template>
    <el-empty v-else-if="!loading" description="月度复盘暂未加载" />
  </div>
</template>
<script setup>
import { onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import PageHeader from '../../components/design/PageHeader.vue'
import { fetchOpsMonthlyReview } from '../../api/modules'
import { formatCents } from '../../utils/aiCostControl'
const loading = ref(false); const data = ref(null); const month = ref('')
const barWidth = p => { const max = Math.max(...(data.value?.trend || []).map(x => x.trade_cents), 1); return Math.max(2, p.trade_cents / max * 100) }
const load = async () => { loading.value = true; try { const res = await fetchOpsMonthlyReview(month.value ? { month: month.value } : {}); data.value = res.data } catch (e) { ElMessage.error(e?.response?.data?.message || '月度复盘加载失败') } finally { loading.value = false } }
onMounted(load)
</script>
