<template>
  <div class="merchant-dashboard">
    <PageHeader :description="`${merchantName} · ${today} · ${isBasicFree ? '基础免费版，近30天基础数据持续积累' : canWrite ? '今日实时订单、系统记录与待办（整月复盘在经营分析）' : '订阅到期，仅查看已开放历史数据'}`">
      <template #actions>
        <el-button plain @click="router.push('/merchant/orders')">{{ canWrite ? '处理订单' : '查看订单' }}</el-button>
        <el-button plain @click="router.push(isBasicFree ? '/merchant/subscription' : '/merchant/finance')">{{ isBasicFree ? '财务对账 · 增长版' : '财务对账' }}</el-button>
        <el-button type="primary" :loading="loading" @click="load">刷新</el-button>
      </template>
    </PageHeader>

    <el-skeleton :loading="firstLoading" animated>
      <section class="overview-strip" aria-label="今日经营汇总">
        <div class="overview-main">
          <span>今日系统记录净额</span>
          <strong>{{ formatMoney(todayNetIncome) }}</strong>
          <small>系统确认交易 L1 − 系统记录退款 R1，可为负；渠道验证未接入</small>
        </div>
        <div class="overview-metrics">
          <div><span>今日订单</span><strong>{{ todayOrders.length }}</strong><small>顾客扫码点单</small></div>
          <div><span>今日应收</span><strong>{{ formatMoney(todayReceivableAmount) }}</strong><small>账面金额，不等于已到账</small></div>
          <div><span>待确认收款</span><strong>{{ formatMoney(todayUnconfirmedAmount) }}</strong><small>顾客已标记付款，需核对到账</small></div>
        </div>
      </section>
    </el-skeleton>

    <section v-if="isBasicFree" class="basic-diagnostic" aria-label="基础免费版经营诊断">
      <div class="basic-diagnostic-head">
        <div>
          <span>基础版</span>
          <strong>基础经营诊断</strong>
          <p v-if="basicDiagnostics">以下均为系统记录的真实聚合数据；顾客仅显示累计人数，不展示名单。升级增长版后可查看顾客名单、沉睡分层与经营分析。</p>
          <p v-else>诊断数据暂时无法读取，未用估算数字代替；基础订单处理不受影响。</p>
        </div>
        <el-button type="primary" @click="openGrowthHook">升级增长版</el-button>
      </div>
      <div v-if="growthHook" class="growth-hook" data-testid="growth-hook">
        <button type="button" class="growth-hook-main" @click="openGrowthHook"><strong>{{ growthHook.title }}</strong><span>{{ growthHook.text }}</span></button>
        <button type="button" aria-label="关闭升级提示" @click="closeGrowthHook">×</button>
      </div>
      <div v-if="basicDiagnostics" class="basic-diagnostic-grid">
        <div><span>待核对收款</span><strong>{{ basicDiagnostics.pending_payment_confirmation_count }} 单</strong><small>顾客已标记付款，需核对到账</small></div>
        <div><span>近30天有效订单</span><strong>{{ basicDiagnostics.recent_30d_order_count }} 单</strong><small>{{ basicDiagnostics.range?.start }} 至 {{ basicDiagnostics.range?.end }}</small></div>
        <div><span>近30天销售额</span><strong>{{ formatMoney(basicDiagnostics.recent_30d_sales_amount) }}</strong><small>已确认收款且金额大于 0，未扣退款</small></div>
        <div><span>沉睡顾客</span><strong>{{ basicDiagnostics.dormant_customer_count || 0 }} 人</strong><small>31天未复购，仅显示人数</small></div>
        <div><span>已积累顾客</span><strong>{{ basicDiagnostics.accumulated_customer_count }} 人</strong><small>按本店订单手机号去重，不展示名单</small></div>
      </div>
    </section>

    <section v-if="priorityNotice.visible" class="priority-notice" :class="priorityNotice.tone">
      <div>
        <span>{{ priorityNotice.label }}</span>
        <strong>{{ priorityNotice.title }}</strong>
        <p>{{ priorityNotice.text }}</p>
      </div>
      <el-button type="primary" @click="priorityNotice.go">{{ priorityNotice.button }}</el-button>
    </section>

    <section class="today-board" aria-label="今日走势与订单状态">
      <div class="today-board__head">
        <div><span>今日实时</span><strong>走势、时段与订单状态</strong><p>只看今天与近 7 日；整月复盘在经营分析。</p></div>
        <div class="dashboard-refresh-actions">
          <span class="sync-text">{{ autoRefreshText }}</span>
          <el-switch v-model="autoRefreshEnabled" active-text="自动同步" inactive-text="暂停" @change="toggleAutoRefresh" />
        </div>
      </div>
      <div class="today-board__grid">
        <div class="chart-block">
          <div class="chart-title"><strong>近 7 日系统确认交易 L1</strong><small>{{ weekAnalytics ? '按 paid_at 归集' : '增长版显示' }}</small></div>
          <div v-if="weekBars.length" class="week-bars" role="img" aria-label="近七日系统确认交易柱状图">
            <div v-for="d in weekBars" :key="d.date" class="week-bar" :title="`${d.date} ${formatMoney(d.trade_cents)} · ${d.order_count} 单`">
              <span class="week-bar__value">{{ d.trade_cents ? formatMoney(d.trade_cents) : '0' }}</span>
              <i :style="{ height: d.height + '%' }" :class="{ today: d.date === today }"></i>
              <span>{{ d.label }}</span>
            </div>
          </div>
          <p v-else class="chart-empty">近 7 日全量走势为增长版经营分析内容；下方今日时段与状态仍按最新订单实时显示。</p>
        </div>
        <div class="chart-block">
          <div class="chart-title"><strong>今日下单时段</strong><small>今日 {{ todayOrders.length }} 单</small></div>
          <div class="hbar-list">
            <div v-for="b in hourBuckets" :key="b.label" class="hbar-row"><span>{{ b.label }}</span><div class="hbar-track"><i :style="{ width: b.width + '%' }"></i></div><strong>{{ b.count }} 单</strong></div>
          </div>
          <div class="chart-title chart-title--sub"><strong>今日订单状态</strong><small>点一行去处理</small></div>
          <div class="hbar-list">
            <button v-for="b in statusBuckets" :key="b.key" type="button" class="hbar-row hbar-row--btn" @click="b.go"><span>{{ b.label }}</span><div class="hbar-track"><i :class="b.tone" :style="{ width: b.width + '%' }"></i></div><strong>{{ b.count }} 单</strong></button>
          </div>
        </div>
        <div class="chart-block">
          <div class="chart-title"><strong>近 7 日商品排行</strong><small>{{ weekAnalytics ? '退款不回冲销量' : '增长版显示' }}</small></div>
          <div v-if="weekProducts.length" class="hbar-list">
            <div v-for="prod in weekProducts" :key="prod.name" class="hbar-row hbar-row--prod"><span :title="prod.name">{{ prod.name }}</span><div class="hbar-track"><i class="prod" :style="{ width: prod.width + '%' }"></i></div><strong>{{ prod.quantity }} 份</strong></div>
          </div>
          <p v-else class="chart-empty">{{ weekAnalytics ? '近 7 日暂无有效交易商品记录。' : '升级后按有效交易明细聚合展示。' }}</p>
          <div class="today-conclusion"><span>今日结论</span><strong>{{ todayBrief.title }}</strong><p>{{ todayBrief.content }}</p><el-button text type="primary" @click="todayBrief.go">{{ todayBrief.button }}</el-button></div>
        </div>
      </div>
    </section>

    <DataPanel
      eyebrow="日报"
      title="今日经营日报"
      description="当日小结：发生了什么、还卡在哪里、下一步做什么；整月复盘不在这里重复。"
    >
      <template #actions>
        <el-button v-if="canUseGrowth" text type="primary" @click="openDailyAI">去经营看板看每日总结</el-button>
        <el-button text type="primary" @click="copyDailyReport">复制日报</el-button>
        <el-button v-if="canUseGrowth" text type="primary" @click="exportDailyReport">导出 XLSX</el-button>
      </template>
      <div class="daily-readable">
        <div class="daily-narrative">
          <h3>{{ today }} 当日小结</h3>
          <p v-for="(line,i) in dailyNarrative" :key="i">{{ line }}</p>
          <p class="daily-note">证据口径：系统确认交易 L1 = 商家确认 L2 + 来源未核实 L0；渠道验证 L3 未接入，不显示为 0。系统记录退款 R1 与净额 L1−R1 不截断，不等于渠道到账或完整经营净收入。概览订单明细取最新 100 笔，超过时今日计数可能漏计；近 7 日图为后端全量聚合。</p>
        </div>
        <dl class="daily-ledger">
          <div v-for="item in dailyReportItems" :key="item.label"><dt>{{ item.label }}</dt><dd>{{ item.value }}</dd><small>{{ item.hint }}</small></div>
        </dl>
      </div>
    </DataPanel>

    <section class="main-grid single">
      <DataPanel
        eyebrow="动作"
        title="今日优先动作"
        description="根据订单、退款、顾客沉淀和收款配置自动整理。先处理这些，商家每天不用到处找重点。"
      >
        <div class="action-list">
          <ActionCard
            v-for="(item, index) in actionItems"
            :key="`${item.title}-${index}`"
            :label="item.label"
            :title="item.title"
            :description="item.content"
            :tone="item.tone"
          >
            <template #action>
              <el-button size="small" type="primary" plain @click="item.go">{{ item.button }}</el-button>
            </template>
          </ActionCard>
        </div>
      </DataPanel>
    </section>

    <el-collapse class="dashboard-more">
      <el-collapse-item title="更多经营详情：顾客资产、商品与最近订单 / 线索" name="more">
        <section v-if="!isBasicFree" class="main-grid single">
          <DataPanel
            eyebrow="顾客"
            title="顾客经营资产"
            description="扫码点单不是只收钱，更重要是沉淀手机号、复购行为和可触达的顾客标签。"
          >
        <div class="customer-grid">
          <div>
            <span>顾客档案</span>
            <strong>{{ customerSummary.total || 0 }}</strong>
          </div>
          <div>
            <span>高价值顾客</span>
            <strong>{{ customerSummary.high_value || 0 }}</strong>
          </div>
          <div>
            <span>复购顾客</span>
            <strong>{{ customerSummary.repeat || 0 }}</strong>
          </div>
          <div>
            <span>建议召回</span>
            <strong>{{ recallCustomerCount }}</strong>
          </div>
        </div>
        <div class="hint-box">{{ customerHint }}</div>
      </DataPanel>
    </section>

    <section class="main-grid">
      <DataPanel eyebrow="商品" title="热销商品" description="优先完善热销商品图片、上下架状态和套餐搭配，适合放在扫码页更靠前的位置。">
        <template #actions>
          <el-button text type="primary" @click="router.push('/merchant/stores')">{{ canWrite ? '管理商品' : '查看商品' }}</el-button>
        </template>
        <el-table :data="hotProducts" empty-text="暂无商品销量数据，产生销量后自动出现">
          <el-table-column prop="name" label="商品" min-width="150" />
          <el-table-column prop="quantity" label="销量" width="90" />
          <el-table-column label="销售额" width="120">
            <template #default="{ row }">{{ formatMoney(row.amount) }}</template>
          </el-table-column>
        </el-table>
      </DataPanel>

      <DataPanel eyebrow="商品" title="低动销商品" description="用于发现需要换图、改标题、降价或参与满减活动的商品。">
        <el-table :data="slowProducts" empty-text="暂无低动销商品，商品产生销量后自动判断">
          <el-table-column prop="name" label="商品" min-width="150" />
          <el-table-column prop="quantity" label="销量" width="90" />
          <el-table-column label="建议" min-width="200">
            <template #default="{ row }">{{ lowProductSuggestion(row) }}</template>
          </el-table-column>
        </el-table>
      </DataPanel>
    </section>

    <section class="main-grid">
      <DataPanel eyebrow="订单" title="最近订单" description="快速查看最新扫码点单状态。">
        <template #actions>
          <el-button text type="primary" @click="router.push('/merchant/orders')">查看全部</el-button>
        </template>
        <el-table :data="recentOrders" empty-text="暂无订单，顾客扫码下单后出现在这里">
          <el-table-column prop="order_no" label="订单号" min-width="180" show-overflow-tooltip />
          <el-table-column label="金额" width="110">
            <template #default="{ row }">{{ formatMoney(orderAmount(row)) }}</template>
          </el-table-column>
          <el-table-column label="状态" width="110">
            <template #default="{ row }">
              <el-tag :type="orderStatusType(row.status)">{{ orderStatusLabel(row.status) }}</el-tag>
            </template>
          </el-table-column>
        </el-table>
      </DataPanel>

      <DataPanel v-if="!isBasicFree" eyebrow="线索" title="最近线索" description="来自扫码、裂变海报和营销活动的潜在顾客。">
        <template #actions>
          <el-button v-if="canUseGrowth" text type="primary" @click="router.push('/merchant/ops-dashboard?tab=dormant')">去经营看板看沉睡顾客</el-button>
        </template>
        <el-table :data="recentLeads" empty-text="暂无线索，顾客扫码或参与裂变后出现在这里">
          <el-table-column label="称呼" min-width="100">
            <template #default="{ row }">{{ row.customer_name || '-' }}</template>
          </el-table-column>
          <el-table-column prop="customer_phone" label="手机号" min-width="130" />
          <el-table-column label="状态" width="100">
            <template #default="{ row }">
              <el-tag :type="leadStatusType(row.status)">{{ leadStatusLabel(row.status) }}</el-tag>
            </template>
          </el-table-column>
        </el-table>
      </DataPanel>
    </section>
      </el-collapse-item>
    </el-collapse>
  </div>
