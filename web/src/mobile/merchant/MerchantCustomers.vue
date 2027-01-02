<template>
  <div class="merchant-customers">
    <SqTopBar title="顾客列表" />

    <van-search
      v-model="filters.keyword"
      shape="round"
      placeholder="搜索手机号 / 最近门店名"
      @search="reload"
      @clear="reload"
    />

    <section v-if="customerLoop" class="customer-summary" aria-label="顾客概览">
      <button type="button" @click="setDormant('')"><strong>{{ customerLoop.segments.total }}</strong><span>全部顾客</span></button>
      <button type="button" @click="setDormant('active')"><strong>{{ customerLoop.segments.active ?? (customerLoop.segments.total - customerLoop.segments.light - customerLoop.segments.medium - customerLoop.segments.deep) }}</strong><span>近期到店</span></button>
      <button type="button" @click="setDormant('deep')"><strong>{{ customerLoop.segments.light + customerLoop.segments.medium + customerLoop.segments.deep }}</strong><span>沉睡顾客</span></button>
    </section>

    <van-dropdown-menu>
      <van-dropdown-item v-model="filters.dormant_tier" :options="dormantOptions" @change="reload" />
      <van-dropdown-item v-model="filters.store_id" :options="storeOptions" @change="reload" />
      <van-dropdown-item v-model="filters.sort_by" :options="sortOptions" @change="reload" />
    </van-dropdown-menu>



    <div class="list-meta">
      <span>共 {{ total }} 位顾客</span>
      <van-button size="mini" plain type="primary" @click="toggleSortOrder">
        {{ filters.sort_order === 'asc' ? '升序 ↑' : '降序 ↓' }}
      </van-button>
    </div>

    <div v-if="firstLoading" class="skeleton-wrap">
      <van-skeleton title :row="3" />
      <van-skeleton title :row="3" />
    </div>

    <van-list
      v-model:loading="loading"
      v-model:error="loadError"
      :finished="finished"
      finished-text="没有更多了"
      error-text="加载失败，点击重试"
      @load="loadCustomers"
    >
      <div v-if="customers.length === 0 && !loading && (finished || loadError)" class="empty-customers">
        <van-empty :description="emptyDescription" />
        <van-button v-if="hasActiveFilters" plain type="primary" @click="resetFilters">清空筛选</van-button>
        <van-button v-else plain type="primary" @click="router.push('/m/merchant/home')">回首页</van-button>
      </div>

      <div v-for="row in customers" :key="row.customer_phone" class="customer-item">
        <van-cell-group inset>
          <van-cell>
            <template #title>
              <div class="customer-header">
                <span class="customer-avatar" :class="`seg-${segmentTagType(row)}`" aria-hidden="true">{{ (row.customer_phone || '客').slice(-2) }}</span>
                <span class="customer-phone">{{ row.customer_phone || '-' }}</span>
                <van-tag :type="segmentTagType(row)">{{ opsCustomerSegmentLabel(row) }}</van-tag>
                <van-tag v-if="row.ai_tag" size="mini" type="primary" plain>{{ row.ai_tag }}</van-tag>
              </div>
            </template>
          </van-cell>
          <van-cell>
            <!-- Vant Cell 只在有 #title（或 title 属性）时才渲染 #label；
                 这里只有 #label 时详情行会被整行丢弃，改用 #title 承载详情。 -->
            <template #title>
              <div class="customer-lines">
                <span><strong>{{ row.order_count || 0 }} 单</strong> · 累计 <strong>{{ formatCents(row.total_amount) }}</strong> · 客单 {{ row.order_count ? formatCents(Math.round((row.total_amount || 0) / row.order_count)) : '-' }}</span>
                <span>上次到店 {{ relativeDays(row.last_paid_at || row.last_order_at) }}（{{ formatTime(row.last_paid_at || row.last_order_at) }}）· {{ row.store_name || '未知门店' }}</span>
                <span v-if="row.ai_suggestion">{{ row.ai_suggestion }}</span>
              </div>
            </template>
            <template #value>
              <van-button
                v-if="row.dormant_tier"
                size="small"
                type="primary"
                plain
                @click="openWakeDraft(row)"
              >
                唤醒草稿
              </van-button>
            </template>
          </van-cell>
        </van-cell-group>
      </div>
    </van-list>

    <details class="customers-fold">
      <summary>口径说明<span>展开</span></summary>
      <p class="customers-hint">手机号仅展示打码；门店筛选只按顾客最新一单的门店；沉睡分层以后端返回为准（轻度 31–60 天、中度 61–90 天、重度 91 天以上未到店，30 天以内不沉睡）。只读列表，不做积分、储值与导出。</p>
    </details>
    <details v-if="customerLoop" class="customers-fold">
      <summary>顾客经营闭环与按分层发券<span>{{ customerLoop.segments.total }} 人 · 展开</span></summary>
      <van-cell-group inset class="loop-summary">
        <van-cell title="顾客经营闭环" :value="`${customerLoop.segments.total} 人`" />
        <van-cell title="沉睡顾客" :value="`轻 ${customerLoop.segments.light} · 中 ${customerLoop.segments.medium} · 深 ${customerLoop.segments.deep}`" />
        <van-cell title="唤醒与优惠券" :label="`已自行联系 ${customerLoop.wake.executed} 次 · ${opsCouponRedemptionText(customerLoop.coupons)}`" />
        <van-cell title="建议执行" :value="`已执行 ${customerLoop.suggestions.executed} 条`" />
      </van-cell-group>
      <CustomerSegmentCouponPanel />
    </details>

    <van-dialog
      v-model:show="wakeDialogVisible"
      :title="wakeDialogTitle"
      show-cancel-button
      confirm-button-text="复制草稿"
      cancel-button-text="关闭"
      @confirm="copyWakeDraft"
    >
      <p class="wake-draft">{{ wakeDraft }}</p>
      <p class="wake-note">唤醒草稿是模板文案，供商家自己发给顾客，内权益由商家填写，绝不承诺平台没有的优惠，也绝不写顾客评价。</p>
    </van-dialog>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { showToast, showSuccessToast } from 'vant'
