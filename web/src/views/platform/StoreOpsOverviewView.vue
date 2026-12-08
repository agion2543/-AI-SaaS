<template>
  <div class="page-wrap">
    <PageHeader title="门店运营总览" description="平台端看每个店状态：健康分、订单、顾客计数、活动与 AI 用量，为付费经营分析与代运营铺垫。仅超管可见，顾客不展示个人信息。">
      <template #actions>
        <el-date-picker v-model="month" type="month" value-format="YYYY-MM" placeholder="选择月份" @change="load" />
        <el-button type="primary" :loading="loading" @click="load">刷新</el-button>
      </template>
    </PageHeader>
    <el-alert v-if="data" type="info" :closable="false" show-icon :title="data.health_note" />
    <el-table v-loading="loading" :data="data?.stores || []" class="page-card" empty-text="暂无门店">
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
    </el-table>
  </div>
</template>
<script setup>
import { onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import PageHeader from '../../components/design/PageHeader.vue'
import { fetchAdminStoreOpsOverview } from '../../api/modules'
import { formatCents } from '../../utils/aiCostControl'
const loading = ref(false); const data = ref(null); const month = ref('')
const load = async () => { loading.value = true; try { const res = await fetchAdminStoreOpsOverview(month.value ? { month: month.value } : {}); data.value = res.data } catch (e) { ElMessage.error(e?.response?.data?.message || '门店运营总览加载失败') } finally { loading.value = false } }
onMounted(load)
</script>
<style scoped>
.page-wrap{display:grid;gap:16px}.action{margin-bottom:8px;line-height:1.5}small{color:var(--el-text-color-secondary)}
</style>