</template>

<script setup>
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import {
  fetchMerchantAIInsights,
  fetchMerchantBasicDiagnostics,
  recordMerchantAnalyticsEvent,
  fetchMerchantInfo,
  fetchMerchantLeads,
  fetchMerchantOrders,
  fetchMerchantPaymentConfig,
  fetchMerchantRefunds,
  fetchOpsAnalytics
} from '../../api/modules'
import ActionCard from '../../components/design/ActionCard.vue'
import DataPanel from '../../components/design/DataPanel.vue'
import PageHeader from '../../components/design/PageHeader.vue'
import { useMerchantAuthStore } from '../../stores/merchantAuth'
import { merchantCanWriteBusiness, merchantSubscriptionAccessState, merchantSubscriptionActions } from '../../utils/merchantSubscriptionState'
import { growthHookFromDiagnostics, hookDismissedRecently, dismissGrowthHook } from '../../utils/growthHook'
import { successfulRefundsOnDate } from '../../utils/merchantDashboardMoney'
import { exportRowsToXlsx } from '../../utils/xlsx'
import { buildMerchantDailyExportRows } from '../../utils/merchantExportRows'

const router = useRouter()
const authStore = useMerchantAuthStore()
const accessState = computed(() => merchantSubscriptionAccessState(authStore.merchant || {}))
const canWrite = computed(() => merchantCanWriteBusiness(authStore.merchant || {}))
const isBasicFree = computed(() => merchantSubscriptionActions(accessState.value).isBasicFree)
const canUseGrowth = computed(() => merchantSubscriptionActions(accessState.value).canUseGrowth)

