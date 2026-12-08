<template>
  <div class="page-wrap">
    <PageHeader title="月度复盘" description="用本店自有订单、顾客与活动数据生成月报：先给结论，再给指标与动作。数字为系统记录，估算单独标注。">
      <template #actions>
        <el-date-picker v-model="month" type="month" value-format="YYYY-MM" placeholder="选择月份" @change="load" />
        <el-button type="primary" :loading="loading" @click="load">刷新</el-button>
      </template>
    </PageHeader>
    <template v-if="data">
      <section class="hero">
        <div><small>MONTHLY REVIEW · {{ data.month }}</small><h2>{{ data.conclusion }}</h2><p>来源：{{ data.source }} · 健康分只与本店历史对比</p></div>
        <div class="hero-side"><span>健康分</span><strong>{{ data.health_score }}</strong><small>{{ data.health_label }}</small><span>可回收（估算）</span><strong>{{ formatCents(data.recoverable_estimated_cents) }}</strong></div>
      </section>
      <section class="cards">
        <article><span>到店流水</span><strong>{{ formatCents(data.trade_cents) }}</strong><small v-if="data.trade_change_percent != null">环比 {{ data.trade_change_percent.toFixed(1) }}%</small><small v-else>暂无可比上月</small></article>
        <article><span>订单</span><strong>{{ data.order_count }} 单</strong><small>客单 {{ formatCents(data.avg_order_cents) }}</small></article>
        <article><span>新顾客</span><strong>{{ data.new_customers }} 人</strong><small>累计顾客 {{ data.customers }} 人</small></article>
        <article><span>沉睡顾客</span><strong>{{ data.dormant_customers }} 人</strong><small>进行中活动 {{ data.active_promotions }} 个</small></article>
      </section>
      <section class="page-card">
        <h3>近 6 个月趋势</h3>
        <div v-for="p in data.trend" :key="p.month" class="trend"><span>{{ p.month }}</span><div class="track"><i :style="{ width: barWidth(p) + '%' }"></i></div><strong>{{ formatCents(p.trade_cents) }}</strong><small>{{ p.order_count }} 单</small></div>
      </section>
      <section class="page-card">
        <h3>优先动作</h3>
        <div v-for="a in data.actions" :key="a.title" class="action"><el-tag size="small" :type="a.priority === 'P0' ? 'danger' : 'warning'">{{ a.priority }}</el-tag> <strong>{{ a.title }}</strong><p>{{ a.action }}（{{ a.evidence }}）</p></div>
        <p v-if="!data.actions?.length">暂无优先动作，保持当前节奏。</p>
        <el-alert type="info" :closable="false" show-icon :title="data.recoverable_note" />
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
<style scoped>
.page-wrap{display:grid;gap:16px}.hero{display:flex;justify-content:space-between;gap:24px;background:#17202b;color:#fff;border-radius:12px;padding:28px}.hero h2{margin:10px 0;font-size:26px;line-height:1.4}.hero small,.hero p{color:#b8c2cc}.hero-side{display:grid;gap:4px;text-align:right}.hero-side strong{font-size:28px}.cards{display:grid;grid-template-columns:repeat(4,1fr);gap:12px}.cards article{background:var(--el-bg-color);border:1px solid var(--el-border-color-light);border-radius:12px;padding:18px;display:grid;gap:6px}.cards strong{font-size:24px}.cards span,.cards small{color:var(--el-text-color-secondary)}.trend{display:grid;grid-template-columns:80px 1fr 110px 70px;gap:12px;align-items:center;margin:10px 0}.track{height:10px;background:var(--el-fill-color);border-radius:5px;overflow:hidden}.track i{display:block;height:100%;background:var(--el-color-primary)}.action{margin-bottom:12px}.action p{margin:4px 0;color:var(--el-text-color-secondary)}@media(max-width:800px){.cards{grid-template-columns:repeat(2,1fr)}.hero{flex-direction:column}.hero-side{text-align:left}}
</style>
