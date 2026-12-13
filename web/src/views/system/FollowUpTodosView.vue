<template>
  <div class="todos-page">
    <PageHeader description="集中处理商家风险、支付异常、退款售后、结算核对和订阅续费跟进，避免事项散落在不同商家详情里。">
      <template #actions>
        <el-button type="primary" :loading="loading" @click="load">刷新待办</el-button>
      </template>
    </PageHeader>

    <el-alert v-if="loadError" :type="hasLoaded ? 'warning' : 'error'" :closable="false" show-icon :title="hasLoaded ? '待办刷新失败，以下为上次成功加载的数据' : '待办加载失败'" description="未取得真实接口数据，不以 0 或“暂无待办”代替。">
      <template #default><el-button size="small" plain :loading="loading" @click="load">重试</el-button></template>
    </el-alert>
    <el-skeleton v-if="loading && !hasLoaded" :rows="6" animated />
    <template v-if="hasLoaded">
    <section class="summary-strip" aria-label="待办汇总">
      <div class="summary-strip__item summary-strip__item--hero"><div class="summary-strip__label">未处理</div><strong class="summary-strip__value">{{ openRows.length }}</strong><p class="summary-strip__hint">需要平台运营继续跟进</p></div>
      <div class="summary-strip__item"><div class="summary-strip__label">紧急/较高</div><strong class="summary-strip__value">{{ priorityRows.length }}</strong><p class="summary-strip__hint">优先处理</p></div>
      <div class="summary-strip__item"><div class="summary-strip__label">今日到期</div><strong class="summary-strip__value">{{ dueTodayRows.length }}</strong><p class="summary-strip__hint">下次复查时间已到或已过</p></div>
      <div class="summary-strip__item"><div class="summary-strip__label">已处理</div><strong class="summary-strip__value">{{ closedRows.length }}</strong><p class="summary-strip__hint">已关闭的跟进记录</p></div>
    </section>

    <section class="quick-strip">
      <button
        v-for="item in quickFilters"
        :key="item.value || 'all'"
        type="button"
        :class="{ active: quickMode === item.value }"
        @click="quickMode = item.value"
      >
        <span>{{ item.label }}</span>
        <strong>{{ item.count }}</strong>
        <small>{{ item.hint }}</small>
      </button>
    </section>

    <DataPanel title="待办列表" description="按优先级、复查时间和创建时间排序；处理后会同步回商家详情页。">
      <div class="filters-row">
        <el-input v-model="keyword" clearable placeholder="搜索商家或跟进内容" />
        <el-select v-model="statusFilter" clearable placeholder="状态">
          <el-option label="待处理" value="open" />
          <el-option label="已处理" value="closed" />
        </el-select>
        <el-select v-model="priorityFilter" clearable placeholder="优先级">
          <el-option label="紧急" value="urgent" />
          <el-option label="较高" value="high" />
          <el-option label="普通" value="normal" />
          <el-option label="较低" value="low" />
        </el-select>
        <el-select v-model="typeFilter" clearable placeholder="类型">
          <el-option label="风险处理" value="risk" />
          <el-option label="结算跟进" value="settlement" />
          <el-option label="退款售后" value="refund" />
          <el-option label="支付异常" value="payment" />
          <el-option label="订阅续费" value="subscription" />
          <el-option label="运营沟通" value="operation" />
        </el-select>
        <el-button @click="reset">重置</el-button>
      </div>

      <div class="table-scroll"><el-table v-loading="loading" :data="visibleRows" empty-text="暂无待办记录">
        <el-table-column label="优先级" width="100">
          <template #default="{ row }">
            <el-tag :type="priorityType(row.priority)">{{ priorityLabel(row.priority) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="商家" min-width="160">
          <template #default="{ row }">
            <el-button text type="primary" @click="router.push(`/admin/merchants/${row.merchant_id}`)">
              {{ row.merchant?.name || `商家 #${row.merchant_id}` }}
            </el-button>
          </template>
        </el-table-column>
        <el-table-column label="类型" width="110">
          <template #default="{ row }">{{ typeLabel(row.type) }}</template>
        </el-table-column>
        <el-table-column label="来源" width="120">
          <template #default="{ row }">
            <el-tag :type="row.source === 'order_exception' ? 'warning' : 'info'">{{ sourceLabel(row.source) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="关联订单" min-width="170">
          <template #default="{ row }">
            <el-button v-if="row.order_no" text type="primary" @click="goSource(row)">{{ row.order_no }}</el-button>
            <span v-else class="muted">-</span>
          </template>
        </el-table-column>
        <el-table-column prop="content" label="跟进内容" min-width="320" show-overflow-tooltip />
        <el-table-column label="下次复查" width="160">
          <template #default="{ row }">
            <span :class="{ overdue: isDue(row) }">{{ formatTime(row.next_follow_at) }}</span>
          </template>
        </el-table-column>
        <el-table-column label="状态" width="100">
          <template #default="{ row }">
            <el-tag :type="row.status === 'closed' ? 'success' : 'warning'">{{ statusLabel(row.status) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="创建时间" width="160">
          <template #default="{ row }">{{ formatTime(row.created_at) }}</template>
        </el-table-column>
        <el-table-column label="操作" width="230" fixed="right">
          <template #default="{ row }">
            <div class="table-actions">
              <el-button size="small" @click="router.push(`/admin/merchants/${row.merchant_id}`)">详情</el-button>
              <el-button v-if="row.source" size="small" type="primary" plain @click="goSource(row)">来源</el-button>
              <el-button v-if="row.status !== 'closed'" size="small" type="success" plain @click="updateStatus(row, 'closed')">完成</el-button>
              <el-button v-else size="small" plain @click="updateStatus(row, 'open')">重开</el-button>
            </div>
          </template>
        </el-table-column>
      </el-table></div>
    </DataPanel>
    </template>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { fetchAdminMerchantFollowUpTodos, updateAdminMerchantFollowUpStatus } from '../../api/modules'
import DataPanel from '../../components/design/DataPanel.vue'
import PageHeader from '../../components/design/PageHeader.vue'

const router = useRouter()
const rows = ref([])
const loading = ref(false)
const loadError = ref(false)
const hasLoaded = ref(false)
const keyword = ref('')
const statusFilter = ref('')
const priorityFilter = ref('')
const typeFilter = ref('')
const quickMode = ref('')

const today = new Date().toISOString().slice(0, 10)
const openRows = computed(() => rows.value.filter((item) => item.status !== 'closed'))
const closedRows = computed(() => rows.value.filter((item) => item.status === 'closed'))
const priorityRows = computed(() => openRows.value.filter((item) => ['urgent', 'high'].includes(item.priority)))
const dueTodayRows = computed(() => openRows.value.filter(isDue))
const quickFilters = computed(() => [
  { label: '全部待办', value: '', count: rows.value.length, hint: '含已处理记录' },
  { label: '未处理', value: 'open', count: openRows.value.length, hint: '运营主工作池' },
  { label: '紧急/较高', value: 'priority', count: priorityRows.value.length, hint: '先处理这些' },
  { label: '今日到期', value: 'due', count: dueTodayRows.value.length, hint: '需要复查' },
  { label: '已处理', value: 'closed', count: closedRows.value.length, hint: '可回溯处理结果' }
])

const visibleRows = computed(() => rows.value
  .filter((item) => matchQuick(item))
  .filter((item) => !statusFilter.value || item.status === statusFilter.value)
  .filter((item) => !priorityFilter.value || item.priority === priorityFilter.value)
  .filter((item) => !typeFilter.value || item.type === typeFilter.value)
  .filter((item) => {
    const kw = keyword.value.trim().toLowerCase()
    if (!kw) return true
    return `${item.content || ''} ${item.merchant?.name || ''} ${item.order_no || ''} ${sourceLabel(item.source)}`.toLowerCase().includes(kw)
  })
  .sort((a, b) => score(b) - score(a) || dateValue(a.next_follow_at) - dateValue(b.next_follow_at) || dateValue(b.created_at) - dateValue(a.created_at)))

const load = async () => {
  loading.value = true
  try {
    const res = await fetchAdminMerchantFollowUpTodos({})
    rows.value = res.data?.list || []
    hasLoaded.value = true
    loadError.value = false
  } catch {
    loadError.value = true
  } finally {
    loading.value = false
  }
}

const reset = () => {
  keyword.value = ''
  statusFilter.value = ''
  priorityFilter.value = ''
  typeFilter.value = ''
  quickMode.value = ''
}

const updateStatus = async (row, status) => {
  await updateAdminMerchantFollowUpStatus(row.id, { status })
  ElMessage.success(status === 'closed' ? '待办已完成' : '待办已重新打开')
  load()
}

const goSource = (row) => {
  if (row.source === 'order_exception') {
    router.push({ path: '/admin/orders', query: { keyword: row.order_no || '', exception: typeToException(row.type) } })
    return
  }
  router.push(`/admin/merchants/${row.merchant_id}`)
}

const matchQuick = (item) => {
  if (quickMode.value === 'open') return item.status !== 'closed'
  if (quickMode.value === 'closed') return item.status === 'closed'
  if (quickMode.value === 'priority') return item.status !== 'closed' && ['urgent', 'high'].includes(item.priority)
  if (quickMode.value === 'due') return item.status !== 'closed' && isDue(item)
  return true
}

const score = (item) => {
  const priorityScore = { urgent: 40, high: 30, normal: 20, low: 10 }[item.priority] || 0
  return (item.status === 'closed' ? -100 : 0) + priorityScore + (isDue(item) ? 15 : 0)
}
const isDue = (item) => Boolean(item.next_follow_at) && String(item.next_follow_at).slice(0, 10) <= today
const dateValue = (value) => value ? new Date(value).getTime() || 0 : 0
const formatTime = (value) => value ? String(value).replace('T', ' ').slice(0, 19) : '-'
const statusLabel = (value) => ({ open: '待处理', closed: '已处理' }[value] || '其他状态')
const typeLabel = (value) => ({
  risk: '风险处理',
  settlement: '结算跟进',
  refund: '退款售后',
  payment: '支付异常',
  subscription: '订阅续费',
  operation: '运营沟通'
}[value] || '其他类型')
const sourceLabel = (value) => ({
  order_exception: '订单异常',
  merchant_detail: '商家详情',
  manual: '人工创建'
}[value] || '其他来源')
const typeToException = (value) => ({
  payment: 'payment',
  refund: 'refund',
  settlement: 'settlement',
  risk: ''
}[value] || '')
const priorityLabel = (value) => ({ low: '较低', normal: '普通', high: '较高', urgent: '紧急' }[value] || '其他优先级')
const priorityType = (value) => ({ low: 'info', normal: 'info', high: 'warning', urgent: 'danger' }[value] || 'info')

onMounted(load)
</script>

<style scoped>
.todos-page { display: grid; gap: 16px; min-width: 0; }
.summary-strip { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 0; padding: 16px 20px; background: #fff; border: 1px solid #e2e8f0; border-radius: 12px; }
.summary-strip__item { padding: 0 16px; border-left: 1px solid #eef2f7; min-width: 0; }
.summary-strip__item:first-child { padding-left: 0; border-left: 0; }
.summary-strip__label { color: #64748b; font-size: 13px; }
.summary-strip__value { display: block; margin-top: 4px; color: #0f172a; font-size: 24px; }
.summary-strip__item--hero .summary-strip__value { color: #2563eb; font-size: 30px; }
.summary-strip__hint { margin: 4px 0 0; color: #94a3b8; font-size: 12px; }
.table-scroll { overflow-x: auto; }
.quick-strip {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 18px;
}

.quick-strip {
  grid-template-columns: repeat(5, minmax(0, 1fr));
  gap: 12px;
}

.quick-strip button {
  display: grid;
  gap: 6px;
  min-height: 104px;
  padding: 14px;
  text-align: left;
  border: 1px solid #e2e8f0;
  border-radius: 12px;
  background: #fff;
  cursor: pointer;
}

.quick-strip button.active {
  border-color: #2563eb;
  background: #eff6ff;
}

.quick-strip span {
  color: #64748b;
  font-size: 13px;
  font-weight: 900;
}

.quick-strip strong {
  color: #0f172a;
  font-size: 24px;
}

.quick-strip small {
  color: #64748b;
  line-height: 1.45;
}

.filters-row,
.table-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  align-items: center;
}

.filters-row {
  margin-bottom: 16px;
}

.filters-row :deep(.el-input),
.filters-row :deep(.el-select) {
  width: 220px;
}

.overdue {
  color: #dc2626;
  font-weight: 800;
}

.muted {
  color: #94a3b8;
}

@media (max-width: 1180px) {
  .summary-strip,
  .quick-strip {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 720px) {
  .quick-strip { grid-template-columns: 1fr; }
  .summary-strip { grid-template-columns: repeat(2, minmax(0, 1fr)); row-gap: 14px; }
  .filters-row :deep(.el-input), .filters-row :deep(.el-select) { width: 100%; }
}
</style>
