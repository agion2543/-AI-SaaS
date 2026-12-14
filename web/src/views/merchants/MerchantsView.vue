<template>
  <div class="merchant-page">
    <PageHeader description="管理商家版本、订阅状态、冻结状态与后台开通权限；新注册默认基础免费版。这里是平台方日常运营商家的主工作台。">
      <template #actions>
        <el-button type="primary" :loading="loading" @click="load">刷新同步</el-button>
      </template>
    </PageHeader>

    <el-alert v-if="loadError" class="error-alert" :type="hasLoaded ? 'warning' : 'error'" show-icon :closable="false" :title="hasLoaded ? `商家列表刷新失败，以下为上次成功加载的数据：${loadError}` : loadError" description="未取得本次真实接口数据，不以空列表或 0 代替。">
      <template #default><el-button size="small" plain :loading="loading" @click="load">重试</el-button></template>
    </el-alert>
    <el-alert v-if="statsError" class="error-alert" type="warning" show-icon :closable="false" :title="`商家汇总统计加载失败：${statsError}`" description="汇总数字暂不可用，不以 0 代替；商家列表不受影响。" />

    <section class="summary-strip admin-merchants-summary-strip" aria-label="商家运营汇总">
      <article class="summary-strip__item summary-strip__item--hero">
        <div class="summary-strip__label">全部商家</div>
        <strong class="summary-strip__value">{{ statsLoaded ? merchantStats.total : '—' }}</strong>
        <p class="summary-strip__hint">服务端全量统计 · 按风险优先处理</p>
      </article>
      <article v-for="item in summaryItems" :key="item.label" class="summary-strip__item">
        <div class="summary-strip__label">{{ item.label }}</div>
        <strong class="summary-strip__value">{{ statsLoaded ? item.value : '—' }}</strong>
        <p class="summary-strip__hint">{{ item.hint }}</p>
      </article>
    </section>

    <section class="chip-strip">
      <button
        v-for="(item, index) in riskQuickFilters"
        :key="item.value || 'all'"
        type="button"
        class="motion-stagger-item"
        :style="{ '--stagger-delay': `${Math.min(index * 50, 200)}ms` }"
        :class="{ active: riskFilter === item.value }"
        @click="riskFilter = item.value; search()"
      >
        <span>{{ item.label }}</span>
        <strong>{{ statsLoaded ? item.valueText : '—' }}</strong>
        <small>{{ item.hint }}</small>
      </button>
    </section>

    <DataPanel title="商家列表" description="支持搜索、状态筛选、订阅筛选、排序、冻结恢复与后台开通订阅。">
      <el-collapse v-model="filtersOpen" class="filter-collapse">
        <el-collapse-item name="filters">
          <template #title>
            <span class="filter-collapse-title">筛选条件<small>搜索、状态、订阅、风险与排序。</small></span>
          </template>
      <div class="filter-bar">
        <el-input v-model="keyword" clearable placeholder="搜索商家名称或手机号" @keyup.enter="search" />
        <el-select v-model="status" clearable placeholder="商家状态" @change="search">
          <el-option label="待处理" value="pending" />
          <el-option label="正常" value="active" />
          <el-option label="已冻结" value="suspended" />
        </el-select>
        <el-select v-model="subscriptionFilter" clearable placeholder="订阅状态" @change="search">
          <el-option label="订阅中" value="active" />
          <el-option label="未订阅/过期" value="inactive" />
        </el-select>
        <el-select v-model="riskFilter" clearable placeholder="风险筛选" @change="search">
          <el-option label="高风险" value="high" />
          <el-option label="需关注" value="watch" />
          <el-option label="有未处理跟进" value="follow_up" />
          <el-option label="待结算" value="settlement" />
          <el-option label="收款待审" value="payment_pending" />
          <el-option label="收款缺码" value="payment_missing_qr" />
        </el-select>
        <el-select v-model="sortBy" placeholder="排序字段" @change="search">
          <el-option label="风险优先" value="risk_score" />
          <el-option label="未处理跟进" value="open_follow_up_count" />
          <el-option label="交易额" value="trade_amount" />
          <el-option label="注册时间" value="created_at" />
          <el-option label="到期时间" value="subscription_expire_at" />
          <el-option label="商家名称" value="name" />
          <el-option label="商家 ID" value="id" />
        </el-select>
        <el-select v-model="sortOrder" placeholder="排序方式" @change="search">
          <el-option label="降序" value="desc" />
          <el-option label="升序" value="asc" />
        </el-select>
        <div class="filter-actions">
          <el-button type="primary" @click="search">查询</el-button>
          <el-button @click="reset">重置</el-button>
        </div>
      </div>
        </el-collapse-item>
      </el-collapse>

      <el-skeleton v-if="loading && !merchants.length" :rows="6" animated class="page-skeleton" />
      <template v-else>
      <div class="table-scroll">
      <el-table
        v-loading="loading"
        :data="merchants"
        :empty-text="loadError && !hasLoaded ? '商家列表加载失败，请重试' : '暂无商家数据（当前筛选无匹配）'"
        @sort-change="handleTableSort"
      >
        <el-table-column label="排名" width="80">
          <template #default="{ $index }">#{{ (page - 1) * pageSize + $index + 1 }}</template>
        </el-table-column>
        <el-table-column prop="id" label="ID" width="80" sortable="custom" />
        <el-table-column prop="name" label="商家名称" min-width="180" sortable="custom">
          <template #default="{ row }">
            <div class="name-cell">
              <strong>{{ row.name }}</strong>
              <el-tag v-if="newestMerchant?.id === row.id" size="small" type="success">最新注册</el-tag>
            </div>
          </template>
        </el-table-column>
        <el-table-column label="联系人手机号（脱敏）" min-width="150">
          <template #default="{ row }">{{ maskPhone(row.contact_phone) }}</template>
        </el-table-column>
        <el-table-column label="风险等级" width="120">
          <template #default="{ row }">
            <el-tag :type="riskLevel(row).type">{{ riskLevel(row).label }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="商家状态" width="120">
          <template #default="{ row }">
            <el-tag :type="statusType(row.status)">{{ statusLabel(row.status) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="交易/退款" min-width="150" sortable="custom" prop="trade_amount">
          <template #default="{ row }">
            <div class="ops-cell">
              <strong>{{ formatMoney(row.trade_amount) }}</strong>
              <small>退款 {{ percent(refundRate(row)) }}</small>
            </div>
          </template>
        </el-table-column>
        <el-table-column label="异常" min-width="190">
          <template #default="{ row }">
            <div class="risk-tags">
              <el-tag v-if="row.failed_order_count" size="small" type="danger">支付失败 {{ row.failed_order_count }}</el-tag>
              <el-tag v-if="row.received_order_count" size="small" type="warning">待接单 {{ row.received_order_count }}</el-tag>
              <el-tag v-if="row.pending_settlement_count || row.unsettled_order_count" size="small" type="warning">待结算 {{ row.pending_settlement_count || row.unsettled_order_count }}</el-tag>
              <el-tag v-if="row.open_follow_up_count" size="small" type="primary">跟进 {{ row.open_follow_up_count }}</el-tag>
              <span v-if="!riskTags(row).length" class="muted">暂无异常</span>
            </div>
          </template>
        </el-table-column>
        <el-table-column label="订阅状态" width="140">
          <template #default="{ row }">
            <el-tag :type="subscriptionValid(row) ? 'success' : 'info'">
              {{ subscriptionValid(row) ? '订阅中' : '未订阅' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="收款审核" min-width="170">
          <template #default="{ row }">
            <div class="ops-cell">
              <el-tag :type="paymentAuditType(row)">{{ paymentAuditLabel(row) }}</el-tag>
              <small>{{ paymentQrSummary(row) }}</small>
            </div>
          </template>
        </el-table-column>
        <el-table-column prop="subscription_expire_at" label="到期时间" min-width="180" sortable="custom">
          <template #default="{ row }">{{ formatTime(row.subscription_expire_at || row.subscription_expired_at) }}</template>
        </el-table-column>
        <el-table-column prop="created_at" label="注册时间" min-width="180" sortable="custom">
          <template #default="{ row }">{{ formatTime(row.created_at) }}</template>
        </el-table-column>
        <el-table-column label="操作" width="180" fixed="right">
          <template #default="{ row }">
            <div class="action-row">
              <el-button size="small" @click="goDetail(row)">详情</el-button>
              <el-button v-if="canOperate && row.status !== 'active'" type="primary" size="small" @click="changeStatus(row, 'active')">
                通过/恢复
              </el-button>
              <el-button v-if="canOperate && row.status === 'active'" type="danger" plain size="small" @click="changeStatus(row, 'suspended')">
                冻结
              </el-button>
              <el-dropdown v-if="canManageSubscriptions" trigger="click">
                <el-button size="small">
                  更多<el-icon><ArrowDown /></el-icon>
                </el-button>
                <template #dropdown>
                  <el-dropdown-menu>
                    <el-dropdown-item @click="quickOpen(row, 'month')">开通月付</el-dropdown-item>
                    <el-dropdown-item @click="quickOpen(row, 'year')">开通年付</el-dropdown-item>
                    <el-dropdown-item @click="openCustomDialog(row)">自定义时长</el-dropdown-item>
                  </el-dropdown-menu>
                </template>
              </el-dropdown>
            </div>
          </template>
        </el-table-column>
      </el-table>
      </div>

      <div class="pager">
        <el-pagination
          background
          layout="total, sizes, prev, pager, next"
          :total="total"
          :page-size="pageSize"
          :current-page="page"
          :page-sizes="[10, 20, 50]"
          @size-change="handleSizeChange"
          @current-change="handlePageChange"
        />
      </div>
      </template>
    </DataPanel>

    <el-dialog v-model="dialogVisible" title="自定义开通 / 调整订阅" width="min(520px, calc(100vw - 32px))">
      <el-form label-width="110px">
        <el-form-item label="商家">
          <el-input :model-value="currentMerchant?.name || '-'" disabled />
        </el-form-item>
        <el-form-item label="套餐">
          <el-select v-model="subscriptionForm.plan">
            <el-option label="月付" value="month" />
            <el-option label="年付" value="year" />
          </el-select>
        </el-form-item>
        <el-form-item label="调整天数">
          <el-input-number v-model="subscriptionForm.duration_days" :min="-3650" :max="3650" />
          <span class="form-tip">正数增加，负数减少，0 按套餐默认天数。</span>
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="subscriptionForm.note" maxlength="120" placeholder="例如：测试开通、补偿延期、人工扣减" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="savingSubscription" @click="submitCustomSubscription">保存调整</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useAuthStore } from '../../stores/auth'
import { fetchMerchants, fetchMerchantStats, openMerchantSubscription, updateMerchantStatus } from '../../api/modules'
import DataPanel from '../../components/design/DataPanel.vue'
import PageHeader from '../../components/design/PageHeader.vue'
import { ElDropdown, ElDropdownItem, ElDropdownMenu, ElIcon } from 'element-plus'
import { ArrowDown } from '@element-plus/icons-vue'
import { createLatestRequestGuard } from '../../utils/latestRequest'
import 'element-plus/es/components/dropdown/style/css'
import 'element-plus/es/components/dropdown-menu/style/css'
import 'element-plus/es/components/dropdown-item/style/css'
import 'element-plus/es/components/icon/style/css'

const merchants = ref([])
const total = ref(0)
const emptyMerchantStats = () => ({
  total: 0,
  subscribed_count: 0,
  high_risk_count: 0,
  watch_count: 0,
  open_follow_up_count: 0,
  payment_pending_count: 0,
  payment_missing_qr_count: 0,
  pending_settlement_merchant_count: 0
})
// 指标卡与风险快捷条全部取服务端统计（全量聚合），不再按当前页拼凑。
const merchantStats = ref(emptyMerchantStats())
const keyword = ref('')
const status = ref('')
const subscriptionFilter = ref('')
const riskFilter = ref('')
const sortBy = ref('risk_score')
const sortOrder = ref('desc')
const page = ref(1)
const pageSize = ref(20)
const loading = ref(false)
const loadError = ref('')
const statsError = ref('')
const hasLoaded = ref(false)
const statsLoaded = ref(false)
const loadGuard = createLatestRequestGuard()
// 筛选栏默认展开，可折叠（共用 .filter-collapse）。
const filtersOpen = ref(['filters'])
const dialogVisible = ref(false)
const currentMerchant = ref(null)
const savingSubscription = ref(false)
const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()
const canOperate = computed(() => authStore.isSuperAdmin || authStore.hasPermission('operations'))
const canManageSubscriptions = computed(() => authStore.isSuperAdmin || authStore.hasPermission('finance'))

const subscriptionForm = reactive({
  plan: 'month',
  duration_days: 30,
  note: ''
})

// “最新注册”只在按注册时间降序的第 1 页才标：分页后当前页未必含全站最新商家。
const newestMerchant = computed(() => (page.value === 1 && sortBy.value === 'created_at' && sortOrder.value === 'desc' ? merchants.value[0] || null : null))
const subscribedCount = computed(() => merchantStats.value.subscribed_count)
const unsubscribedCount = computed(() => merchantStats.value.total - subscribedCount.value)
const highRiskCount = computed(() => merchantStats.value.high_risk_count)
const watchRiskCount = computed(() => merchantStats.value.watch_count)
const openFollowUpCount = computed(() => merchantStats.value.open_follow_up_count)
const pendingSettlementMerchantCount = computed(() => merchantStats.value.pending_settlement_merchant_count)
const paymentPendingCount = computed(() => merchantStats.value.payment_pending_count)
const paymentMissingQrCount = computed(() => merchantStats.value.payment_missing_qr_count)
const summaryItems = computed(() => [
  { label: '订阅中', value: subscribedCount.value, hint: '当前有效订阅商家' },
  { label: '未订阅/过期', value: unsubscribedCount.value, hint: '含基础免费版商家' },
  { label: '高风险', value: highRiskCount.value, hint: '优先联系处理' },
  { label: '未处理跟进', value: openFollowUpCount.value, hint: '人工事项未关闭' },
  { label: '收款待审', value: paymentPendingCount.value, hint: '影响顾客端付款入口' }
])
const riskQuickFilters = computed(() => [
  { label: '全部商家', value: '', valueText: merchantStats.value.total, hint: '按风险优先排序' },
  { label: '高风险', value: 'high', valueText: highRiskCount.value, hint: '优先联系处理' },
  { label: '需关注', value: 'watch', valueText: watchRiskCount.value, hint: '退款、接单或订阅异常' },
  { label: '未处理跟进', value: 'follow_up', valueText: openFollowUpCount.value, hint: '人工事项未关闭' },
  { label: '收款待审', value: 'payment_pending', valueText: paymentPendingCount.value, hint: '影响顾客端付款入口' },
  { label: '收款缺码', value: 'payment_missing_qr', valueText: paymentMissingQrCount.value, hint: '商家收款码未补齐' },
  { label: '待结算', value: 'settlement', valueText: pendingSettlementMerchantCount.value, hint: '资金需要核对' }
])

const load = async () => {
  const token = loadGuard.begin()
  loading.value = true
  loadError.value = ''
  statsError.value = ''
  const params = {
    page: page.value,
    page_size: pageSize.value,
    t: Date.now(),
    keyword: keyword.value.trim() || undefined,
    status: status.value || undefined,
    subscription: subscriptionFilter.value || undefined,
    risk: riskFilter.value || undefined,
    sort_by: sortBy.value,
    sort_order: sortOrder.value
  }
  // 列表与汇总独立判定：空结果是正常空态；格式异常/权限不足/请求失败是错误态，不互相污染。
  const [listResult, statsResult] = await Promise.allSettled([fetchMerchants(params), fetchMerchantStats()])
  if (!loadGuard.isCurrent(token)) return
  if (listResult.status === 'fulfilled') {
    const data = listResult.value.data
    if (!data || !Array.isArray(data.list) || typeof data.total !== 'number') {
      loadError.value = '商家列表接口返回数据格式异常，请重试或检查后端服务。'
    } else {
      merchants.value = data.list
      total.value = data.total
      hasLoaded.value = true
    }
  } else {
    const err = listResult.reason
    loadError.value = err.response?.status === 403
      ? '权限不足：当前账号无权查看商家列表。'
      : (err.response?.data?.message || '商家列表加载失败，请重新登录后台或检查后端服务。')
    ElMessage.error(loadError.value)
  }
  if (statsResult.status === 'fulfilled' && statsResult.value.data && typeof statsResult.value.data === 'object') {
    merchantStats.value = statsResult.value.data
    statsLoaded.value = true
  } else {
    statsError.value = statsResult.status === 'rejected'
      ? (statsResult.reason.response?.data?.message || '统计接口请求失败')
      : '统计接口返回数据格式异常'
  }
  loading.value = false
}
const search = () => {
  page.value = 1
  load()
}

const handlePageChange = (nextPage) => {
  page.value = nextPage
  load()
}

const reset = () => {
  keyword.value = ''
  status.value = ''
  subscriptionFilter.value = ''
  riskFilter.value = ''
  sortBy.value = 'risk_score'
  sortOrder.value = 'desc'
  search()
}

const handleTableSort = ({ prop, order }) => {
  if (!prop) return
  sortBy.value = prop === 'subscription_expire_at' ? 'subscription_expire_at' : prop
  sortOrder.value = order === 'ascending' ? 'asc' : 'desc'
  search()
}

const handleSizeChange = (nextSize) => {
  pageSize.value = nextSize
  page.value = 1
  load()
}

const changeStatus = async (row, nextStatus) => {
  await updateMerchantStatus(row.id, { status: nextStatus })
  ElMessage.success('商家状态已更新')
  await load()
}

const quickOpen = async (row, plan) => {
  const planText = plan === 'year' ? '年付' : '月付'
  await ElMessageBox.confirm(`确定为“${row.name}”开通${planText}订阅吗？`, '开通订阅', { type: 'warning' })
  await openMerchantSubscription(row.id, {
    plan,
    duration_days: plan === 'year' ? 365 : 30,
    note: `后台开通${planText}`
  })
  ElMessage.success(`已为 ${row.name} 开通${planText}`)
  await load()
}

const openCustomDialog = (row) => {
  currentMerchant.value = row
  subscriptionForm.plan = row.subscription_plan === 'year' ? 'year' : 'month'
  subscriptionForm.duration_days = 30
  subscriptionForm.note = ''
  dialogVisible.value = true
}

const submitCustomSubscription = async () => {
  if (!currentMerchant.value) return
  savingSubscription.value = true
  try {
    await openMerchantSubscription(currentMerchant.value.id, { ...subscriptionForm })
    ElMessage.success('订阅时长已调整')
    dialogVisible.value = false
    await load()
  } finally {
    savingSubscription.value = false
  }
}

const goDetail = (row) => {
  router.push(`/admin/merchants/${row.id}`)
}

const dateValue = (value) => value ? new Date(value).getTime() || 0 : 0
const subscriptionValid = (row) => {
  const expire = row.subscription_expire_at || row.subscription_expired_at
  return row.subscription_status === 'active' && expire && dateValue(expire) > Date.now()
}

const statusLabel = (value) => ({ pending: '待处理', active: '正常', suspended: '已冻结' }[value] || value || '-')
const statusType = (value) => ({ pending: 'warning', active: 'success', suspended: 'danger' }[value] || 'info')
const refundRate = (row) => {
  const trade = Number(row.trade_amount || 0)
  return trade ? Number(row.refund_amount || 0) / trade : 0
}
const cancelRate = (row) => {
  const count = Number(row.order_count || 0)
  return count ? Number(row.closed_order_count || 0) / count : 0
}
const riskTags = (row) => {
  const tags = []
  if (row.status === 'suspended') tags.push('冻结')
  if (refundRate(row) >= 0.2) tags.push('退款高')
  if (cancelRate(row) >= 0.3) tags.push('取消高')
  if (Number(row.failed_order_count || 0) > 0) tags.push('支付失败')
  if (Number(row.received_order_count || 0) > 0) tags.push('待接单')
  if (Number(row.pending_settlement_count || row.unsettled_order_count || 0) > 0) tags.push('待结算')
  if (Number(row.open_follow_up_count || 0) > 0) tags.push('待跟进')
  if (!subscriptionValid(row)) tags.push('订阅异常')
  if (row.payment_config_audit === 'pending') tags.push('收款待审')
  if (paymentMissingQr(row)) tags.push('收款缺码')
  return tags
}
const riskLevel = (row) => {
  if (row.status === 'suspended' || refundRate(row) >= 0.35 || cancelRate(row) >= 0.5 || Number(row.failed_order_count || 0) >= 3 || paymentMissingQr(row)) {
    return { label: '高风险', type: 'danger', score: 3 }
  }
  if (refundRate(row) >= 0.2 || cancelRate(row) >= 0.3 || Number(row.open_follow_up_count || 0) > 0 || Number(row.received_order_count || 0) > 0 || row.payment_config_audit === 'pending') {
    return { label: '需关注', type: 'warning', score: 2 }
  }
  if (!subscriptionValid(row) || Number(row.pending_settlement_count || row.unsettled_order_count || 0) > 0) {
    return { label: '观察', type: 'info', score: 1 }
  }
  return { label: '正常', type: 'success', score: 0 }
}
const maskPhone = (value) => {
  const phone = String(value || '').trim()
  if (!phone) return '-'
  if (phone.includes('*')) return phone
  return phone.length >= 7 ? `${phone.slice(0, 3)}****${phone.slice(-4)}` : '***'
}
const formatMoney = (value) => `¥${(Number(value || 0) / 100).toFixed(2)}`
const percent = (value) => `${Math.round(Number(value || 0) * 100)}%`
const formatTime = (value) => value ? String(value).replace('T', ' ').slice(0, 19) : '-'
const paymentMissingQr = (row) => row.payment_config_mode === 'direct' && !row.has_alipay_qr_code && !row.has_wechat_qr_code
const paymentAuditLabel = (row) => {
  if (!row.payment_config_audit) return '未配置'
  if (row.payment_config_audit === 'approved' && row.payment_config_status === 'enabled') return '已启用'
  return ({ pending: '待审核', approved: '审核通过', rejected: '已驳回' }[row.payment_config_audit] || row.payment_config_audit)
}
const paymentAuditType = (row) => {
  if (paymentMissingQr(row) || row.payment_config_audit === 'rejected') return 'danger'
  if (row.payment_config_audit === 'pending') return 'warning'
  if (row.payment_config_audit === 'approved' && row.payment_config_status === 'enabled') return 'success'
  return 'info'
}
const paymentQrSummary = (row) => {
  if (!row.payment_config_audit) return '商家未提交收款资料'
  const codes = []
  if (row.has_alipay_qr_code) codes.push('支付宝')
  if (row.has_wechat_qr_code) codes.push('微信')
  if (!codes.length) return '未上传收款码'
  return `${codes.join('/')}收款码`
}

onMounted(async () => {
  if (route.query.risk) {
    riskFilter.value = String(route.query.risk)
  }
  await load()
})
</script>

<style scoped>
.merchant-page{display:grid;gap:16px;min-width:0}
.admin-merchants-summary-strip{border-radius:12px;box-shadow:none}
.admin-merchants-summary-strip .summary-strip__item{flex-basis:150px;padding:16px}
.admin-merchants-summary-strip .summary-strip__value{font-size:24px;overflow-wrap:anywhere}
.admin-merchants-summary-strip .summary-strip__item--hero .summary-strip__value{font-size:30px;color:#2563eb}
.merchant-page :deep(.ds-data-panel){border-radius:12px;box-shadow:none;min-width:0}
.merchant-page :deep(.filter-collapse.el-collapse){border-radius:12px;box-shadow:none}
.table-scroll{max-width:100%;overflow-x:auto}
.table-scroll :deep(.el-table){min-width:1180px}
.pager{max-width:100%;overflow-x:auto;padding-top:16px}
@media(max-width:860px){.admin-merchants-summary-strip .summary-strip__item{flex-basis:42%}.admin-merchants-summary-strip .summary-strip__item--hero{flex-basis:100%}}

/* 筛选折叠在 DataPanel 内，与下方表格留间距。 */
.filter-collapse {
  margin-bottom: 16px;
}

.filter-actions,
.action-row,
.name-cell {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
  align-items: center;
}

.ops-cell small,
.muted {
  color: #64748b;
}

.ops-cell small {
  line-height: 1.45;
}

.ops-cell {
  display: grid;
  gap: 4px;
}

.risk-tags {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  align-items: center;
}

.muted {
  font-size: 12px;
}

.form-tip {
  margin-left: 12px;
  color: #64748b;
  font-size: 12px;
}
</style>
