<template>
  <div class="ops-report">
    <PageHeader title="门店运营总览" description="平台端看每个店状态：健康分、订单、顾客计数、活动与 AI 用量，为付费经营分析与代运营铺垫。仅超管可见，顾客不展示个人信息。">
      <template #actions>
        <el-date-picker v-model="month" type="month" value-format="YYYY-MM" placeholder="选择月份" @change="load" />
        <el-button type="primary" :loading="loading" @click="load">刷新</el-button>
      </template>
    </PageHeader>
    <section v-if="data" class="ops-cards">
      <article class="ops-card"><span>门店</span><strong>{{ summary.stores }} 家</strong><small>营业中 {{ summary.open }} 家</small></article>
      <article class="ops-card"><span>需关注</span><strong>{{ summary.watch }} 家</strong><small>健康分低于 60</small></article>
      <article class="ops-card"><span>P0 动作</span><strong>{{ summary.p0 }} 项</strong><small>付费经营分析优先跟进</small></article>
      <article class="ops-card"><span>待确认付款</span><strong>{{ summary.pending }} 单</strong><small>商家核对到账后确认</small></article>
    </section>
    <section class="ops-section"><div class="ops-section__head"><h3>每店状态</h3><small>{{ data?.health_note }}</small></div><el-table v-loading="loading" :data="data?.stores || []" empty-text="暂无门店">
      <el-table-column label="门店" min-width="170">
        <template #default="{ row }"><strong>{{ row.store_name }}</strong><br /><small>{{ row.merchant_name }} · {{ row.subscription_plan || '未订阅' }} / {{ row.subscription_status }} · {{ row.is_open ? '营业中' : '未营业' }}</small></template>
      </el-table-column>
      <el-table-column label="健康" width="110">
        <template #default="{ row }"><el-tag :type="row.health_score >= 80 ? 'success' : row.health_score >= 60 ? 'warning' : 'danger'">{{ row.health_score }} {{ row.health_label }}</el-tag></template>
      </el-table-column>
      <el-table-column label="本月流水 / 订单" min-width="150">
        <template #default="{ row }">{{ formatCents(row.month_trade_cents) }} / {{ row.month_orders }} 单<br /><small v-if="row.trade_change_percent != null">环比 {{ row.trade_change_percent.toFixed(1) }}%</small><small v-else>暂无可比上月</small></template>
      </el-table-column>
      <el-table-column label="顾客（计数）" min-width="130">
        <template #default="{ row }">{{ row.customers }} 人<br /><small>沉睡 {{ row.dormant_customers }} 人</small></template>
      </el-table-column>
      <el-table-column label="活动 / 待确认" width="120">
        <template #default="{ row }">{{ row.active_promotions }} / {{ row.pending_confirm_orders }}</template>
      </el-table-column>
      <el-table-column label="AI 用量（本月）" min-width="150">
        <template #default="{ row }">{{ row.ai_calls_month }} 次 · {{ row.ai_tokens_month }} Token<br /><small>估算成本 {{ formatCents(row.ai_estimated_cost_cents_month) }}</small></template>
      </el-table-column>
      <el-table-column label="P0/P1 动作建议" min-width="260">
        <template #default="{ row }">
          <div v-for="a in row.actions" :key="a.title" class="action"><el-tag size="small" :type="a.priority === 'P0' ? 'danger' : 'warning'">{{ a.priority }}</el-tag> <strong>{{ a.title }}</strong><br /><small>{{ a.action }}（{{ a.evidence }}）</small></div>
          <span v-if="!row.actions?.length">暂无优先动作</span>
        </template>
      </el-table-column>
    </el-table></section>
  </div>
</template>
<script setup>
import { computed, onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import PageHeader from '../../components/design/PageHeader.vue'
import { fetchAdminStoreOpsOverview } from '../../api/modules'
import { formatCents } from '../../utils/aiCostControl'
const summary = computed(() => { const s = data.value?.stores || []; return { stores: s.length, open: s.filter(x => x.is_open).length, watch: s.filter(x => x.health_score < 60).length, p0: s.reduce((n, x) => n + (x.actions || []).filter(a => a.priority === 'P0').length, 0), pending: s.reduce((n, x) => n + (x.pending_confirm_orders || 0), 0) } })
const loading = ref(false); const data = ref(null); const month = ref('')
const load = async () => { loading.value = true; try { const res = await fetchAdminStoreOpsOverview(month.value ? { month: month.value } : {}); data.value = res.data } catch (e) { ElMessage.error(e?.response?.data?.message || '门店运营总览加载失败') } finally { loading.value = false } }
onMounted(load)
</script>
<style scoped>
.ops-report .action{margin-bottom:8px;line-height:1.5}.ops-report small{color:var(--muted)}
</style>