import { fetchMerchantCustomers, fetchMerchantStores, fetchCustomerOpsLoop } from '@/api/modules'
import CustomerSegmentCouponPanel from '@/components/CustomerSegmentCouponPanel.vue'
import SqTopBar from '@/components/mobile/SqTopBar.vue'

import { formatCents } from '@/utils/productPricing'
import { opsCustomerSegmentLabel, opsCustomerSegmentType, opsDormantDraft, opsDormantTierName, opsCouponRedemptionText } from '@/utils/opsDashboard'

const router = useRouter()

const customers = ref([])
const stores = ref([])
const total = ref(0)
const page = ref(1)
const pageSize = 10
const loading = ref(false)
const firstLoading = ref(true)
const loadError = ref(false)
const finished = ref(false)
const filters = reactive({ keyword: '', dormant_tier: '', store_id: '', sort_by: '', sort_order: 'desc' })
const customerLoop = ref(null)
const wakeDialogVisible = ref(false)
const wakeDraft = ref('')
const wakeDialogTitle = ref('唤醒草稿')
let customersRequestSequence = 0

const dormantOptions = [
  { text: '全部沉睡分层', value: '' },
  { text: '轻度沉睡（31–60 天）', value: 'light' },
  { text: '中度沉睡（61–90 天）', value: 'medium' },
  { text: '重度沉睡（91 天以上）', value: 'deep' },
  { text: '非沉睡（30 天以内）', value: 'active' },
]
const storeOptions = computed(() => [
  { text: '全部门店', value: '' },
  ...stores.value.map((store) => ({ text: store.name, value: String(store.id) })),
])
const sortOptions = [
  { text: '按最近到店', value: '' },
  { text: '按订单数', value: 'order_count' },
  { text: '按累计消费', value: 'total_amount' },
]
const hasActiveFilters = computed(() => Boolean(
  filters.keyword || filters.dormant_tier || filters.store_id || filters.sort_by || filters.sort_order !== 'desc'
))
const emptyDescription = computed(() => (
  hasActiveFilters.value
    ? '当前筛选条件下暂无顾客档案，可清空筛选后重新查看'
    : '暂无顾客档案，有顾客完成有效交易后会在这里出现'
))

// van-tag 没有空 type 档位之外的语义：新客用 default，复用与 PC 端一致的映射。
const segmentTagType = (row) => opsCustomerSegmentType(row) || 'default'