const loading = ref(false)
const firstLoading = ref(true)
const insights = ref({})
const recentLeads = ref([])
const orders = ref([])
const refunds = ref([])
const paymentConfig = ref({})
const basicDiagnostics = ref(null)
const weekAnalytics = ref(null)
const hookDismissed = ref(false)
const growthHook = computed(() => { const hook = isBasicFree.value ? growthHookFromDiagnostics(basicDiagnostics.value) : null; return hook && !hookDismissed.value && !hookDismissedRecently(window.localStorage, hook.source) ? hook : null })
const openGrowthHook = () => { const hook = growthHook.value || growthHookFromDiagnostics(basicDiagnostics.value); if (hook) recordMerchantAnalyticsEvent('hook_click', hook.source); router.push({ path: '/merchant/subscription', query: { source: hook?.source || 'dashboard' } }) }
const closeGrowthHook = () => { if (!growthHook.value) return; dismissGrowthHook(window.localStorage, growthHook.value.source); recordMerchantAnalyticsEvent('hook_dismiss', growthHook.value.source); hookDismissed.value = true }
const merchantInfo = ref({})
const autoRefreshEnabled = ref(true)
const lastRefreshAt = ref('')
const previousActionCount = ref(null)
let refreshTimer = null
const refreshIntervalMs = 45000

const todayText = () => {
  const date = new Date()
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  return `${date.getFullYear()}-${month}-${day}`
}

const weekStartDate = () => { const d = new Date(); d.setDate(d.getDate() - 6); const m = String(d.getMonth()+1).padStart(2,'0'); const day = String(d.getDate()).padStart(2,'0'); return `${d.getFullYear()}-${m}-${day}` }
const merchantName = computed(() => (
  merchantInfo.value?.name ||
  authStore.merchant?.name ||
  authStore.profile?.display_name ||
  '商家'
))
const customerSummary = computed(() => insights.value.customer_summary || {})
const hotProducts = computed(() => (insights.value.hot_products || []).slice(0, 6))
const slowProducts = computed(() => (insights.value.slow_products || []).slice(0, 6))
const recallCustomerCount = computed(() => (
  Number(customerSummary.value.sleeping || 0) + Number(customerSummary.value.risk || 0)
))
const today = computed(todayText)
const todayOrders = computed(() => orders.value.filter((item) => String(item.created_at || '').slice(0, 10) === today.value))
const paidTodayOrders = computed(() => orders.value.filter((item) => (
  Boolean(item.paid_at) && Number(item.total_amount ?? item.amount ?? 0) > 0 && String(item.paid_at).slice(0, 10) === today.value
)))
const todayPendingPayOrders = computed(() => todayOrders.value.filter((item) => ['pending', 'failed'].includes(item.status)))
const todayUnconfirmedOrders = computed(() => todayOrders.value.filter((item) => item.status === 'payment_confirming'))
const todayRefunds = computed(() => successfulRefundsOnDate(refunds.value, today.value))
const todayReceivableAmount = computed(() => todayOrders.value.reduce((sum, item) => sum + orderAmount(item), 0))
const todayPendingPayAmount = computed(() => todayPendingPayOrders.value.reduce((sum, item) => sum + orderAmount(item), 0))
const todayUnconfirmedAmount = computed(() => todayUnconfirmedOrders.value.reduce((sum, item) => sum + orderAmount(item), 0))
const todayPaidAmount = computed(() => paidTodayOrders.value.reduce((sum, item) => sum + orderAmount(item), 0))
const todayRefundAmount = computed(() => todayRefunds.value.reduce((sum, item) => sum + Number(item.amount || 0), 0))
const todayNetIncome = computed(() => todayPaidAmount.value - todayRefundAmount.value)
const todayAvgOrderAmount = computed(() => (
  paidTodayOrders.value.length ? Math.round(todayPaidAmount.value / paidTodayOrders.value.length) : 0
))
const recentOrders = computed(() => orders.value.slice(0, 6))
const statusCount = computed(() => orders.value.reduce((acc, item) => {
  acc[item.status] = (acc[item.status] || 0) + 1
  return acc
}, { pending: 0, failed: 0, submitted: 0, payment_confirming: 0, preparing: 0, received: 0, accepted: 0, completed: 0, closed: 0 }))
const pendingPaymentCount = computed(() => Number(statusCount.value.pending || 0))
const failedPaymentCount = computed(() => Number(statusCount.value.failed || 0))
const paymentConfirmingCount = computed(() => Number(statusCount.value.payment_confirming || 0))
const paymentIssueCount = computed(() => pendingPaymentCount.value + failedPaymentCount.value)
const fulfillmentCount = computed(() => paymentConfirmingCount.value + Number(statusCount.value.received || 0) + Number(statusCount.value.accepted || 0))
const refundRiskCount = computed(() => orders.value.filter((item) => Number(item.refunded_amount || 0) > 0 || ['partial', 'full'].includes(item.refund_status)).length)
const autoRefreshText = computed(() => (
  autoRefreshEnabled.value
    ? `已开启，每 ${Math.round(refreshIntervalMs / 1000)} 秒同步一次${lastRefreshAt.value ? `，上次 ${lastRefreshAt.value}` : ''}`
    : `已暂停${lastRefreshAt.value ? `，上次 ${lastRefreshAt.value}` : ''}`
))
const priorityNotice = computed(() => {
  if (!canWrite.value) return { visible: false }
  if (paymentConfirmingCount.value > 0) {
    return {
      visible: true,
      tone: 'warning',
      label: '优先处理',
      title: `${paymentConfirmingCount.value} 笔订单等待确认收款`,
      text: '顾客已标记付款，先核对到账再确认，确认后才会计入系统确认交易和财务对账。',
      button: '去确认收款',
      go: () => router.push('/merchant/orders?status=payment_confirming')
    }
  }
  if (Number(statusCount.value.received || 0) > 0) {
    return {
      visible: true,
      tone: 'primary',
      label: '待处理',
      title: `${statusCount.value.received} 笔订单待接单`,
      text: '这些订单已经确认收款或进入处理队列，建议尽快接单并打印小票。',
      button: '去接单',
      go: () => router.push('/merchant/orders?status=received')
    }
  }
  if (paymentIssueCount.value > 0) {
    return {
      visible: true,
      tone: 'pay',
      label: '支付异常',
      title: `${paymentIssueCount.value} 笔订单支付未完成`,
      text: '待支付或失败订单不计入实收，顾客咨询时引导继续支付即可。',
      button: '看异常',
      go: () => router.push('/merchant/orders?quick=pay_issue')
    }
  }
  return { visible: false }
})
const topProduct = computed(() => hotProducts.value[0]?.name || '暂无热销商品')
const dailyReportItems = computed(() => [
  { label: '今日订单', value: `${todayOrders.value.length} 单`, hint: '顾客扫码点单产生的订单量。' },
  { label: '今日应收', value: formatMoney(todayReceivableAmount.value), hint: '今日扫码订单账面金额，不等于实际到账。' },
  { label: '待顾客付款', value: `${todayPendingPayOrders.value.length} 单 / ${formatMoney(todayPendingPayAmount.value)}`, hint: '待支付或支付失败，不计入今日实收。' },
  { label: '已标记付款', value: `${todayUnconfirmedOrders.value.length} 单 / ${formatMoney(todayUnconfirmedAmount.value)}`, hint: '顾客已标记付款，仍需核对到账。' },
  { label: '系统确认交易 L1', value: formatMoney(todayPaidAmount.value), hint: '商家确认与来源未核实合计，渠道验证未接入。' },
  { label: '今日系统记录净额', value: formatMoney(todayNetIncome.value), hint: 'L1 扣除 R1，可为负，非渠道到账。' },
  { label: '今日退款', value: formatMoney(todayRefundAmount.value), hint: '用于判断履约、商品描述或沟通问题。' },
  { label: '客单价', value: formatMoney(todayAvgOrderAmount.value), hint: '今日已支付订单平均金额。' },
  { label: '热销商品', value: topProduct.value, hint: '适合放在扫码页前排或做组合套餐。' },
  { label: '待确认收款', value: `${paymentConfirmingCount.value} 单`, hint: '顾客已标记付款，需核对到账。' },
  { label: '待接单', value: `${statusCount.value.received || 0} 单`, hint: '需要优先处理，避免顾客等待。' },
  { label: '履约中', value: `${statusCount.value.accepted || 0} 单`, hint: '已接单但还未完成，适合交班核对。' },
  { label: '支付异常', value: `${paymentIssueCount.value} 单`, hint: '待支付或支付失败，不计入今日实收。' },
  { label: '售后风险', value: `${refundRiskCount.value} 单`, hint: '已记录退款或部分退款，需核对原因。' }
])
const dailyReportText = computed(() => [
  `${today.value} 经营日报：`,
  `今日订单 ${todayOrders.value.length} 单，应收 ${formatMoney(todayReceivableAmount.value)}，系统确认交易 L1 ${formatMoney(todayPaidAmount.value)}，系统记录退款 R1 ${formatMoney(todayRefundAmount.value)}，系统记录净额 ${formatMoney(todayNetIncome.value)}。`,
  `待顾客付款 ${todayPendingPayOrders.value.length} 单，已标记付款 ${todayUnconfirmedOrders.value.length} 单；全部待确认收款 ${paymentConfirmingCount.value} 单，待接单 ${statusCount.value.received || 0} 单，履约中 ${statusCount.value.accepted || 0} 单。`,
  `当前热销商品：${topProduct.value}。`,
  `今日重点动作：${todayBrief.value.title}。`
].join('\n'))

