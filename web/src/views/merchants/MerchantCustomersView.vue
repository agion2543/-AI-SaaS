<template>
  <div class="customers-page">
    <PageHero
      eyebrow="CUSTOMER LIST"
      title="顾客列表"
      description="按有效交易汇总的顾客档案：手机号仅展示打码，沉睡分层按最后一次有效交易的付款时间算，30 天以内不沉睡。只读列表，不做积分、储值与导出。"
      compact
    >
      <template #actions>
        <el-button v-if="canWrite" plain @click="router.push('/merchant/ops-dashboard?tab=dormant')">查看经营看板沉睡顾客</el-button>
        <el-button type="primary" :loading="loading" @click="reload">刷新</el-button>
      </template>
    </PageHero>

    <CustomerSegmentCouponPanel v-if="canWrite" />

    <DataPanel
      eyebrow="CUSTOMERS"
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

    <el-dialog v-model="wakeDialogVisible" :title="wakeDialogTitle" width="520px">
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
import { merchantCanWriteBusiness } from '../../utils/merchantSubscriptionState'
import { ElMessage } from 'element-plus'
import { fetchMerchantCustomers, fetchMerchantStores } from '../../api/modules'
import CustomerSegmentCouponPanel from '../../components/CustomerSegmentCouponPanel.vue'
import DataPanel from '../../components/design/DataPanel.vue'
import PageHero from '../../components/design/PageHero.vue'
import { formatCents } from '../../utils/aiCostControl'
import { opsCustomerSegmentLabel, opsCustomerSegmentType, opsDormantDraft, opsDormantTierName } from '../../utils/opsDashboard'

const router = useRouter()
const authStore = useMerchantAuthStore()
const canWrite = computed(() => merchantCanWriteBusiness(authStore.merchant || {}))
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

onMounted(async () => {
  await Promise.all([loadStores(), loadCustomers()])
})
</script>

<style scoped>
.customers-page {
  display: grid;
  gap: 16px;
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
</style>
