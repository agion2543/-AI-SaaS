<template>
  <div class="customers-page">
    <PageHeader description="按有效交易汇总的顾客档案：手机号仅展示打码，沉睡分层按最后一次有效交易的付款时间算，30 天以内不沉睡。只读列表，不做积分、储值与导出。">
      <template #actions>
        <el-button v-if="canWrite" plain @click="router.push('/merchant/ops-dashboard?tab=dormant')">查看经营看板沉睡顾客</el-button>
        <el-button type="primary" :loading="loading" @click="reloadAll">刷新</el-button>
      </template>
    </PageHeader>

    <section class="customers-strip" aria-label="顾客汇总">
      <div class="strip-main">
        <span>顾客档案</span>
        <strong>{{ total }}</strong>
        <small>{{ hasActiveFilters ? '当前筛选结果' : '有有效交易的顾客' }}</small>
      </div>
      <div class="strip-metrics">
        <div><span>定向券已发</span><strong>{{ repurchaseMetric('issuedCount') }}</strong><small>系统记录</small></div>
        <div><span>已核销</span><strong>{{ repurchaseMetric('redeemedCount') }}</strong><small>核销率 {{ formatRedemptionRate(overallRedemptionRate) }}</small></div>
        <div><span>复购顾客</span><strong>{{ repurchaseMetric('repeatCustomers') }}</strong><small>用券且此前有已付订单</small></div>
        <div><span>券关联订单已确认金额</span><strong>{{ repurchase ? formatCents(repurchaseTotalsData.orderAmountCents) : '—' }}</strong><small>平台内交易，非门店全部营收</small></div>
      </div>
    </section>

    <section v-if="canUseGrowth" class="repurchase-card" aria-label="复购漏斗">
      <header class="repurchase-head">
        <div>
          <span class="repurchase-eyebrow">复购漏斗</span>
          <h2>{{ repurchase?.conclusion_card?.title || '分层发券到复购' }}</h2>
          <p>{{ repurchase?.conclusion_card?.summary || '分层人数、定向券核销与复购订单均为系统记录，不估算增量。' }}</p>
        </div>
        <span v-if="repurchase" class="repurchase-source">{{ repurchase.source || '系统记录' }}<template v-if="repurchase.as_of_date"> · {{ repurchase.as_of_date }}</template></span>
      </header>
      <el-skeleton v-if="repurchaseLoading && !repurchase" :rows="3" animated />
      <el-alert v-else-if="repurchaseError" type="error" show-icon :closable="false" title="复购漏斗加载失败" :description="repurchaseError">
        <template #default><el-button size="small" type="primary" plain @click="loadRepurchase">重试</el-button></template>
      </el-alert>
      <el-empty v-else-if="repurchaseEmpty" :image-size="72" description="暂无分层顾客，也未发过定向券；有顾客完成有效交易后，这里会显示分层与复购数据。" />
      <div v-else class="repurchase-rows">
        <div class="repurchase-row repurchase-row--head" aria-hidden="true">
          <span>分层</span><span>当前人数</span><span>已发券</span><span>已核销</span><span>核销率</span><span>复购顾客</span><span>券关联订单已确认金额</span>
        </div>
        <div v-for="segment in repurchase.segments" :key="segment.segment" class="repurchase-row">
          <strong>{{ segment.segment_name }}</strong>
          <span>{{ segment.current_customers }}</span>
          <span>{{ segment.issued_count }}</span>
          <span>{{ segment.redeemed_count }}</span>
          <span>{{ formatRedemptionRate(segment.redemption_rate) }}</span>
          <span>{{ segment.repeat_customers }}</span>
          <span>{{ formatCents(segment.order_amount_cents) }}</span>
        </div>
      </div>
      <p v-if="repurchase?.note" class="repurchase-note">{{ repurchase.note }}</p>
    </section>

    <CustomerSegmentCouponPanel v-if="canWrite" />

    <DataPanel
      eyebrow="顾客档案"
      title="顾客档案"
      description="搜索匹配手机号或最近门店名；门店筛选只按顾客最新一单的门店。沉睡分层以后端返回为准：轻度 31–60 天、中度 61–90 天、重度 91 天以上未到店。"
    >
      <div class="filter-row">
        <el-input
          v-model="filters.keyword"
          clearable
          placeholder="搜索手机号 / 最近门店名"
          class="keyword-input"
          @keyup.enter="reload"
        />
        <el-select v-model="filters.dormant_tier" clearable placeholder="全部沉睡分层" class="filter-item" @change="reload">
          <el-option label="轻度沉睡（31–60 天）" value="light" />
          <el-option label="中度沉睡（61–90 天）" value="medium" />
          <el-option label="重度沉睡（91 天以上）" value="deep" />
          <el-option label="非沉睡（30 天以内）" value="active" />
        </el-select>
        <el-select v-model="filters.store_id" clearable placeholder="全部门店" class="filter-item" @change="reload">
          <el-option v-for="store in stores" :key="store.id" :label="store.name" :value="store.id" />
        </el-select>
        <el-select v-model="filters.sort_by" placeholder="排序" class="filter-item" @change="reload">
          <el-option label="按最近到店" value="" />
          <el-option label="按订单数" value="order_count" />
          <el-option label="按累计消费" value="total_amount" />
        </el-select>
        <el-select v-model="filters.sort_order" placeholder="顺序" class="filter-item" @change="reload">
          <el-option label="降序" value="desc" />
          <el-option label="升序" value="asc" />
        </el-select>
        <el-button type="primary" :loading="loading" @click="reload">查询</el-button>
        <el-button @click="resetFilters">重置</el-button>
      </div>
      <p class="filter-hint">门店筛选只匹配顾客最新一单的门店；在 A 店买过、最新一单在 B 店的顾客，筛 A 店时不会出现。沉睡标签与新客 / 常客互斥：沉睡优先，非沉睡按单数分新客（1 单）与常客（2 单及以上）。</p>

      <el-skeleton v-if="firstLoading" :rows="6" animated />
      <template v-else>
        <div class="customers-table-wrap">
        <el-table
          v-loading="loading"
          :data="customers"
          :empty-text="emptyText"
          style="width: 100%"
        >
          <template #empty>
            <el-empty :description="emptyText">
              <el-button v-if="hasActiveFilters" type="primary" plain @click="resetFilters">清空筛选</el-button>
              <el-button v-else-if="canWrite" type="primary" plain @click="router.push('/merchant/ops-dashboard?tab=dormant')">去经营看板查看沉睡顾客</el-button>
              <el-button v-else type="primary" plain @click="router.push('/merchant/subscription')">查看续费</el-button>
            </el-empty>
          </template>
          <el-table-column label="手机号（脱敏）" min-width="150">
            <template #default="{ row }">{{ row.customer_phone || '-' }}</template>
          </el-table-column>
          <el-table-column label="标签" width="190">
            <template #default="{ row }">
              <el-tag :type="opsCustomerSegmentType(row)">{{ opsCustomerSegmentLabel(row) }}</el-tag>
              <el-tag v-if="row.ai_tag" size="small" type="info" class="ai-tag">{{ row.ai_tag }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column prop="order_count" label="订单数" width="90" />
          <el-table-column label="累计消费" width="130">
            <template #default="{ row }">{{ formatCents(row.total_amount) }}</template>
          </el-table-column>
          <el-table-column label="上次到店" width="180">
            <template #default="{ row }">{{ formatTime(row.last_paid_at || row.last_order_at) }}</template>
          </el-table-column>
          <el-table-column label="最近门店" min-width="150">
            <template #default="{ row }">{{ row.store_name || '-' }}</template>
          </el-table-column>
          <el-table-column label="最近订单状态" width="120">
            <template #default="{ row }">{{ statusLabel(row.last_status) }}</template>
          </el-table-column>
          <el-table-column label="建议" min-width="220">
            <template #default="{ row }">{{ row.ai_suggestion || '-' }}</template>
          </el-table-column>
          <el-table-column label="操作" width="150" fixed="right">
            <template #default="{ row }">
              <el-button v-if="row.dormant_tier" size="small" type="primary" plain @click="openWakeDraft(row)">唤醒草稿</el-button>
              <span v-else class="muted">-</span>
            </template>
          </el-table-column>
        </el-table>
        </div>

        <div class="customers-pagination">
          <el-pagination
            background
            layout="total, prev, pager, next"
            :total="total"
            :page-size="pageSize"
            :current-page="page"
            @current-change="changePage"
          />
        </div>
      </template>
    </DataPanel>

    <el-dialog v-model="wakeDialogVisible" :title="wakeDialogTitle" width="min(520px, calc(100vw - 32px))">
      <p class="wake-draft">{{ wakeDraft }}</p>
      <p class="wake-note">唤醒草稿是模板文案，供商家自己发给顾客，内权益由商家填写，绝不承诺平台没有的优惠，也绝不写顾客评价。</p>
      <template #footer>
        <el-button v-if="canWrite" plain @click="router.push('/merchant/ops-dashboard?tab=dormant')">去经营看板查看</el-button>
        <el-button type="primary" @click="copyWakeDraft">复制草稿</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useMerchantAuthStore } from '../../stores/merchantAuth'