const dailyNarrative = computed(() => [
  `今天共产生 ${todayOrders.value.length} 笔扫码订单，账面应收 ${formatMoney(todayReceivableAmount.value)}；其中系统确认交易 L1 ${formatMoney(todayPaidAmount.value)}（${paidTodayOrders.value.length} 单），客单价 ${paidTodayOrders.value.length ? formatMoney(todayAvgOrderAmount.value) : '暂无'}。`,
  `收款链路：待顾客付款 ${todayPendingPayOrders.value.length} 单、已标记待核对 ${todayUnconfirmedOrders.value.length} 单；全部待确认收款 ${paymentConfirmingCount.value} 单、待接单 ${statusCount.value.received || 0} 单、履约中 ${statusCount.value.accepted || 0} 单。`,
  `今日系统记录退款 R1 ${formatMoney(todayRefundAmount.value)}，系统记录净额 ${formatMoney(todayNetIncome.value)}。热销参考：${topProduct.value}。下一步：${todayBrief.value.title}。`
])
const weekBars = computed(() => {
  const daily = weekAnalytics.value?.daily || []
  const max = Math.max(...daily.map((d) => Number(d.trade_cents || 0)), 0)
  return daily.map((d) => ({ ...d, label: d.date === today.value ? '今天' : d.date.slice(5), height: max ? Math.max(4, Math.round(Number(d.trade_cents || 0) / max * 100)) : 4 }))
})
const weekProducts = computed(() => {
  const rows = (weekAnalytics.value?.products || []).slice(0, 5)
  const max = Math.max(...rows.map((r) => Number(r.amount_cents || 0)), 0)
  return rows.map((r) => ({ ...r, width: max ? Math.round(Number(r.amount_cents || 0) / max * 100) : 0 }))
})
const hourBuckets = computed(() => {
  const defs = [[0,5,'凌晨'],[6,10,'上午'],[11,14,'午市'],[15,17,'下午'],[18,21,'晚市'],[22,23,'夜里']]
  const rows = defs.map(([a,b,label]) => ({ label, count: todayOrders.value.filter((o) => { const h = Number(String(o.created_at || '').slice(11,13)); return h >= a && h <= b }).length }))
  const max = Math.max(...rows.map((r) => r.count), 0)
  return rows.map((r) => ({ ...r, width: max ? Math.round(r.count / max * 100) : 0 }))
})
const statusBuckets = computed(() => {
  const count = (list) => todayOrders.value.filter((o) => list.includes(o.status)).length
  const rows = [
    { key:'pending', label:'待付款', count:count(['pending','failed']), tone:'warn', go:() => router.push('/merchant/orders?quick=pay_issue') },
    { key:'confirming', label:'待确认收款', count:count(['payment_confirming']), tone:'warn', go:() => router.push('/merchant/orders?status=payment_confirming') },
    { key:'received', label:'待接单', count:count(['received','submitted']), tone:'', go:() => router.push('/merchant/orders?status=received') },
    { key:'doing', label:'履约中', count:count(['accepted','preparing']), tone:'ok', go:() => router.push('/merchant/orders?status=accepted') },
    { key:'done', label:'已完成', count:count(['completed']), tone:'ok', go:() => router.push('/merchant/orders?status=completed') },
    { key:'closed', label:'已关闭', count:count(['closed']), tone:'muted', go:() => router.push('/merchant/orders') }
  ]
  const max = Math.max(...rows.map((r) => r.count), 0)
  return rows.map((r) => ({ ...r, width: max ? Math.round(r.count / max * 100) : 0 }))
})

const paymentTip = computed(() => {
  if (paymentConfig.value.audit_status === 'approved') return '已通过'
  if (paymentConfig.value.id) return '待审核'
  return '未配置'
})
const couponHint = computed(() => Number(customerSummary.value.coupon_users || 0) || '查看')