const formatTime = (value) => {
  if (!value) return '-'
  return new Date(value).toLocaleString('zh-CN', { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' })
}

const loadStores = async () => {
  try {
    const res = await fetchMerchantStores({ page: 1, page_size: 100 })
    stores.value = res.data.list || []
  } catch {
    stores.value = []
  }
}

async function loadCustomers() {
  const requestSequence = ++customersRequestSequence
  loading.value = true
  loadError.value = false
  try {
    const params = { page: page.value, page_size: pageSize }
    if (filters.keyword) params.keyword = filters.keyword.trim()
    if (filters.dormant_tier) params.dormant_tier = filters.dormant_tier
    if (filters.store_id) params.store_id = Number(filters.store_id)
    if (filters.sort_by) params.sort_by = filters.sort_by
    if (filters.sort_order) params.sort_order = filters.sort_order
    const res = await fetchMerchantCustomers(params)
    if (requestSequence !== customersRequestSequence) return
    const data = res.data.list || []
    total.value = res.data.total || 0
    if (page.value === 1) {
      customers.value = data
    } else {
      customers.value.push(...data)
    }
    if (data.length < pageSize) {
      finished.value = true
    } else {
      page.value += 1
    }
  } catch (e) {
    if (requestSequence !== customersRequestSequence) return
    console.error('加载顾客列表失败:', e)
    loadError.value = true
    showToast(e?.response?.data?.message || '加载失败')
  } finally {
    if (requestSequence === customersRequestSequence) {
      loading.value = false
      firstLoading.value = false
    }
  }
}

const setDormant = (tier) => { filters.dormant_tier = tier; reload() }
const relativeDays = (value) => {
  if (!value) return '暂无记录'
  const days = Math.floor((Date.now() - new Date(value).getTime()) / 86400000)
  if (days <= 0) return '今天'
  if (days === 1) return '昨天'
  return `${days} 天前`
}

const reload = () => {
  page.value = 1
  finished.value = false
  customers.value = []
  loadCustomers()
}

const resetFilters = () => {
  filters.keyword = ''
  filters.dormant_tier = ''
  filters.store_id = ''
  filters.sort_by = ''
  filters.sort_order = 'desc'
  reload()
}

const toggleSortOrder = () => {
  filters.sort_order = filters.sort_order === 'asc' ? 'desc' : 'asc'
  reload()
}

const openWakeDraft = (row) => {
  // 草稿复用经营看板模板原文（opsDormantDraft），本页不生成新文案。
  wakeDraft.value = opsDormantDraft(row.dormant_tier)
  wakeDialogTitle.value = `${opsDormantTierName(row.dormant_tier)} · 唤醒草稿`
  wakeDialogVisible.value = true
}

const copyWakeDraft = async () => {
  try {
    await navigator.clipboard.writeText(wakeDraft.value)
    showSuccessToast('已复制')
  } catch {
    const area = document.createElement('textarea')
    area.value = wakeDraft.value
    document.body.appendChild(area)
    area.select()
    document.execCommand('copy')
    document.body.removeChild(area)
    showSuccessToast('已复制')
  }
}

onMounted(async () => {
  await loadStores()
  try {
    const res = await fetchCustomerOpsLoop()
    customerLoop.value = res.data || null
  } catch {
    customerLoop.value = null
  }
})
</script>

<style scoped>
.merchant-customers {
  min-height: 100vh;
  padding-bottom: 80px;
  background: #f7f8fa;
}

.loop-summary { margin: 12px 0; }
.customer-summary { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 8px; margin: 8px 16px 0; }
.customer-summary button { display: grid; gap: 2px; padding: 12px 8px; border: 1px solid var(--sq-border); border-radius: var(--sq-radius-card); background: var(--sq-card-bg); color: var(--sq-text); }
.customer-summary strong { font-size: 20px; color: var(--sq-primary-dark); font-variant-numeric: tabular-nums; }
.customer-summary span { font-size: 12px; color: var(--sq-text-secondary); }
.customer-avatar { display: grid; place-items: center; width: 36px; height: 36px; border-radius: 50%; background: var(--sq-soft-blue-bg); color: var(--sq-primary-dark); font-size: 12px; font-weight: 700; flex: none; }
.customer-avatar.seg-success { background: #dcfce7; color: #15803d; }
.customer-avatar.seg-warning { background: #fef3c7; color: #b45309; }
.customer-avatar.seg-danger { background: #fee2e2; color: #b91c1c; }
.customers-fold { margin: 8px 16px 0; border: 1px solid var(--sq-border); border-radius: var(--sq-radius-control); background: var(--sq-card-bg); }
.customers-fold summary { display: flex; align-items: center; justify-content: space-between; gap: 8px; min-height: 44px; padding: 0 12px; color: var(--sq-text); font-size: 14px; font-weight: 600; cursor: pointer; list-style: none; }
.customers-fold summary::-webkit-details-marker { display: none; }
.customers-fold summary span { color: var(--sq-primary); font-size: 12px; font-weight: 400; flex: none; }
.customers-hint {
  margin: 0 12px 12px;
  color: #7e8d94;
  font-size: 12px;
  line-height: 1.6;
}

.list-meta {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin: 12px 16px 0;
  color: #64747a;
  font-size: 12px;
}

.skeleton-wrap {
  display: grid;
  gap: 12px;
  margin: 12px 16px;
}

.empty-customers {
  display: grid;
  justify-items: center;
  gap: 4px;
  padding: 12px 0 24px;
}

.customer-item {
  margin: 8px 0;
}

.customer-header {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.customer-phone {
  font-weight: 700;
}

.customer-lines {
  display: grid;
  gap: 4px;
  color: #64747a;
  font-size: 12px;
  line-height: 1.5;
}

.wake-draft {
  margin: 12px 16px 0;
  color: #25363c;
  font-size: 14px;
  line-height: 1.8;
}

.wake-note {
  margin: 12px 16px 16px;
  color: #7e8d94;
  font-size: 12px;
  line-height: 1.6;
}
</style>
