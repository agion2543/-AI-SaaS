<template>
  <div class="audit-page">
    <PageHeader
      title="风险追踪与操作审计"
      description="把关键操作翻译成可处理的风险事项：订阅收款、商家冻结、收款审核、退款与结算都能快速追溯。敏感字段脱敏展示。"
    >
      <template #actions>
        <el-button type="primary" @click="loadLogs">刷新日志</el-button>
      </template>
    </PageHeader>

    <section class="summary-strip" aria-label="审计日志汇总">
      <div
        v-for="(item, index) in summaryCards"
        :key="item.label"
        class="summary-strip__item"
        :class="{ 'summary-strip__item--hero': index === 0 }"
      >
        <div class="summary-strip__label">{{ item.label }}</div>
        <strong class="summary-strip__value">{{ item.value }}</strong>
        <p class="summary-strip__hint">{{ item.hint }}</p>
      </div>
    </section>

    <section class="page-card filters">
      <el-input v-model="filters.keyword" clearable placeholder="搜索操作人 / 对象 / 动作" />
      <el-select v-model="filters.action" clearable placeholder="操作类型">
        <el-option label="收款审核" value="merchant_payment_config_review" />
        <el-option label="平台系统配置更新" value="platform_system_config_update" />
        <el-option label="AI 策略配置更新" value="ai_config_policy_update" />
        <el-option label="商家状态调整" value="merchant_status_update" />
        <el-option label="确认订阅收款" value="merchant_subscription_payment_confirm" />
        <el-option label="开通商家订阅" value="merchant_subscription_open" />
        <el-option label="停止商家订阅" value="merchant_subscription_stop" />
        <el-option label="平台退款" value="admin_order_refund" />
        <el-option label="商家退款" value="merchant_order_refund" />
        <el-option label="用户状态调整" value="user_status_update" />
        <el-option label="用户手机号变更" value="user_phone_update" />
        <el-option label="会员权益调整" value="user_member_adjust" />
      </el-select>
      <el-select v-model="filters.target_type" clearable placeholder="对象类型">
        <el-option label="商家" value="merchant" />
        <el-option label="平台系统配置" value="platform_system_config" />
        <el-option label="收款配置" value="merchant_payment_config" />
        <el-option label="订单" value="order" />
        <el-option label="用户" value="user" />
      </el-select>
      <el-select v-model="filters.risk" clearable placeholder="风险等级">
        <el-option label="高风险" value="danger" />
        <el-option label="中风险" value="warning" />
        <el-option label="低风险" value="info" />
      </el-select>
      <el-select v-model="filters.review_status" clearable placeholder="复核状态">
        <el-option label="未复核" value="pending" />
        <el-option label="已复核" value="reviewed" />
      </el-select>
      <el-button type="primary" @click="search">查询</el-button>
      <el-button @click="reset">重置</el-button>
    </section>

    <section class="ops-board">
      <article v-for="item in operationCards" :key="item.title" :class="item.tone">
        <span>{{ item.label }}</span>
        <strong>{{ item.title }}</strong>
        <p>{{ item.text }}</p>
        <el-button size="small" plain @click="item.action">{{ item.button }}</el-button>
      </article>
    </section>

    <section class="page-card table-card">
      <div class="table-scroll">
      <el-table :data="displayLogs" v-loading="loading" stripe>
        <el-table-column label="时间" min-width="170">
          <template #default="{ row }">{{ formatTime(row.created_at) }}</template>
        </el-table-column>
        <el-table-column label="操作人 / ID" min-width="150">
          <template #default="{ row }">{{ actorLabel(row.actor_type) }} #{{ row.actor_id || '-' }}</template>
        </el-table-column>
        <el-table-column label="风险" width="110">
          <template #default="{ row }">
            <el-tag :type="riskMeta(row).type">{{ riskMeta(row).label }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" min-width="150">
          <template #default="{ row }">
            <el-tag effect="plain">{{ actionLabel(row.action) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="对象" min-width="180">
          <template #default="{ row }">
            <div class="target-name">{{ targetDisplay(row) }}</div>
            <div class="muted">{{ targetLabel(row.target_type) }}<template v-if="row.target_id"> #{{ row.target_id }}</template></div>
          </template>
        </el-table-column>
        <el-table-column label="商家ID" width="90">
          <template #default="{ row }">{{ row.merchant_id || '-' }}</template>
        </el-table-column>
        <el-table-column label="详情" min-width="240">
          <template #default="{ row }">
            <div class="detail-summary">{{ detailSummary(row) }}</div>
          </template>
        </el-table-column>
        <el-table-column label="复核" width="100">
          <template #default="{ row }">
            <el-tag :type="isReviewed(row) ? 'success' : 'info'">{{ isReviewed(row) ? '已复核' : '未复核' }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="处理" width="130" fixed="right">
          <template #default="{ row }">
            <el-button size="small" type="primary" plain @click="openDetail(row)">查看追溯</el-button>
          </template>
        </el-table-column>
      </el-table>
      </div>

      <div class="pager">
        <el-pagination
          background
          layout="total, prev, pager, next"
          :total="total"
          :page-size="pagination.page_size"
          v-model:current-page="pagination.page"
          @current-change="loadLogs"
        />
      </div>
    </section>

    <el-drawer v-model="detailVisible" title="审计追溯详情" size="min(520px,100vw)">
      <div v-if="activeLog" class="audit-drawer">
        <el-tag :type="riskMeta(activeLog).type">{{ riskMeta(activeLog).label }}</el-tag>
        <h3>{{ actionLabel(activeLog.action) }}</h3>
        <p>{{ detailSummary(activeLog) }}</p>
        <div class="drawer-grid">
          <div><span>操作人 / ID</span><strong>{{ actorLabel(activeLog.actor_type) }} #{{ activeLog.actor_id || '-' }}</strong></div>
          <div><span>关联对象</span><strong>{{ targetDisplay(activeLog) }}</strong></div>
          <div><span>商家ID</span><strong>{{ activeLog.merchant_id || '-' }}</strong></div>
          <div><span>时间</span><strong>{{ formatTime(activeLog.created_at) }}</strong></div>
          <div><span>复核状态</span><strong>{{ reviewStatusText(activeLog) }}</strong></div>
        </div>
        <div class="detail-fields">
          <div v-for="field in detailFields(activeLog)" :key="field.label">
            <span>{{ field.label }}</span>
            <strong>{{ field.value }}</strong>
          </div>
        </div>
        <el-collapse class="raw-detail">
          <el-collapse-item title="技术原始信息" name="raw">
            <pre>{{ stringifyDetail(activeLog.detail) }}</pre>
          </el-collapse-item>
        </el-collapse>
        <div class="action-advice">
          <span>处理建议</span>
          <strong>{{ actionAdvice(activeLog) }}</strong>
        </div>
        <div class="drawer-actions">
          <el-button type="primary" @click="goRelated(activeLog)">查看相关业务</el-button>
          <el-button type="success" plain @click="markReviewed(activeLog)">标记已复核</el-button>
          <el-button plain @click="detailVisible = false">关闭</el-button>
        </div>
      </div>
    </el-drawer>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { fetchAuditLogs, reviewAuditLog } from '../../api/modules'
import PageHeader from '../../components/design/PageHeader.vue'

const route = useRoute()
const router = useRouter()
const loading = ref(false)
const logs = ref([])
const total = ref(0)
const detailVisible = ref(false)
const activeLog = ref(null)

const filters = reactive({
  keyword: '',
  action: '',
  target_type: '',
  risk: '',
  review_status: ''
})

const pagination = reactive({
  page: 1,
  page_size: 20
})

const actionText = {
  admin_role_create: '创建管理员角色',
  admin_role_update: '调整管理员角色与权限',
  admin_account_create: '创建普通管理员账号',
  admin_account_update: '调整普通管理员账号',
  platform_system_config_update: '平台系统配置更新',
  ai_config_policy_update: 'AI 策略配置更新',
  merchant_payment_config_review: '收款审核',
  merchant_status_update: '商家状态调整',
  merchant_subscription_open: '开通商家订阅',
  merchant_subscription_payment_confirm: '确认订阅收款',
  merchant_subscription_stop: '停止商家订阅',
  merchant_follow_up_create: '生成商家跟进',
  merchant_settlement_create: '生成商家结算',
  admin_order_refund: '平台退款',
  merchant_order_refund: '商家退款',
  merchant_order_detail_view: '查看订单详情',
  merchant_customer_lead_list_view: '查看客户线索',
  user_status_update: '用户状态调整',
  user_phone_update: '用户手机号变更',
  user_member_adjust: '会员权益调整'
}

const targetText = {
  admin_role: '管理员角色',
  admin_account: '管理员账号',
  platform_system_config: '平台系统配置',
  merchant: '商家',
  merchant_payment_config: '收款配置',
  merchant_follow_up: '商家跟进',
  merchant_settlement: '商家结算',
  customer_lead_collection: '客户线索列表',
  order: '订单',
  user: '用户'
}

const actorText = {
  super_admin: '平台管理员',
  admin: '管理员',
  merchant_admin: '商家'
}

const summaryCards = computed(() => [
  { label: '当前日志', value: displayLogs.value.length, hint: '当前页筛选结果数量' },
  { label: '高风险', value: displayLogs.value.filter((item) => riskMeta(item).type === 'danger').length, hint: '退款、冻结或状态调整类操作' },
  { label: '订阅收款', value: displayLogs.value.filter((item) => item.action === 'merchant_subscription_payment_confirm').length, hint: '平台确认商家订阅款' },
  { label: '商家变更', value: displayLogs.value.filter((item) => String(item.target_type || '').includes('merchant')).length, hint: '商家状态、收款和订阅调整' }
])
const displayLogs = computed(() => logs.value.filter((item) => !filters.risk || riskMeta(item).type === filters.risk))
const operationCards = computed(() => [
  {
    label: '订阅收款',
    title: '订阅收款确认',
    text: '订阅付款确认、开通和续期记录需要和订阅营收页互相校验。',
    button: '去订阅营收',
    tone: 'primary',
    action: () => router.push('/admin/subscriptions?status=pending')
  },
  {
    label: '退款售后',
    title: '退款与售后复盘',
    text: '退款动作需要核对真实支付渠道、订单状态和商家后续跟进。',
    button: '看退款订单',
    tone: 'warning',
    action: () => router.push('/admin/orders?exception=refund')
  },
  {
    label: '商家运营',
    title: '商家状态与收款审核',
    text: '冻结、解冻、收款配置审核会影响商家是否能正常经营。',
    button: '看商家运营',
    tone: 'normal',
    action: () => router.push('/admin/merchants')
  }
])

const loadLogs = async () => {
  loading.value = true
  try {
    const res = await fetchAuditLogs({
      keyword: filters.keyword,
      action: filters.action,
      target_type: filters.target_type,
      review_status: filters.review_status,
      page: pagination.page,
      page_size: pagination.page_size
    })
    logs.value = res.data.list || []
    total.value = res.data.total || 0
  } catch (error) {
    ElMessage.error(error?.response?.data?.message || '审计日志加载失败')
  } finally {
    loading.value = false
  }
}

const search = () => {
  pagination.page = 1
  loadLogs()
}

const reset = () => {
  filters.keyword = ''
  filters.action = ''
  filters.target_type = ''
  filters.risk = ''
  filters.review_status = ''
  pagination.page = 1
  loadLogs()
}

const formatTime = (value) => value ? new Date(value).toLocaleString('zh-CN', { hour12: false }) : '-'
const actionLabel = (value) => actionText[value] || (value ? '其他操作' : '-')
const targetLabel = (value) => targetText[value] || (value ? '其他对象' : '-')
const configurationKeyText = (keys) => {
  const labels = {
    site_name: '站点名称',
    payment_gateway: '支付网关配置',
    platform_alipay_qr_code: '支付宝收款码',
    platform_wechat_qr_code: '微信收款码',
    platform_subscription_note: '订阅说明',
    filing_info: '备案信息',
    notice: '平台公告',
    ai_policy_provider: 'AI 供应商',
    ai_policy_base_url: 'AI 服务地址',
    ai_policy_model: 'AI 模型',
    ai_policy_enabled: 'AI 启用状态',
    ai_policy_daily_quota_per_merchant: '商家日额度',
    ai_policy_daily_cost_limit_cents: '每日成本上限',
    ai_policy_failure_rate_alert_percent: '失败率告警阈值',
    ai_policy_timeout_seconds: '超时时间',
    ai_policy_remark: '策略备注'
  }
  if (!Array.isArray(keys) || !keys.length) return '未提供键名'
  return keys.map((key) => labels[key] || '其他配置项').join('、')
}
const targetDisplay = (row) => {
  if (row.target_type === 'platform_system_config') return '平台系统配置'
  if (row.target_type === 'merchant_follow_up') return `跟进记录 #${row.target_id || '-'}`
  if (row.target_type === 'merchant_settlement') return `结算单 #${row.target_id || '-'}`
  if (row.target_type === 'customer_lead_collection') return `商家客户线索 #${row.target_id || '-'}`
  if (row.target_type === 'order') return row.target_name || `订单 #${row.target_id || '-'}`
  if (row.target_type === 'merchant') return row.target_name || `商家 #${row.target_id || '-'}`
  if (row.target_name && !String(row.target_name).includes('_')) return row.target_name
  return `${targetLabel(row.target_type)} #${row.target_id || '-'}`
}
const actorLabel = (value) => actorText[value] || (value ? '其他操作者' : '-')
const riskMeta = (row) => {
  if (['admin_order_refund', 'merchant_order_refund', 'merchant_status_update'].includes(row.action)) return { label: '高', type: 'danger' }
  if (['admin_role_update', 'admin_account_update', 'platform_system_config_update', 'ai_config_policy_update', 'merchant_subscription_payment_confirm', 'merchant_payment_config_review', 'merchant_subscription_stop', 'user_phone_update'].includes(row.action)) return { label: '中', type: 'warning' }
  return { label: '低', type: 'info' }
}

const parseDetail = (value) => {
  if (!value) return {}
  if (typeof value === 'object') return value
  try {
    return JSON.parse(value)
  } catch {
    return { content: value }
  }
}

const detailSummary = (row) => {
  const detail = parseDetail(row.detail)
  if (['platform_system_config_update', 'ai_config_policy_update'].includes(row.action)) return `已更新 ${detail.updated_count || 0} 项配置：${configurationKeyText(detail.updated_keys)}。仅记录键名，不保存配置值。`
  if (detail.before !== undefined || detail.after !== undefined) return '已记录变更前后配置，可在下方逐项复核。'
  if (detail.purpose) return `用途：${detail.purpose}`
  if (row.action === 'merchant_subscription_payment_confirm') return `已确认订阅收款 ${formatFen(detail.amount)}，${detailMerchantName(detail) ? `${detailMerchantName(detail)} ` : ''}开通至 ${formatTime(detail.expire_at)}。`
  if (row.action === 'merchant_follow_up_create') return detail.content || '已生成商家跟进记录。'
  if (row.action === 'merchant_payment_config_review') return `收款配置审核结果：${auditStatusLabel(detail.audit_status)}，启用状态：${statusText(detail.status)}。`
  if (row.action === 'merchant_status_update') return `商家状态调整为：${statusText(detail.status)}。`
  if (row.action === 'merchant_settlement_create') return `生成结算单，订单 ${detail.order_count || 0} 笔，净额 ${formatFen(detail.net_amount)}。`
  if (row.action?.includes('refund')) return `退款相关操作，金额 ${formatFen(detail.amount)}，原因：${detail.reason || detail.content || '-'}。`
  return detail.content || detail.remark || stringifyDetail(row.detail).slice(0, 120)
}

const detailFields = (row) => {
  const detail = parseDetail(row?.detail)
  const fields = []
  if (detail.purpose) fields.push({ label: '用途', value: detail.purpose })
  if (['platform_system_config_update', 'ai_config_policy_update'].includes(row?.action)) {
    fields.push({ label: '更新项数量', value: String(detail.updated_count || 0) })
    fields.push({ label: '配置键名', value: configurationKeyText(detail.updated_keys) })
    fields.push({ label: '敏感值处理', value: '未写入审计日志' })
  }
  if (detail.before !== undefined) fields.push({ label: '变更前', value: adminAccessSnapshotText(detail.before) })
  if (detail.after !== undefined) fields.push({ label: '变更后', value: adminAccessSnapshotText(detail.after) })
  if (detail.order_no) fields.push({ label: '关联订单', value: detail.order_no })
  if (detailMerchantName(detail)) fields.push({ label: '关联商家', value: detailMerchantName(detail) })
  if (detailPlanName(detail)) fields.push({ label: '订阅套餐', value: detailPlanName(detail) })
  if (detail.amount !== undefined) fields.push({ label: '金额', value: formatFen(detail.amount) })
  if (detail.expire_at) fields.push({ label: '订阅到期', value: formatTime(detail.expire_at) })
  if (detail.payment_mode) fields.push({ label: '收款方式', value: paymentModeLabel(detail.payment_mode) })
  if (detail.result) fields.push({ label: '处理结果', value: resultLabel(detail.result) })
  if (detail.audit_status) fields.push({ label: '审核结果', value: auditStatusLabel(detail.audit_status) })
  if (detail.status) fields.push({ label: '状态', value: statusText(detail.status) })
  if (detail.reason) fields.push({ label: '原因', value: detail.reason })
  if (detail.remark) fields.push({ label: '备注', value: detail.remark })
  if (detail.content) fields.push({ label: '内容', value: detail.content })
  if (detail.source) fields.push({ label: '来源', value: sourceLabel(detail.source) })
  if (fields.length) return fields
  return [{ label: '记录说明', value: detailSummary(row) || '暂无可读详情' }]
}

const adminAccessSnapshotText = (snapshot) => {
  if (snapshot == null) return '无（新建记录）'
  const fields = []
  if (snapshot.name) fields.push(`角色名称：${snapshot.name}`)
  if (snapshot.code) fields.push(`角色代码：${snapshot.code}`)
  if (Array.isArray(snapshot.permissions)) fields.push(`权限：${snapshot.permissions.join('、') || '无'}`)
  if (snapshot.status) fields.push(`状态：${statusText(snapshot.status)}`)
  if (snapshot.role_id) fields.push(`角色 ID：${snapshot.role_id}`)
  if (snapshot.role_code) fields.push(`角色代码：${snapshot.role_code}`)
  return fields.join('；') || '无可展示字段'
}

const actionAdvice = (row) => {
  if (['platform_system_config_update', 'ai_config_policy_update'].includes(row.action)) return '核对配置键名与操作人；审计日志不会显示支付密钥、收款码、地址或其他配置值。'
  if (row.action === 'merchant_subscription_payment_confirm') return '到订阅营收页核对该商家订阅订单是否已入账，并确认到期时间是否正确。'
  if (row.action === 'merchant_payment_config_review') return '进入商家详情核对收款配置、审核备注和启用状态，避免影响顾客付款。'
  if (row.action === 'merchant_status_update') return '进入商家运营页查看冻结或解冻原因，并检查是否需要补充跟进记录。'
  if (row.action?.includes('refund')) return '进入订单财务核对退款记录、真实渠道退款和商家结算抵扣。'
  if (row.action === 'merchant_settlement_create') return '进入订单财务或商家详情核对结算订单范围和净额。'
  return '保留审计记录，用于后续复盘、排查和责任追踪。'
}

const goRelated = (row) => {
  if (row.action === 'merchant_subscription_payment_confirm' || row.action?.includes('subscription')) {
    router.push({ path: '/admin/subscriptions', query: { keyword: row.target_name || row.target_id || '' } })
    return
  }
  if (row.action?.includes('refund') || row.target_type === 'order') {
    router.push({ path: '/admin/orders', query: { keyword: row.target_name || row.target_id || '' } })
    return
  }
  if (row.merchant_id || row.target_type === 'merchant') {
    router.push(row.merchant_id || row.target_id ? `/admin/merchants/${row.merchant_id || row.target_id}` : '/admin/merchants')
    return
  }
  router.push('/admin/dashboard')
}

const openDetail = (row) => {
  activeLog.value = row
  detailVisible.value = true
}

const isReviewed = (row) => row?.review_status === 'reviewed' || !!row?.reviewed_at
const reviewStatusText = (row) => isReviewed(row) ? `已复核 ${formatTime(row.reviewed_at)}` : '未复核'
const markReviewed = async (row) => {
  if (!row?.id || isReviewed(row)) {
    detailVisible.value = false
    return
  }
  const res = await reviewAuditLog(row.id, {})
  const updated = res.data?.log
  if (updated) {
    const index = logs.value.findIndex((item) => item.id === row.id)
    if (index >= 0) logs.value[index] = updated
    activeLog.value = updated
  }
  ElMessage.success('已标记为复核')
}

const formatFen = (value) => {
  if (value === undefined || value === null || value === '') return '-'
  return `¥${(Number(value || 0) / 100).toFixed(2)}`
}

const detailMerchantName = (detail) => detail?.merchant?.name || detail?.merchant_name || ''
const detailPlanName = (detail) => detail?.plan?.name || detail?.merchant_plan?.name || detail?.plan_name || ''
const statusText = (value) => ({
  active: '正常',
  inactive: '未启用',
  disabled: '已停用',
  frozen: '已冻结',
  enabled: '已启用',
  pending: '待处理',
  paid: '已支付',
  approved: '已通过',
  rejected: '已驳回'
}[value] || (value ? '其他状态' : '-'))
const auditStatusLabel = (value) => ({
  pending: '待审核',
  approved: '审核通过',
  rejected: '审核驳回'
}[value] || (value ? '其他状态' : '-'))
const paymentModeLabel = (value) => ({
  platform_qr: '平台收款码',
  merchant_qr: '商家收款码',
  merchant_direct_mvp: '商家收款码模式',
  admin_manual_confirm: '平台人工确认'
}[value] || (value ? '其他方式' : '-'))
const sourceLabel = (value) => ({
  admin_manual_confirm: '平台人工确认',
  order_exception: '订单异常巡检',
  merchant_ops: '商家运营'
}[value] || (value ? '其他来源' : '-'))
const resultLabel = (value) => ({
  subscription_opened: '订阅已开通或续期',
  payment_config_approved: '收款配置已启用',
  reviewed: '已复核'
}[value] || (value ? '其他结果' : '-'))

const maskSensitive = (value) => {
  if (Array.isArray(value)) return value.map(maskSensitive)
  if (value && typeof value === 'object') {
    return Object.fromEntries(Object.entries(value).map(([key, item]) => [
      key,
      /phone|password|token|secret|qr_code|api_key/i.test(key) && item ? '已脱敏' : maskSensitive(item)
    ]))
  }
  return value
}

const stringifyDetail = (value) => {
  if (!value) return '-'
  if (typeof value === 'object') return JSON.stringify(maskSensitive(value), null, 2)
  try {
    return JSON.stringify(maskSensitive(JSON.parse(value)), null, 2)
  } catch {
    return value
  }
}

onMounted(() => {
  filters.keyword = route.query.keyword || ''
  filters.action = route.query.action || ''
  filters.target_type = route.query.target_type || ''
  filters.risk = route.query.risk || ''
  filters.review_status = route.query.review_status || ''
  loadLogs()
})
</script>

<style scoped>
.audit-page {
  display: grid;
  gap: 16px;
}

.audit-page .page-card,
.audit-page .summary-strip {
  border-radius: 12px;
  box-shadow: none;
}

p,
.muted {
  color: #64748b;
}

.filters {
  display: grid;
  grid-template-columns: minmax(220px, 1fr) 180px 180px 150px 150px auto auto;
  gap: 10px;
  align-items: center;
  padding: 16px;
}

.ops-board {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 16px;
}

.ops-board article {
  display: grid;
  gap: 8px;
  padding: 16px;
  border: 1px solid var(--border);
  border-radius: 12px;
  background: #ffffff;
  box-shadow: none;
  align-content: start;
}

.ops-board article.primary {
  border-color: #bfdbfe;
  background: #eff6ff;
}

.ops-board article.warning {
  border-color: #fed7aa;
  background: #fff7ed;
}

.ops-board span,
.ops-board strong,
.ops-board p {
  display: block;
}

.ops-board span {
  color: #64748b;
  font-size: 12px;
  font-weight: 800;
}

.ops-board strong {
  color: #0f172a;
  font-size: 17px;
}

.ops-board p {
  margin: 0;
  color: #64748b;
  line-height: 1.5;
}

.table-card {
  min-width: 0;
  padding: 16px;
}

.table-scroll {
  max-width: 100%;
  overflow-x: auto;
}

.table-scroll .el-table {
  min-width: 1080px;
}

.target-name {
  font-weight: 800;
  overflow-wrap: anywhere;
}

.detail-summary {
  color: #334155;
  line-height: 1.6;
  overflow-wrap: anywhere;
}

.audit-drawer h3 {
  margin: 12px 0 8px;
}

.audit-drawer p {
  line-height: 1.7;
}

.drawer-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
  margin: 16px 0;
}

.drawer-grid div {
  padding: 12px;
  border: 1px solid #e2e8f0;
  border-radius: 12px;
  background: #f8fafc;
}

.drawer-grid span,
.drawer-grid strong {
  display: block;
  overflow-wrap: anywhere;
}

.drawer-grid span {
  color: #64748b;
  font-size: 12px;
}

.detail-fields {
  display: grid;
  gap: 10px;
  margin-bottom: 16px;
}

.detail-fields div {
  padding: 12px;
  border: 1px solid #e2e8f0;
  border-radius: 12px;
  background: #ffffff;
}

.detail-fields span,
.detail-fields strong {
  display: block;
}

.detail-fields span {
  color: #64748b;
  font-size: 12px;
}

.detail-fields strong {
  margin-top: 6px;
  color: #0f2747;
  line-height: 1.6;
  white-space: pre-wrap;
  word-break: break-word;
}

.action-advice {
  padding: 14px;
  border: 1px solid #bfdbfe;
  border-radius: 12px;
  background: #eff6ff;
}

.raw-detail {
  margin-bottom: 16px;
}

.raw-detail pre {
  max-height: 220px;
  margin: 0;
  overflow: auto;
  color: #334155;
  white-space: pre-wrap;
  word-break: break-word;
}

.action-advice span,
.action-advice strong {
  display: block;
}

.action-advice span {
  color: #2563eb;
  font-size: 12px;
  font-weight: 900;
}

.action-advice strong {
  margin-top: 8px;
  color: #0f2747;
  line-height: 1.6;
}

.drawer-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  margin-top: 16px;
}

.pager {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  margin-top: 16px;
}

@media (max-width: 900px) {
  .filters,
  .ops-board,
  .drawer-grid {
    grid-template-columns: 1fr;
  }
}
</style>