const todayBrief = computed(() => {
  if (!canWrite.value) return { title: '当前为到期只读状态', content: '可查看历史订单、顾客名单、优惠券和营业额等已开放数据；确认收款、接单、活动处理及经营看板需续费后恢复。', button: '查看续费', go: () => router.push('/merchant/subscription') }
  if (paymentConfirmingCount.value > 0) {
    return {
      title: `有 ${paymentConfirmingCount.value} 笔订单等待确认收款`,
      content: '顾客已标记付款，请先核对支付宝/微信实际到账，确认后才会计入实收和财务对账。',
      button: '确认收款',
      go: () => router.push('/merchant/orders?status=payment_confirming')
    }
  }
  if (paymentIssueCount.value > 0 && statusCount.value.received <= 0) {
    return {
      title: `有 ${paymentIssueCount.value} 笔订单支付未完成`,
      content: '这些订单不会计入实收，顾客可在订单页继续支付。建议只在顾客咨询时协助，不要提前制作。',
      button: '看异常',
      go: () => router.push('/merchant/orders?quick=pay_issue')
    }
  }
  if (statusCount.value.received > 0) {
    return {
      title: `有 ${statusCount.value.received} 笔订单需要接单`,
      content: `今日已产生 ${todayOrders.value.length} 笔订单，系统记录净额 ${formatMoney(todayNetIncome.value)}。先处理待接单，能直接降低顾客等待和取消风险。`,
      button: '去接单',
      go: () => router.push('/merchant/orders?status=received')
    }
  }
  if (todayRefundAmount.value > 0) {
    return {
      title: `今日退款 ${formatMoney(todayRefundAmount.value)}，建议复盘原因`,
      content: `今日系统记录净额 ${formatMoney(todayNetIncome.value)}，客单价 ${formatMoney(todayAvgOrderAmount.value)}。优先查看退款订单，找出商品描述、等待时间或沟通问题。`,
      button: '看财务',
      go: () => router.push(isBasicFree.value ? '/merchant/subscription' : '/merchant/finance')
    }
  }
  if (fulfillmentCount.value > 0) {
    return {
      title: `还有 ${fulfillmentCount.value} 笔订单在处理链路中`,
      content: `待确认收款 ${paymentConfirmingCount.value} 笔，待接单 ${statusCount.value.received || 0} 笔，履约中 ${statusCount.value.accepted || 0} 笔。建议交班前全部核对一次。`,
      button: '看订单',
      go: () => router.push('/merchant/orders')
    }
  }
  if (todayOrders.value.length > 0) {
    return {
      title: `今日经营正常，系统记录净额 ${formatMoney(todayNetIncome.value)}`,
      content: `今日 ${todayOrders.value.length} 笔订单，客单价 ${formatMoney(todayAvgOrderAmount.value)}。可以继续优化热销商品和裂变海报，提高复购。`,
      button: '看商品',
      go: () => router.push('/merchant/stores')
    }
  }
  return {
    title: '今天还没有扫码点单，先检查基础配置',
    content: isBasicFree.value ? '先确认门店、商品、桌码和收款配置；优惠活动属于增长版。' : '建议检查门店二维码、商品图片和优惠活动；AI 文案与短视频脚本生成暂未开放。',
    button: isBasicFree.value ? '快速开通' : '做营销',
    go: () => router.push(isBasicFree.value ? '/merchant/quick-onboarding' : '/merchant/promotions')
  }
})

const customerHint = computed(() => {
  if (recallCustomerCount.value > 0) {
    return '建议为沉睡或流失风险顾客创建召回券，降低再次下单门槛。'
  }
  if (Number(customerSummary.value.high_value || 0) > 0) {
    return '高价值顾客适合配置专属券或新品优先通知，提升复购和客单价。'
  }
  return '当前顾客数据仍在沉淀，建议引导顾客扫码下单或留资，积累可分析样本。'
})

const actionItems = computed(() => {
  if (!canWrite.value) return [
    { label: '续费', tone: 'orange', title: '续费后恢复经营处理', content: '到期期间仅开放部分历史数据只读查看，经营看板和业务处理未开放。', button: '查看续费', go: () => router.push('/merchant/subscription') },
    { label: '订单', tone: 'blue', title: '查看历史订单', content: '可按状态筛选并打开订单详情，处理动作已锁定。', button: '查看订单', go: () => router.push('/merchant/orders') },
    { label: '顾客', tone: 'green', title: '查看顾客名单', content: '可查看脱敏顾客档案和沉睡分层，不提供顾客数据导出。', button: '查看顾客', go: () => router.push('/merchant/customers') }
  ]
  const list = []
  if (paymentConfirmingCount.value > 0) {
    list.push({
      label: '收款',
      tone: 'orange',
      title: `有 ${paymentConfirmingCount.value} 笔订单待确认收款`,
      content: '顾客已标记付款，请先核对到账，再确认收款计入实收。',
      button: '去确认',
      go: () => router.push('/merchant/orders?status=payment_confirming')
    })
  }
  if (statusCount.value.received > 0) {
    list.push({
      label: '接单',
      tone: 'blue',
      title: `有 ${statusCount.value.received} 笔订单待接单`,
      content: '建议优先处理待接单订单，减少顾客等待时间。',
      button: '去接单',
      go: () => router.push('/merchant/orders?status=received')
    })
  }
  if (paymentIssueCount.value > 0) {
    list.push({
      label: '支付',
      tone: 'orange',
      title: `${paymentIssueCount.value} 笔订单支付未完成`,
      content: '待支付或支付失败订单不计入实收，顾客咨询时引导其在订单页继续支付即可。',
      button: '看异常',
      go: () => router.push('/merchant/orders?quick=pay_issue')
    })
  }
  if (statusCount.value.accepted > 0) {
    list.push({
      label: '履约',
      tone: 'green',
      title: `${statusCount.value.accepted} 笔订单正在履约`,
      content: '建议出餐或交付后及时标记完成，方便后续对账和复购分析。',
      button: '看履约',
      go: () => router.push('/merchant/orders?status=accepted')
    })
  }
  if (todayRefundAmount.value > 0) {
    list.push({
      label: '售后',
      tone: 'orange',
      title: `今日退款 ${formatMoney(todayRefundAmount.value)}`,
      content: '建议复盘退款原因，检查商品描述、履约速度或顾客沟通是否存在问题。',
      button: '看财务',
      go: () => router.push(isBasicFree.value ? '/merchant/subscription' : '/merchant/finance')
    })
  }
  if (recallCustomerCount.value > 0) {
    list.push({
      label: '召回',
      tone: 'green',
      title: `${recallCustomerCount.value} 位顾客适合召回`,
      content: '可以生成沉睡召回券或复购券，提升再次下单概率。',
      button: '做活动',
      go: () => router.push('/merchant/promotions')
    })
  }
  if (paymentConfig.value.audit_status !== 'approved') {
    list.push({
      label: '收款',
      tone: 'orange',
      title: '收款配置还未审核通过',
      content: '建议完善收款设置并等待平台审核，后续用于收款和财务核对。',
      button: '去配置',
      go: () => router.push('/merchant/payment-settings')
    })
  }
  return list.length ? list.slice(0, 4) : [
    {
      label: '经营',
      tone: 'green',
      title: '当前经营状态平稳',
      content: '可以继续优化热销商品图片、上新套餐，并在活动管理中配置下一轮营销活动。',
      button: isBasicFree.value ? '快速开通' : '配置活动',
      go: () => router.push(isBasicFree.value ? '/merchant/quick-onboarding' : '/merchant/promotions')
    }
  ]
})

const normalizeList = (payload) => {
  if (Array.isArray(payload)) return payload
  if (Array.isArray(payload?.list)) return payload.list
  if (Array.isArray(payload?.data)) return payload.data
  return []
}

const copyDailyReport = async () => {
  await navigator.clipboard.writeText(dailyReportText.value)
  ElMessage.success('经营日报已复制')
}

const exportDailyReport = () => {
  const rows = buildMerchantDailyExportRows({
    date: today.value,
    items: dailyReportItems.value,
    conclusion: todayBrief.value
  })
  exportRowsToXlsx(`商家经营日报_${today.value}.xlsx`, '经营日报', rows)
}

const openDailyAI = () => {
  router.push('/merchant/ops-dashboard?tab=daily')
}

const actionableCount = (list) => list.filter((item) => (
  ['payment_confirming', 'submitted', 'received', 'pending', 'failed'].includes(item.status)
)).length