import { merchantCanWriteBusiness, merchantSubscriptionAccessState, merchantSubscriptionActions } from '../../utils/merchantSubscriptionState'
import { ElMessage } from 'element-plus'
import { fetchMerchantCustomers, fetchMerchantRepurchaseLoop, fetchMerchantStores } from '../../api/modules'
import CustomerSegmentCouponPanel from '../../components/CustomerSegmentCouponPanel.vue'
import DataPanel from '../../components/design/DataPanel.vue'
import PageHeader from '../../components/design/PageHeader.vue'
import { formatRedemptionRate, repurchaseIsEmpty, repurchaseTotals } from '../../utils/repurchaseLoop'
import { formatCents } from '../../utils/aiCostControl'
import { opsCustomerSegmentLabel, opsCustomerSegmentType, opsDormantDraft, opsDormantTierName } from '../../utils/opsDashboard'

const router = useRouter()
const authStore = useMerchantAuthStore()
const canWrite = computed(() => merchantCanWriteBusiness(authStore.merchant || {}))
const canUseGrowth = computed(() => merchantSubscriptionActions(merchantSubscriptionAccessState(authStore.merchant || {})).canUseGrowth)
const repurchase = ref(null)
const repurchaseLoading = ref(false)
const repurchaseError = ref('')
const repurchaseTotalsData = computed(() => repurchaseTotals(repurchase.value))
const repurchaseEmpty = computed(() => repurchaseIsEmpty(repurchase.value))
const overallRedemptionRate = computed(() => repurchaseTotalsData.value.issuedCount > 0
  ? repurchaseTotalsData.value.redeemedCount / repurchaseTotalsData.value.issuedCount
  : null)
