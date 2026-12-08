<template>
  <div class="page-wrap">
    <PageHeader title="平台运营日报/月报" description="平台自身经营：注册、订阅、活跃、钩子转化、AI 成本、异常与门店健康分布。与商家经营月报、门店运营总览口径区分。">
      <template #actions>
        <el-radio-group v-model="period" @change="load"><el-radio-button value="day">日报</el-radio-button><el-radio-button value="month">月报</el-radio-button></el-radio-group>
        <el-date-picker v-if="period === 'day'" v-model="date" type="date" value-format="YYYY-MM-DD" placeholder="选择日期" @change="load" />
        <el-date-picker v-else v-model="date" type="month" value-format="YYYY-MM" placeholder="选择月份" @change="load" />
        <el-button type="primary" :loading="loading" @click="load">刷新</el-button>
      </template>
    </PageHeader>
    <el-alert v-if="data" type="info" :closable="false" show-icon :title="data.note" />
    <template v-if="data">
      <div class="cards">
        <el-card shadow="never"><small>新增注册 / 商家总数</small><strong>{{ data.new_merchants }} / {{ data.total_merchants }}</strong><small>免费版 {{ data.free_merchants }} · 订阅中 {{ data.active_subscriptions }}</small></el-card>
        <el-card shadow="never"><small>订阅单 / 已付</small><strong>{{ data.subscription_orders_created }} / {{ data.subscription_paid_count }}</strong><small>已付金额 {{ formatCents(data.subscription_paid_cents) }}（含人工确认）</small></el-card>
        <el-card shadow="never"><small>活跃商家</small><strong>{{ data.active_merchants }}</strong><small>门店订单 {{ data.store_orders }} 单 · 流水 {{ formatCents(data.store_trade_cents) }}</small></el-card>
        <el-card shadow="never"><small>钩子曝光→点击商家</small><strong>{{ data.hook_impression_merchants }} → {{ data.hook_click_merchants }}</strong><small>点击率 {{ data.hook_click_rate.toFixed(1) }}% · 关闭 {{ data.hook_dismiss_merchants }}</small></el-card>
        <el-card shadow="never"><small>AI 调用 / 失败</small><strong>{{ data.ai_calls }} / {{ data.ai_failed_calls }}</strong><small>{{ data.ai_tokens }} Token · 估算成本 {{ formatCents(data.ai_estimated_cost_cents) }}</small></el-card>
        <el-card shadow="never"><small>异常待处理</small><strong>{{ data.pending_confirm_orders + data.open_support_tickets }}</strong><small>待确认付款 {{ data.pending_confirm_orders }} · 未结工单 {{ data.open_support_tickets }} · 已过期订阅 {{ data.expired_subscriptions }} · 14天内到期 {{ data.expiring_in_14_days }}</small></el-card>
        <el-card shadow="never"><small>门店健康分布（当月规则分）</small><strong>{{ data.health_healthy }} 健康 / {{ data.health_stable }} 平稳 / {{ data.health_watch }} 需关注</strong><small>只与本店历史对比，无同行数据</small></el-card>
      </div>
      <el-card shadow="never">
        <template #header><strong>趋势（{{ period === 'day' ? '近 14 天' : '近 6 个月' }}）</strong></template>
        <el-table :data="data.trend" empty-text="暂无趋势数据">
          <el-table-column prop="label" label="周期" />
          <el-table-column prop="new_merchants" label="新增注册" />
          <el-table-column label="订阅已付金额"><template #default="{ row }">{{ formatCents(row.subscription_paid_cents) }}</template></el-table-column>
          <el-table-column label="AI 估算成本"><template #default="{ row }">{{ formatCents(row.ai_estimated_cost_cents) }}</template></el-table-column>
        </el-table>
      </el-card>
    </template>
  </div>
</template>
<script setup>
import { onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import PageHeader from '../../components/design/PageHeader.vue'
import { fetchAdminPlatformReport } from '../../api/modules'
import { formatCents } from '../../utils/aiCostControl'
const loading = ref(false); const data = ref(null); const period = ref('day'); const date = ref('')
const load = async () => { loading.value = true; try { const res = await fetchAdminPlatformReport({ period: period.value, ...(date.value ? { date: date.value } : {}) }); data.value = res.data } catch (e) { ElMessage.error(e?.response?.data?.message || '平台运营报表加载失败') } finally { loading.value = false } }
onMounted(load)
</script>
<style scoped>
.page-wrap{display:grid;gap:16px}.cards{display:grid;grid-template-columns:repeat(auto-fit,minmax(230px,1fr));gap:12px}.cards strong{display:block;font-size:22px;margin:6px 0}small{color:var(--el-text-color-secondary)}
</style>