const updateRefreshSnapshot = (nextOrders, notify) => {
  const nextCount = actionableCount(nextOrders)
  const previousCount = previousActionCount.value
  previousActionCount.value = nextCount
  lastRefreshAt.value = new Date().toLocaleTimeString('zh-CN', { hour12: false })
  if (notify && previousCount !== null && nextCount > previousCount) {
    ElMessage({
      type: 'warning',
      message: `经营待办增加 ${nextCount - previousCount} 笔，建议进入订单中心处理。`,
      showClose: true,
      duration: 5000
    })
  }
}

const load = async ({ silent = false, notify = false } = {}) => {
  if (!silent) loading.value = true
  try {
    const [infoRes, aiRes, leadsRes, ordersRes, refundsRes, paymentRes, diagnosticsRes, weekRes] = await Promise.all([
      fetchMerchantInfo(),
      canUseGrowth.value ? fetchMerchantAIInsights().catch(() => ({ data: {} })) : Promise.resolve({ data: {} }),
      isBasicFree.value ? Promise.resolve({ data: { list: [] } }) : fetchMerchantLeads({ page: 1, page_size: 5 }),
      fetchMerchantOrders({ page: 1, page_size: 100 }),
      fetchMerchantRefunds(),
      fetchMerchantPaymentConfig(),
      isBasicFree.value ? fetchMerchantBasicDiagnostics().catch(() => null) : Promise.resolve(null),
      canUseGrowth.value ? fetchOpsAnalytics({ period: 'custom', start_date: weekStartDate(), end_date: today.value }).catch(() => null) : Promise.resolve(null)
    ])

    const merchant = infoRes.data?.merchant || infoRes.data || {}
    merchantInfo.value = merchant
    if (merchant?.id) {
      authStore.merchant = merchant
      localStorage.setItem('merchant_current', JSON.stringify(merchant))
    }

    insights.value = aiRes.data || {}
    recentLeads.value = normalizeList(leadsRes.data)
    const nextOrders = normalizeList(ordersRes.data)
    orders.value = nextOrders
    refunds.value = normalizeList(refundsRes.data)
    paymentConfig.value = paymentRes.data?.config || paymentRes.data || {}
    basicDiagnostics.value = diagnosticsRes?.data || null
    weekAnalytics.value = weekRes?.data || null
    const hook = isBasicFree.value ? growthHookFromDiagnostics(basicDiagnostics.value) : null
    if (hook && !hookDismissedRecently(window.localStorage, hook.source)) recordMerchantAnalyticsEvent('hook_impression', hook.source)
    updateRefreshSnapshot(nextOrders, notify)
  } finally {
    firstLoading.value = false
    if (!silent) loading.value = false
  }
}

const stopAutoRefresh = () => {
  if (!refreshTimer) return
  window.clearInterval(refreshTimer)
  refreshTimer = null
}

const startAutoRefresh = () => {
  stopAutoRefresh()
  if (!autoRefreshEnabled.value) return
  refreshTimer = window.setInterval(() => {
    load({ silent: true, notify: true })
  }, refreshIntervalMs)
}

const toggleAutoRefresh = () => {
  if (autoRefreshEnabled.value) {
    load({ silent: true })
    startAutoRefresh()
    return
  }
  stopAutoRefresh()
}

const orderAmount = (row) => Number(row.total_amount ?? row.amount ?? 0)
const formatMoney = (value) => `¥${(Number(value || 0) / 100).toFixed(2)}`
const orderStatusLabel = (status) => ({
  pending: '待支付',
  submitted: '已提交',
  payment_confirming: '待确认收款',
  preparing: '处理中',
  received: '待接单',
  accepted: '已接单',
  completed: '已完成',
  closed: '已关闭',
  failed: '支付失败'
}[status] || status || '-')
const orderStatusType = (status) => ({
  pending: 'warning',
  submitted: 'primary',
  payment_confirming: 'warning',
  preparing: 'success',
  received: 'primary',
  accepted: 'success',
  completed: 'success',
  closed: 'info',
  failed: 'danger'
}[status] || 'info')
const leadStatusLabel = (status) => ({
  new: '新线索',
  contacted: '已联系',
  converted: '已成交',
  invalid: '无效'
}[status] || status || '-')
const leadStatusType = (status) => ({
  new: 'warning',
  contacted: 'primary',
  converted: 'success',
  invalid: 'danger'
}[status] || 'info')
const lowProductSuggestion = (row) => (
  Number(row.quantity || 0) === 0
    ? '建议换图、改标题或加入满减活动测试'
    : '建议搭配热销商品做套餐，提高曝光'
)

onMounted(async () => {
  await load()
  startAutoRefresh()
})

onUnmounted(() => {
  stopAutoRefresh()
})
</script>

<style scoped>
.merchant-dashboard{display:grid;gap:16px;font-variant-numeric:tabular-nums}
.overview-strip{display:grid;grid-template-columns:minmax(240px,.9fr) 2fr;background:#fff;border:1px solid var(--border);border-radius:12px;overflow:hidden}.overview-main{padding:20px 24px;border-right:1px solid var(--border)}.overview-main span,.overview-metrics span{display:block;color:var(--muted);font-size:13px}.overview-main strong{display:block;margin:8px 0 6px;font-size:32px;line-height:1.1;color:#0f172a}.overview-main small,.overview-metrics small{display:block;color:var(--muted);font-size:12px;line-height:1.5}.overview-metrics{display:grid;grid-template-columns:repeat(3,minmax(0,1fr))}.overview-metrics>div{padding:20px 24px}.overview-metrics>div+div{border-left:1px solid #eef2f7}.overview-metrics strong{display:block;margin:8px 0 6px;font-size:22px;line-height:1.15;color:#0f172a}@media(max-width:900px){.overview-strip{grid-template-columns:1fr}.overview-main{border-right:0;border-bottom:1px solid var(--border)}.overview-metrics{grid-template-columns:1fr}.overview-metrics>div+div{border-left:0;border-top:1px solid #eef2f7}}

.metric-grid,
.shortcut-grid,
.main-grid {
  display: grid;
  gap: 14px;
}

.metric-grid {
  grid-template-columns: repeat(4, minmax(0, 1fr));
}

.priority-notice {
  display: flex;
  justify-content: space-between;
  gap: 16px;
  align-items: center;
  padding: 18px 20px;
  border: 1px solid #fed7aa;
  border-radius:12px;
  background:#fff;
  box-shadow:none;
}

.priority-notice.primary {
  border-color: #bfdbfe;
  background:#fff;
}

.priority-notice.pay {
  border-color: #fde68a;
  background:#fff;
}

.priority-notice span,
.priority-notice strong,
.priority-notice p {
  display: block;
}

.priority-notice span {
  color: #ea580c;
  font-size: 12px;
  font-weight: 600;
  letter-spacing: 0;
}

.priority-notice.primary span {
  color: #2563eb;
}

.priority-notice strong {
  margin-top: 5px;
  color: #0f172a;
  font-size: 22px;
}

.priority-notice p {
  margin: 7px 0 0;
  color: #64748b;
  line-height: 1.6;
}

.dashboard-refresh {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 13px 16px;
  border: 1px solid #dbeafe;
  border-radius:12px;
  background: #f8fbff;
}

.dashboard-refresh span,
.dashboard-refresh strong,
.dashboard-refresh p {
  display: block;
}

.dashboard-refresh span {
  color: #2563eb;
  font-size: 12px;
  font-weight: 600;
  letter-spacing: 0;
}

.dashboard-refresh strong {
  margin-top: 4px;
  color: #0f2747;
}

.dashboard-refresh p {
  margin: 4px 0 0;
  color: #64748b;
  line-height: 1.55;
}

.dashboard-refresh-actions {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}

.dashboard-cashier {
  display: grid;
  gap: 14px;
  padding: 18px 20px;
  border: 1px solid #dbeafe;
  border-radius:12px;
  background: #ffffff;
  box-shadow:none;
}

.dashboard-cashier-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
}