const repurchaseMetric = (key) => (repurchase.value ? repurchaseTotalsData.value[key] : '—')
const customers = ref([])
const stores = ref([])
const total = ref(0)
const page = ref(1)
const pageSize = 10
const loading = ref(false)
const firstLoading = ref(true)
const filters = reactive({ keyword: '', dormant_tier: '', store_id: undefined, sort_by: '', sort_order: 'desc' })
const wakeDialogVisible = ref(false)
const wakeDraft = ref('')
const wakeDialogTitle = ref('唤醒草稿')
let customersRequestSequence = 0

const hasActiveFilters = computed(() => Boolean(
  filters.keyword || filters.dormant_tier || filters.store_id || filters.sort_by || filters.sort_order !== 'desc'
))
const emptyText = computed(() => {
  if (hasActiveFilters.value) return '当前筛选条件下暂无顾客档案，可清空筛选后重新查看'
  return '暂无顾客档案，有顾客完成有效交易后会在这里出现'
})

const loadStores = async () => {
  try {
    const res = await fetchMerchantStores({ page: 1, page_size: 100 })
    stores.value = res.data.list || []
  } catch {
    stores.value = []
  }
}

const loadCustomers = async () => {
  const requestSequence = ++customersRequestSequence
  loading.value = true
  try {
    const params = { page: page.value, page_size: pageSize }
    if (filters.keyword) params.keyword = filters.keyword.trim()
    if (filters.dormant_tier) params.dormant_tier = filters.dormant_tier
    if (filters.store_id) params.store_id = filters.store_id
    if (filters.sort_by) params.sort_by = filters.sort_by
    if (filters.sort_order) params.sort_order = filters.sort_order
    const res = await fetchMerchantCustomers(params)
    if (requestSequence !== customersRequestSequence) return
    customers.value = res.data.list || []
    total.value = res.data.total || 0
  } catch (err) {
    if (requestSequence !== customersRequestSequence) return
    ElMessage.error(err?.response?.data?.message || '加载顾客列表失败')
  } finally {
    if (requestSequence === customersRequestSequence) {
      loading.value = false
      firstLoading.value = false
    }
  }
}

const reload = async () => {
  page.value = 1
  await loadCustomers()
}

const resetFilters = async () => {
  filters.keyword = ''
  filters.dormant_tier = ''
  filters.store_id = undefined
  filters.sort_by = ''
  filters.sort_order = 'desc'
  await reload()
}

const changePage = async (nextPage) => {
  page.value = nextPage
  await loadCustomers()
}

const openWakeDraft = (row) => {
  // 草稿复用经营看板模板原文（opsDormantDraft），本页不生成新文案。
  wakeDraft.value = opsDormantDraft(row.dormant_tier)
  wakeDialogTitle.value = `${opsDormantTierName(row.dormant_tier)} · 唤醒草稿`
  wakeDialogVisible.value = true
}

const copyText = async (text) => {
  try {
    await navigator.clipboard.writeText(text)
    ElMessage.success('已复制')
  } catch {
    const area = document.createElement('textarea')
    area.value = text
    document.body.appendChild(area)
    area.select()
    document.execCommand('copy')
    document.body.removeChild(area)
    ElMessage.success('已复制')
  }
}

const copyWakeDraft = () => copyText(wakeDraft.value)

const formatTime = (value) => (value ? new Date(value).toLocaleString('zh-CN', { hour12: false }) : '-')
const statusLabel = (status) => ({
  pending: '待支付',
  submitted: '已提交',
  payment_confirming: '待确认收款',
  preparing: '制作中',
  received: '待接单',
  accepted: '已接单',
  completed: '已完成',
  closed: '已关闭',
  failed: '支付失败'
}[status] || status || '-')

const loadRepurchase = async () => {
  if (!canUseGrowth.value) return
  repurchaseLoading.value = true
  repurchaseError.value = ''
  try {
    const res = await fetchMerchantRepurchaseLoop()
    repurchase.value = res.data || null
  } catch (err) {
    repurchaseError.value = err?.response?.data?.message || '请稍后重试，顾客档案不受影响。'
  } finally {
    repurchaseLoading.value = false
  }
}

const reloadAll = async () => {
  await Promise.all([reload(), loadRepurchase()])
}

onMounted(async () => {
  await Promise.all([loadStores(), loadCustomers(), loadRepurchase()])
})
</script>

<style scoped>
.customers-page {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 16px;
}

.customers-page > * {
  min-width: 0;
}

.filter-row {
  display: flex;
  gap: 10px;
  flex-wrap: wrap;
  align-items: center;
}

.keyword-input {
  min-width: 220px;
  flex: 1;
}

.filter-item {
  width: 190px;
}

.filter-hint {
  margin: 12px 0 0;
  color: #94a3b8;
  font-size: 12px;
  line-height: 1.6;
}

.ai-tag {
  margin-left: 6px;
}

.muted {
  color: #94a3b8;
}

.wake-draft {
  margin: 0;
  color: #334155;
  font-size: 14px;
  line-height: 1.8;
}

.wake-note {
  margin: 14px 0 0;
  color: #94a3b8;
  font-size: 12px;
  line-height: 1.6;
}

.customers-pagination {
  display: flex;
  justify-content: flex-end;
  margin-top: 16px;
}

.customers-strip { display: grid; grid-template-columns: minmax(200px, .75fr) 2.6fr; background: #fff; border: 1px solid var(--border, #e2e8f0); border-radius: 12px; overflow: hidden; }
.strip-main { padding: 18px 22px; border-right: 1px solid var(--border, #e2e8f0); }
.strip-main span, .strip-metrics span { display: block; color: var(--muted, #64748b); font-size: 13px; }
.strip-main strong { display: block; margin: 7px 0 5px; font-size: 30px; line-height: 1.1; color: #0f172a; }
.strip-main small, .strip-metrics small { display: block; color: var(--muted, #64748b); font-size: 12px; line-height: 1.5; }
.strip-metrics { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); }
.strip-metrics > div { padding: 18px 20px; }
.strip-metrics > div + div { border-left: 1px solid #eef2f7; }
.strip-metrics strong { display: block; margin: 7px 0 5px; font-size: 20px; line-height: 1.15; color: #0f172a; white-space: nowrap; }
.repurchase-card { padding: 18px; background: #fff; border: 1px solid #dce8f5; border-radius: 12px; }
.repurchase-head { display: flex; justify-content: space-between; gap: 16px; margin-bottom: 12px; }
.repurchase-eyebrow { color: #2563eb; font-size: 12px; font-weight: 600; }
.repurchase-head h2 { margin: 4px 0 6px; color: #0f172a; font-size: 17px; }
.repurchase-head p, .repurchase-note { margin: 0; color: #64748b; font-size: 13px; line-height: 1.6; }
.repurchase-source { flex: none; color: #94a3b8; font-size: 12px; }
.repurchase-rows { overflow-x: auto; }
.repurchase-row { display: grid; grid-template-columns: minmax(120px, 1.4fr) repeat(6, minmax(84px, 1fr)); gap: 12px; align-items: center; min-width: 680px; padding: 10px 4px; border-top: 1px solid #eef2f7; color: #334155; font-size: 13px; }
.repurchase-row--head { border-top: 0; color: #94a3b8; font-size: 12px; }
.repurchase-note { margin-top: 10px; font-size: 12px; }
.customers-table-wrap { overflow-x: auto; }
@media (max-width: 1180px) {
  .customers-strip { grid-template-columns: 1fr; }
  .strip-main { border-right: 0; border-bottom: 1px solid var(--border, #e2e8f0); }
  .strip-metrics { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .strip-metrics > div:nth-child(odd) { border-left: 0; }
  .strip-metrics > div:nth-child(n+3) { border-top: 1px solid #eef2f7; }
}
@media (max-width: 640px) {
  .strip-metrics { grid-template-columns: 1fr; }
  .strip-metrics > div + div { border-left: 0; border-top: 1px solid #eef2f7; }
  .filter-item, .keyword-input { width: 100%; }
}
</style>