.dashboard-cashier-head span,
.dashboard-cashier-head strong,
.dashboard-cashier-head p,
.cashier-step span,
.cashier-step strong,
.cashier-step small {
  display: block;
}

.dashboard-cashier-head span {
  color: #2563eb;
  font-size: 12px;
  font-weight: 600;
  letter-spacing: 0;
}

.dashboard-cashier-head strong {
  margin-top: 5px;
  color: #0f2747;
  font-size: 22px;
}

.dashboard-cashier-head p {
  margin: 7px 0 0;
  color: #64748b;
  line-height: 1.65;
}

.cashier-flow {
  display: grid;
  grid-template-columns: repeat(6, minmax(0, 1fr));
  gap: 10px;
}

.cashier-step {
  min-height: 108px;
  padding: 14px;
  text-align: left;
  border: 1px solid #e2e8f0;
  border-radius:12px;
  background: #f8fafc;
  cursor: pointer;
  transition: 0.2s ease;
}

.cashier-step:hover {
  transform: translateY(-1px);
  box-shadow:none;
}

.cashier-step span {
  color: #64748b;
  font-size: 12px;
  font-weight: 800;
}

.cashier-step strong {
  margin-top: 8px;
  color: #0f172a;
  font-size: 19px;
  line-height: 1.2;
}

.cashier-step small {
  margin-top: 7px;
  color: #64748b;
  line-height: 1.45;
}

.cashier-step.primary {
  border-color: #bfdbfe;
  background: #eff6ff;
}

.cashier-step.success {
  border-color: #bbf7d0;
  background: #ecfdf5;
}

.cashier-step.warning {
  border-color: #fed7aa;
  background: #fff7ed;
}

.cashier-step.danger {
  border-color: #fecaca;
  background: #fef2f2;
}

.cashier-step.muted {
  opacity: 0.82;
}

.today-brief {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 18px 20px;
  border: 1px solid #bfdbfe;
  border-radius:12px;
  background:#fff;
  box-shadow:none;
}

.today-brief span,
.today-brief strong,
.today-brief p {
  display: block;
}

.today-brief span {
  color: #2563eb;
  font-size: 12px;
  font-weight: 600;
  letter-spacing: 0;
}

.today-brief strong {
  margin-top: 6px;
  color: #0f2747;
  font-size: 22px;
}

.today-brief p {
  margin: 8px 0 0;
  color: #64748b;
  line-height: 1.65;
}

.fulfillment-board {
  padding: 18px 20px;
  border: 1px solid #dbeafe;
  border-radius:12px;
  background: #ffffff;
  box-shadow:none;
}

.fulfillment-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 14px;
  margin-bottom: 14px;
}

.fulfillment-head span,
.fulfillment-head strong,
.fulfillment-head p {
  display: block;
}

.fulfillment-head span {
  color: #2563eb;
  font-size: 12px;
  font-weight: 600;
  letter-spacing: 0;
}

.fulfillment-head strong {
  margin-top: 5px;
  color: #0f2747;
  font-size: 20px;
}

.fulfillment-head p {
  margin: 6px 0 0;
  color: #64748b;
  line-height: 1.55;
}

.fulfillment-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 10px;
}

.fulfillment-card {
  min-height: 96px;
  padding: 13px;
  text-align: left;
  border: 1px solid #e2e8f0;
  border-radius:12px;
  background: #f8fafc;
  cursor: pointer;
  transition: 0.2s ease;
}

.fulfillment-card:hover {
  transform: translateY(-1px);
  box-shadow:none;
}

.fulfillment-card span,
.fulfillment-card strong,
.fulfillment-card small {
  display: block;
}

.fulfillment-card span {
  color: #64748b;
  font-size: 12px;
  font-weight: 800;
}

.fulfillment-card strong {
  margin: 7px 0 5px;
  color: #0f172a;
  font-size: 24px;
  line-height: 1;
}

.fulfillment-card small {
  color: #64748b;
  line-height: 1.45;
}

.fulfillment-card.primary {
  border-color: #bfdbfe;
  background: #eff6ff;
}

.fulfillment-card.success {
  border-color: #bbf7d0;
  background: #ecfdf5;
}

.fulfillment-card.warning {
  border-color: #fed7aa;
  background: #fff7ed;
}

.fulfillment-card.danger {
  border-color: #fecaca;
  background: #fef2f2;
}

.fulfillment-card.muted {
  opacity: 0.8;
}

.daily-report {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px;
}

.primary-report {
  grid-template-columns: repeat(6, minmax(0, 1fr));
}

.compact-report {
  grid-template-columns: repeat(4, minmax(0, 1fr));
}

.daily-more {
  margin-top: 10px;
  border: 1px solid #e2e8f0;
  border-radius:12px;
  overflow: hidden;
}

.daily-item {
  min-height: 92px;
  padding: 14px;
  border: 1px solid #dbeafe;
  border-radius:12px;
  background:#fff;
}

.daily-item.compact {
  min-height: 82px;
}

.daily-item span,
.daily-item strong,
.daily-item p {
  display: block;
}

.daily-item span {
  color: #64748b;
  font-size: 12px;
}

.daily-item strong {
  margin-top: 6px;
  color: #0f2747;
  font-size: 20px;
  line-height: 1.15;
}

.daily-item p {
  margin: 8px 0 0;
  color: #64748b;
  font-size: 12px;
  line-height: 1.55;
}

.report-summary {
  margin-top: 12px;
  padding: 14px 16px;
  color: #0f2747;
  line-height: 1.75;
  white-space: pre-line;
  border: 1px solid #bfdbfe;
  border-radius:12px;
  background:#fff;
}

.shortcut-grid {
  grid-template-columns: repeat(5, minmax(0, 1fr));
}

.main-grid {
  grid-template-columns: repeat(2, minmax(0, 1fr));
  align-items: start;
}

.main-grid.single {
  grid-template-columns: minmax(0, 1fr);
}

.dashboard-more {
  display: grid;
  gap: 14px;
}

.shortcut-card {
  min-height: 104px;
  padding: 15px 16px;
  text-align: left;
  border: 1px solid #dbeafe;
  border-radius:12px;
  background: #f8fbff;
  box-shadow:none;
  cursor: pointer;
  transition: 0.2s ease;
}

.shortcut-card:hover {
  transform: translateY(-2px);
  border-color: #93c5fd;
  box-shadow:none;
}

.shortcut-card.urgent {
  background:#fff;
}

.shortcut-card.warning {
  border-color: #fed7aa;
  background: #fff7ed;
}

.shortcut-card span,
.shortcut-card strong,
.shortcut-card small {
  display: block;
}

.shortcut-card span {
  color: #64748b;
  font-size: 12px;
}

.shortcut-card strong {
  margin: 7px 0 5px;
  color: #0f2747;
  font-size: 24px;
  line-height: 1;
}

.shortcut-card small {
  color: #64748b;
  line-height: 1.45;
}

.action-list {
  display: grid;
  gap: 10px;
}

.customer-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}

.customer-grid div {
  padding: 14px;
  border-radius:12px;
  border: 1px solid #e5edf9;
  background:#fff;
}

.customer-grid span {
  display: block;
  color: #64748b;
  font-size: 12px;
}

.customer-grid strong {
  display: block;
  margin-top: 6px;
  color: #0f2747;
  font-size: 24px;
}

.hint-box {
  margin-top: 12px;
  padding: 12px 14px;
  color: #0f766e;
  line-height: 1.65;
  border: 1px solid #bbf7d0;
  border-radius:12px;
  background: #ecfdf5;
}

@media (max-width: 1180px) {
  .metric-grid,
  .shortcut-grid,
  .fulfillment-grid,
  .daily-report {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .main-grid {
    grid-template-columns: 1fr;
  }

  .today-brief,
  .priority-notice,
  .dashboard-refresh,
  .dashboard-cashier-head {
    align-items: flex-start;
    flex-direction: column;
  }

  .fulfillment-head {
    flex-direction: column;
  }

  .cashier-flow {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 720px) {
  .metric-grid,
  .shortcut-grid,
  .fulfillment-grid,
  .main-grid,
  .customer-grid,
  .daily-report,
  .cashier-flow {
    grid-template-columns: 1fr;
  }
}
.basic-diagnostic{margin:18px 0;padding:18px;border:1px solid #bfdbfe;border-radius:12px;background:#eff6ff}.basic-diagnostic-head{display:flex;justify-content:space-between;gap:16px;align-items:flex-start}.basic-diagnostic-head span{color:#2563eb;font-size:11px;font-weight:800;letter-spacing:.12em}.basic-diagnostic-head strong{display:block;margin:4px 0;font-size:20px}.basic-diagnostic-head p{margin:0;color:#475569;line-height:1.6}.basic-diagnostic-grid{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:12px;margin-top:16px}.basic-diagnostic-grid div{padding:14px;border-radius:12px;background:#fff}.basic-diagnostic-grid span{color:#64748b;font-size:12px}.basic-diagnostic-grid strong{display:block;margin:6px 0;font-size:22px}.basic-diagnostic-grid small{color:#64748b;line-height:1.5}@media(max-width:900px){.basic-diagnostic-grid{grid-template-columns:repeat(2,minmax(0,1fr))}.basic-diagnostic-head{display:grid}}
.growth-hook{display:flex;gap:8px;margin:12px 0;padding:12px;border:1px solid #bfdbfe;border-radius:12px;background:#eff6ff}.growth-hook-main{flex:1;text-align:left;border:0;background:transparent;display:grid;gap:4px;color:#1e3a8a;cursor:pointer}.growth-hook>button:last-child{border:0;background:transparent;font-size:18px;color:#64748b;cursor:pointer}

/* 今日走势区布局：三列等高栅格，左图撑满、中列上下对齐、右列结论贴底，无大面积留白 */
.today-board{background:#fff;border:1px solid var(--border);border-radius:12px;padding:16px 20px 18px}
.today-board__head{display:flex;justify-content:space-between;align-items:center;gap:16px;flex-wrap:wrap;border-bottom:1px solid #eef2f7;padding-bottom:10px}
.today-board__head span{color:#2563eb;font-size:12px;font-weight:600}.today-board__head strong{display:inline-block;margin-left:10px;font-size:18px;color:#0f2747;vertical-align:-2px}.today-board__head p{display:inline-block;margin:0 0 0 12px;color:#94a3b8;font-size:12px}
.sync-text{color:#64748b;font-size:12px}
.today-board__grid{display:grid;grid-template-columns:1.35fr 1fr 1fr;align-items:stretch}
.chart-block{display:flex;flex-direction:column;padding:14px 20px 2px;min-width:0}
.chart-block:first-child{padding-left:2px}.chart-block:last-child{padding-right:2px}
.chart-block+.chart-block{border-left:1px solid #eef2f7}
.chart-title{display:flex;justify-content:space-between;gap:10px;align-items:baseline;margin-bottom:12px;white-space:nowrap}
.chart-title strong{font-size:14px;color:#0f2747}.chart-title small{color:#94a3b8;font-size:12px}
.chart-title--sub{margin-top:auto;padding-top:16px}
.week-bars{flex:1;display:flex;align-items:flex-end;gap:12px;min-height:250px;border-bottom:1px solid #e2e8f0}
.week-bar{flex:1;display:flex;flex-direction:column;align-items:center;justify-content:flex-end;height:100%;gap:6px;color:#64748b;font-size:12px;min-width:0}
.week-bar i{display:block;width:min(44px,85%);background:#93c5fd;border-radius:4px 4px 0 0}.week-bar i.today{background:#2563eb}
.week-bar__value{font-size:11px;white-space:nowrap;color:#475569}
.hbar-list{display:grid;gap:10px}
.hbar-row{display:grid;grid-template-columns:72px 1fr 48px;gap:10px;align-items:center;font-size:13px;color:#475569}
.hbar-row>span{white-space:nowrap}
.hbar-row strong{text-align:right;color:#0f2747;font-weight:600;white-space:nowrap}
.hbar-track{height:12px;background:#eef2f7;border-radius:6px;overflow:hidden}
.hbar-track i{display:block;height:100%;background:#2563eb;border-radius:6px}
.hbar-track i.warn{background:#f59e0b}.hbar-track i.ok{background:#16a34a}.hbar-track i.muted{background:#94a3b8}.hbar-track i.prod{background:#0ea5e9}
.hbar-row--btn{border:0;background:none;padding:1px 0;cursor:pointer;text-align:left;font:inherit}.hbar-row--btn:hover span{color:#2563eb}
.hbar-row--prod span{white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.chart-empty{color:#94a3b8;line-height:1.7;font-size:13px;margin:0}
.today-conclusion{margin-top:auto;border-top:1px solid #eef2f7;padding-top:12px}
.today-conclusion span{color:#2563eb;font-size:12px;font-weight:600}
.today-conclusion strong{display:block;margin-top:4px;color:#0f2747;font-size:15px}
.today-conclusion p{color:#64748b;line-height:1.6;margin:5px 0 2px;font-size:13px}
.daily-readable{display:grid;grid-template-columns:1fr 1.15fr;gap:28px;align-items:stretch}
.daily-narrative{display:flex;flex-direction:column}
.daily-narrative h3{margin:0 0 8px;font-size:16px;color:#0f2747}
.daily-narrative p{color:#334155;line-height:1.7;margin:0 0 8px;font-size:14px}
.daily-narrative .daily-note{margin-top:auto;color:#94a3b8;font-size:12px;line-height:1.6;border-top:1px dashed #e2e8f0;padding-top:8px}
.daily-ledger{margin:0;display:grid;grid-template-columns:1fr 1fr;column-gap:24px;align-content:space-between}
.daily-ledger>div{display:grid;grid-template-columns:1fr auto;gap:1px 10px;padding:6px 0;border-bottom:1px solid #eef2f7;align-content:center}
.daily-ledger dt{color:#64748b;font-size:13px;white-space:nowrap}.daily-ledger dd{margin:0;font-weight:700;color:#0f2747;text-align:right;white-space:nowrap}
.daily-ledger small{grid-column:1/-1;color:#94a3b8;line-height:1.4;font-size:12px}
@media(max-width:1100px){.today-board__grid{grid-template-columns:1fr}.chart-block{padding:14px 2px 6px}.chart-block+.chart-block{border-left:0;border-top:1px solid #eef2f7}.week-bars{min-height:200px}.chart-title--sub,.today-conclusion{margin-top:16px}.daily-readable{grid-template-columns:1fr}}
@media(max-width:640px){.daily-ledger{grid-template-columns:1fr}.week-bar__value{display:none}.today-board__head p{display:block;margin:4px 0 0}}
</style>
