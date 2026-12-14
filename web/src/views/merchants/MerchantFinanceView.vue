<template>
  <div class="finance-page">
    <PageHeader
      title="财务对账"
      :description="canWrite ? '只处理顾客扫码点单经营流水，商家订阅费用不计入本页；应收、待付款、待确认、已确认收款和系统记录退款口径与订单中心保持一致。' : '订阅到期后仅可只读核对历史系统记录、系统记录退款和对账记录；确认收款、退款处理和数据导出需续费后恢复。'"
    >
      <template #actions>
        <el-button v-if="canWrite" plain @click="exportIncomeXlsx">导出收入 XLSX</el-button>
        <el-button v-if="canWrite" plain @click="exportSettlementXlsx">导出结算 XLSX</el-button>
        <el-button type="primary" :loading="loading" @click="load">刷新财务</el-button>
      </template>
    </PageHeader>

    <el-alert
      v-for="item in failedModules"
      :key="item.key"
      type="error"
      show-icon
      :closable="false"
      :title="item.title"
    >
      <template #default>
        <el-button size="small" type="primary" plain @click="retryModule(item.key)">重试</el-button>
      </template>
    </el-alert>

    <section class="summary-strip finance-strip" aria-label="财务汇总">
      <div
        v-for="item in summaryItems"
        :key="item.label"
        :class="['summary-strip__item', { 'summary-strip__item--hero': item.hero }]"
      >
        <span class="summary-strip__label">{{ item.label }}</span>
        <strong class="summary-strip__value">{{ item.value }}</strong>
        <p class="summary-strip__hint">{{ item.hint }}</p>
      </div>
    </section>

    <section class="reconcile-focus">
      <div class="focus-head">
        <div>
          <strong>{{ reconcileBrief.title }}</strong>
          <p>{{ reconcileBrief.content }}</p>
        </div>
        <div class="focus-actions">
          <el-button plain @click="setTodayReconcile">今日核账</el-button>
          <el-button plain @click="activeTab = 'exception'">看待核对</el-button>
          <el-button plain @click="activeTab = 'settlement'">看结算单</el-button>
          <el-button v-if="canWrite" type="primary" plain @click="exportIncomeXlsx">导出当前账单</el-button>
        </div>
      </div>

      <div v-if="canWrite" class="reconcile-export">
        <div class="reconcile-export__text">
          <strong>对账导出包</strong>
          <p>按周/月汇总已确认收款、折扣、赠券、系统记录退款与净额（含每日明细）。业务流水，非计税凭证；仅本平台交易，不等于门店全部营收。</p>
        </div>
        <div class="reconcile-export__controls">
          <el-select v-model="reconcilePeriod" aria-label="对账周期">
            <el-option label="按周" value="week" />
            <el-option label="按月" value="month" />
          </el-select>
          <el-date-picker
            v-model="reconcileAnchorDate"
            type="date"
            value-format="YYYY-MM-DD"
            placeholder="周期内任意日期"
            aria-label="周期内任意日期"
          />
          <el-button type="primary" plain :loading="reconcileExporting" @click="exportReconciliationXlsx">导出对账 XLSX</el-button>
        </div>
      </div>
    </section>

    <el-collapse v-model="filterOpen" class="filter-collapse">
      <el-collapse-item name="filters">
        <template #title>
          <span class="filter-collapse-title">筛选条件<small>{{ filterRangeLabel }}</small></span>
        </template>
        <p class="filter-note">{{ canWrite ? '财务页主要用于核对和导出；今日经营趋势、待处理提醒请在经营看板查看。导出 XLSX 时会沿用当前筛选结果。' : '到期只读状态可筛选查看历史财务记录；经营看板、业务处理和数据导出未开放。' }}</p>
        <div class="filter-bar">
        <el-date-picker
          v-model="filters.dateRange"
          type="daterange"
          unlink-panels
          range-separator="至"
          start-placeholder="开始日期"
          end-placeholder="结束日期"
          value-format="YYYY-MM-DD"
        />
        <el-select v-model="filters.storeId" clearable placeholder="全部门店">
          <el-option v-for="store in stores" :key="store.id" :label="store.name" :value="store.id" />
        </el-select>
        <el-select v-model="filters.paymentChannel" clearable placeholder="全部支付渠道">
          <el-option label="支付宝" value="alipay" />
          <el-option label="微信/模拟" value="mock_wechat" />
          <el-option label="商家收款码" value="merchant_qr" />
          <el-option label="其他渠道" value="other" />
        </el-select>
        <el-select v-model="filters.status" clearable placeholder="全部订单状态">
          <el-option label="待支付" value="pending" />
          <el-option label="支付失败" value="failed" />
          <el-option label="已提交" value="submitted" />
          <el-option label="待确认收款" value="payment_confirming" />
          <el-option label="处理中" value="preparing" />
          <el-option label="待接单" value="received" />
          <el-option label="已接单" value="accepted" />
          <el-option label="已完成" value="completed" />
          <el-option label="已关闭" value="closed" />
        </el-select>
        <el-button type="primary" plain @click="load">查询</el-button>
        <el-button @click="resetFilters">重置</el-button>
        </div>
      </el-collapse-item>
    </el-collapse>

    <DataPanel title="对账明细" description="收入、退款和结算记录集中查看，方便商家每天核账。">
      <el-tabs v-model="activeTab">
        <el-tab-pane label="收入明细" name="income">
          <div class="finance-table-wrap">
          <el-table v-loading="loading" :data="incomeOrders">
            <template #empty>
              <el-empty :description="moduleState.income.error && !moduleState.income.loaded ? '加载失败，无法确认是否有数据，请重试' : '暂无已支付扫码订单，调整日期或门店筛选后重试'">
                <el-button type="primary" @click="resetFilters">重置筛选</el-button>
              </el-empty>
            </template>
            <el-table-column prop="order_no" label="订单号" min-width="190" />
            <el-table-column label="门店" min-width="130">
              <template #default="{ row }">{{ row.store?.name || storeName(row.store_id) }}</template>
            </el-table-column>
            <el-table-column prop="customer_phone" label="顾客手机号（脱敏）" min-width="150" />
            <el-table-column label="支付渠道" width="110">
              <template #default="{ row }">{{ channelLabel(row.payment_channel) }}</template>
            </el-table-column>
            <el-table-column label="实付" width="110">
              <template #default="{ row }">{{ formatMoney(orderPaidAmount(row)) }}</template>
            </el-table-column>
            <el-table-column label="退款" width="110">
              <template #default="{ row }">{{ formatMoney(row.refunded_amount) }}</template>
            </el-table-column>
            <el-table-column label="净额" width="110">
              <template #default="{ row }"><strong>{{ formatMoney(netReceived(row)) }}</strong></template>
            </el-table-column>
            <el-table-column label="结算状态" width="120">
              <template #default="{ row }">
                <el-tag :type="settlementTagType(row)">{{ settlementLabel(row) }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column label="订单状态" width="110">
              <template #default="{ row }">
                <el-tag :type="statusType(row.status)">{{ statusLabel(row.status) }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column label="支付时间" min-width="170">
              <template #default="{ row }">{{ formatTime(row.paid_at || row.updated_at) }}</template>
            </el-table-column>
          </el-table>
          </div>
          <el-pagination background layout="prev, pager, next, total" :total="incomeTotal" :page-size="pageSize" :current-page="incomePage" @current-change="changeIncomePage" />
        </el-tab-pane>

        <el-tab-pane :label="`异常核对 ${moduleState.summary.loaded ? financeSummary.exception_count : '—'}`" name="exception">
          <div class="finance-table-wrap">
          <el-table v-loading="loading" :data="exceptionOrders">
            <template #empty>
              <el-empty :description="moduleState.exception.error && !moduleState.exception.loaded ? '加载失败，无法确认是否有数据，请重试' : '当前筛选内暂无异常订单'">
                <el-button type="primary" @click="resetFilters">重置筛选</el-button>
              </el-empty>
            </template>
            <el-table-column prop="order_no" label="订单号" min-width="190" />
            <el-table-column label="异常类型" min-width="150">
              <template #default="{ row }">
                <el-tag :type="exceptionType(row).tag">{{ exceptionType(row).label }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column label="门店" min-width="130">
              <template #default="{ row }">{{ row.store?.name || storeName(row.store_id) }}</template>
            </el-table-column>
            <el-table-column label="订单金额" width="120">
              <template #default="{ row }">{{ formatMoney(orderPaidAmount(row)) }}</template>
            </el-table-column>
            <el-table-column label="退款" width="110">
              <template #default="{ row }">{{ formatMoney(row.refunded_amount) }}</template>
            </el-table-column>
            <el-table-column label="建议动作" min-width="260">
              <template #default="{ row }">{{ exceptionType(row).hint }}</template>
            </el-table-column>
            <el-table-column label="订单状态" width="110">
              <template #default="{ row }">
                <el-tag :type="statusType(row.status)">{{ statusLabel(row.status) }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column label="操作" width="160">
              <template #default="{ row }">
                <el-button size="small" type="primary" plain @click="router.push(`/merchant/orders/${row.id}`)">核对</el-button>
              </template>
            </el-table-column>
          </el-table>
          </div>
          <el-pagination background layout="prev, pager, next, total" :total="exceptionTotal" :page-size="pageSize" :current-page="exceptionPage" @current-change="changeExceptionPage" />
        </el-tab-pane>

        <el-tab-pane label="退款售后" name="refund">
          <el-alert
            class="refund-ledger-alert"
            type="warning"
            show-icon
            :closable="false"
            title="退款记录用于财务核对；商家收款码订单仍需在支付宝、微信或线下账户实际退款。"
          />
          <div class="finance-table-wrap">
          <el-table v-loading="loading" :data="refunds">
            <template #empty>
              <el-empty :description="moduleState.refund.error && !moduleState.refund.loaded ? '加载失败，无法确认是否有数据，请重试' : '暂无退款记录，产生退款后出现在这里'">
                <el-button type="primary" @click="router.push('/merchant/orders')">去订单管理</el-button>
              </el-empty>
            </template>
            <el-table-column prop="refund_no" label="退款单号" min-width="190" />
            <el-table-column label="关联订单" min-width="190">
              <template #default="{ row }">{{ row.order?.order_no || row.order_id }}</template>
            </el-table-column>
            <el-table-column label="门店" min-width="130">
              <template #default="{ row }">{{ storeName(row.store_id || row.order?.store_id) }}</template>
            </el-table-column>
            <el-table-column label="系统记录退款" width="120">
              <template #default="{ row }">{{ formatMoney(row.amount) }}</template>
            </el-table-column>
            <el-table-column prop="reason" label="退款原因" min-width="180" show-overflow-tooltip />
            <el-table-column label="渠道同步" min-width="170">
              <template #default="{ row }">
                <div class="refund-sync-cell">
                  <el-tag v-if="refundIsManualRecord(row)" type="warning" size="small">线下登记</el-tag>
                  <el-tag :type="refundSyncType(row)" size="small">{{ refundSyncLabel(row) }}</el-tag>
                  <small>{{ refundSyncHint(row) }}</small>
                </div>
              </template>
            </el-table-column>
            <el-table-column label="操作方" width="120">
              <template #default="{ row }">{{ row.operator_role === 'admin' ? '平台后台' : row.operator_role === 'merchant' ? '商家端' : '未知操作方' }}</template>
            </el-table-column>
            <el-table-column label="状态" width="100">
              <template #default="{ row }"><el-tag :type="refundStatusType(row.status)">{{ refundStatusLabel(row.status) }}</el-tag></template>
            </el-table-column>
            <el-table-column label="创建时间" min-width="170">
              <template #default="{ row }">{{ formatTime(row.created_at) }}</template>
            </el-table-column>
          </el-table>
          </div>
          <el-pagination background layout="prev, pager, next, total" :total="refundTotal" :page-size="pageSize" :current-page="refundPage" @current-change="changeRefundPage" />
        </el-tab-pane>

        <el-tab-pane label="结算记录" name="settlement">
          <el-alert
            class="settlement-ledger-alert"
            type="info"
            show-icon
            :closable="false"
            title="结算单按净额核对：订单实付 - 已记录退款 = 对账净额（参考，非平台结算打款）。商家收款码模式下，平台仅作对账参考。结算导出按页面日期筛选（周期重叠）；结算记录无门店维度，门店筛选不作用于结算导出。"
          />
          <div class="finance-table-wrap">
          <el-table v-loading="loading" :data="settlements">
            <template #empty>
              <el-empty :description="moduleState.settlement.error && !moduleState.settlement.loaded ? '加载失败，无法确认是否有数据，请重试' : '暂无结算单，平台生成结算单后出现在这里'">
                <el-button type="primary" @click="load">刷新财务</el-button>
              </el-empty>
            </template>
            <el-table-column prop="id" label="结算ID" width="90" />
            <el-table-column label="周期" min-width="220">
              <template #default="{ row }">{{ formatDate(row.settlement_period_start) }} - {{ formatDate(row.settlement_period_end) }}</template>
            </el-table-column>
            <el-table-column prop="order_count" label="订单数" width="100" />
            <el-table-column label="订单实付" width="120">
              <template #default="{ row }">{{ formatMoney(row.total_amount_cents) }}</template>
            </el-table-column>
            <el-table-column label="退款" width="120">
              <template #default="{ row }">{{ formatMoney(row.refund_amount_cents) }}</template>
            </el-table-column>
            <el-table-column label="对账净额（参考）" width="130">
              <template #default="{ row }"><strong>{{ formatMoney(row.net_amount_cents) }}</strong></template>
            </el-table-column>
            <el-table-column label="退款影响" min-width="150">
              <template #default="{ row }">
                <el-tag :type="Number(row.refund_amount_cents || 0) > 0 ? 'warning' : 'success'">
                  {{ Number(row.refund_amount_cents || 0) > 0 ? '已扣退款' : '无退款' }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column label="状态" width="110">
              <template #default="{ row }">
                <el-tag :type="row.status === 'paid' ? 'success' : row.status === 'pending' ? 'warning' : 'info'">{{ row.status === 'paid' ? '已付款' : row.status === 'pending' ? '待付款' : '未知状态' }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column label="付款时间" min-width="170">
              <template #default="{ row }">{{ formatTime(row.paid_at) }}</template>
            </el-table-column>
            <el-table-column prop="remark" label="备注/凭证" min-width="220" show-overflow-tooltip />
          </el-table>
          </div>
          <el-pagination background layout="prev, pager, next, total" :total="settlementTotal" :page-size="pageSize" :current-page="settlementPage" @current-change="changeSettlementPage" />
        </el-tab-pane>
      </el-tabs>
    </DataPanel>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import {
  fetchMerchantFinanceOrders,
  fetchMerchantFinanceReconciliation,
  fetchMerchantFinanceSummary,
  fetchMerchantRefunds,
  fetchMerchantSettlements,
  fetchMerchantStores
} from '../../api/modules'
import DataPanel from '../../components/design/DataPanel.vue'
import PageHeader from '../../components/design/PageHeader.vue'
import { exportRowsToXlsx } from '../../utils/xlsx'
import { buildMerchantIncomeExportRows, buildMerchantReconciliationExportRows, buildMerchantSettlementExportRows } from '../../utils/merchantExportRows'
import { useMerchantAuthStore } from '../../stores/merchantAuth'
import { merchantCanWriteBusiness } from '../../utils/merchantSubscriptionState'
import { emptyMerchantFinanceSummary, normalizeMerchantFinanceSummary } from '../../utils/merchantAggregation'

const router = useRouter()
const authStore = useMerchantAuthStore()
const canWrite = computed(() => merchantCanWriteBusiness(authStore.merchant || {}))
const loading = ref(false)
const activeTab = ref('income')
const filterOpen = ref(['filters'])
const financeSummary = ref(emptyMerchantFinanceSummary())
const incomeOrders = ref([])
const exceptionOrders = ref([])
const refunds = ref([])
const stores = ref([])
const settlements = ref([])
const settlementSummary = ref({})
const pageSize = 20
const incomePage = ref(1)
const exceptionPage = ref(1)
const refundPage = ref(1)
const settlementPage = ref(1)
const incomeTotal = ref(0)
const exceptionTotal = ref(0)
const refundTotal = ref(0)
const settlementTotal = ref(0)
const filters = reactive({ dateRange: [], storeId: undefined, status: '', paymentChannel: '' })
const periodMode = ref('today')
const reconcilePeriod = ref('week')
const reconcileAnchorDate = ref('')
const reconcileExporting = ref(false)
const moduleLabels = { summary: '财务汇总', income: '收入明细', exception: '异常核对', refund: '退款售后', settlement: '结算记录', stores: '门店筛选' }
const moduleState = reactive(Object.fromEntries(Object.keys(moduleLabels).map((key) => [key, { loaded: false, error: '', at: '' }])))
const failedModules = computed(() => Object.entries(moduleState)
  .filter(([, state]) => state.error)
  .map(([key, state]) => ({
    key,
    title: state.loaded
      ? `${moduleLabels[key]}刷新失败，以下为上次成功数据（${state.at}），不是最新数据，请重试。`
      : `${moduleLabels[key]}加载失败，无法确认当前数据，请重试。`
  })))

const totalPaid = computed(() => financeSummary.value.paid_amount)
const totalReceivable = computed(() => financeSummary.value.receivable_amount)
const customerPendingAmount = computed(() => financeSummary.value.pending_customer_amount)
const unconfirmedAmount = computed(() => financeSummary.value.unconfirmed_amount)
const totalRefunded = computed(() => financeSummary.value.refund_amount)
const netIncome = computed(() => financeSummary.value.net_amount)
const refundRate = computed(() => financeSummary.value.refund_rate_percent)
const summaryItems = computed(() => [
  {
    label: '系统记录净额',
    value: moduleState.summary.loaded ? formatMoney(netIncome.value) : '—',
    hint: '系统确认交易 - 系统记录退款，非完整经营净收入',
    hero: true
  },
  {
    label: '系统确认交易',
    value: moduleState.summary.loaded ? formatMoney(totalPaid.value) : '—',
    hint: moduleState.summary.loaded ? `${financeSummary.value.paid_count} 笔已进入经营流水` : '汇总尚未成功加载'
  },
  {
    label: '应收金额',
    value: moduleState.summary.loaded ? formatMoney(totalReceivable.value) : '—',
    hint: '当前筛选内订单账面金额'
  },
  {
    label: '待顾客付款',
    value: moduleState.summary.loaded ? formatMoney(customerPendingAmount.value) : '—',
    hint: moduleState.summary.loaded ? `${financeSummary.value.pending_customer_count} 笔待支付/支付失败，不计入已确认收款` : '汇总尚未成功加载'
  },
  {
    label: '待确认收款',
    value: moduleState.summary.loaded ? formatMoney(unconfirmedAmount.value) : '—',
    hint: moduleState.summary.loaded ? `${financeSummary.value.unconfirmed_count} 笔顾客已标记付款，需核对到账` : '汇总尚未成功加载'
  },
  {
    label: '系统记录退款',
    value: moduleState.summary.loaded ? formatMoney(totalRefunded.value) : '—',
    hint: moduleState.summary.loaded ? `退款率 ${refundRate.value}%` : '汇总尚未成功加载'
  },
  {
    label: '异常核对',
    value: moduleState.summary.loaded ? `${financeSummary.value.exception_count} 笔` : '—',
    hint: !moduleState.summary.loaded ? '汇总尚未成功加载' : financeSummary.value.exception_count ? '待支付、待确认、退款或待结算需要复核' : '当前筛选范围无异常'
  },
  {
    label: '待结算净额',
    value: moduleState.settlement.loaded ? formatMoney(settlementSummary.value.pending_net_amount) : '—',
    hint: moduleState.settlement.loaded ? `${settlementSummary.value.pending_order_count || 0} 笔待结算订单 · 实付 ${formatMoney(settlementSummary.value.pending_order_amount)} · 退款 ${formatMoney(settlementSummary.value.pending_refund_amount)}` : '结算数据尚未成功加载'
  }
])
const reconcileShortcuts = computed(() => [
  {
    key: 'unconfirmed',
    label: '待确认收款',
    value: `${financeSummary.value.unconfirmed_count} 笔`,
    hint: financeSummary.value.unconfirmed_count ? `${formatMoney(unconfirmedAmount.value)} 需核对到账` : '当前无需核对收款',
    tone: financeSummary.value.unconfirmed_count ? 'warning' : 'muted',
    go: () => { activeTab.value = 'exception'; filters.status = 'payment_confirming' }
  },
  {
    key: 'refund',
    label: '退款/售后',
    value: `${financeSummary.value.refund_count} 条`,
    hint: financeSummary.value.refund_count ? `${formatMoney(totalRefunded.value)} 需核对原因` : '当前无退款记录',
    tone: financeSummary.value.refund_count ? 'warning' : 'muted',
    go: () => { activeTab.value = 'refund' }
  },
  {
    key: 'settlement',
    label: '待结算',
    value: `${financeSummary.value.pending_settlement_count} 笔`,
    hint: !moduleState.settlement.loaded ? '结算数据尚未成功加载' : moduleState.settlement.error ? `上次成功参考净额 ${formatMoney(settlementSummary.value?.pending_net_amount)}，不是最新数据` : `${formatMoney(settlementSummary.value?.pending_net_amount)} 参考净额`,
    tone: financeSummary.value.pending_settlement_count ? 'warning' : 'muted',
    go: () => { activeTab.value = 'settlement' }
  }
])
const reconcileBrief = computed(() => {
  if (!moduleState.summary.loaded) return { title: '财务汇总暂不可用', content: '汇总尚未成功加载，不能据此判断经营情况；请点击上方重试，成功后再查看简报。' }
  if (moduleState.summary.error) return { title: '当前查询失败，以下为上次成功数据', content: `财务汇总刷新失败，页面保留的是上次成功加载的数据（${moduleState.summary.at}），不是当前筛选条件下的最新经营结果；请重试成功后再查看简报。` }
  if (!canWrite.value) return { title: '财务记录仅供只读核对', content: '可查看历史系统记录、系统记录退款和对账状态；确认收款、退款处理及导出需续费后恢复。' }
  if (financeSummary.value.unconfirmed_count > 0) {
    return {
      title: `${financeSummary.value.unconfirmed_count} 笔订单等待确认收款`,
      content: `待确认金额 ${formatMoney(unconfirmedAmount.value)}。这些订单暂不计入系统记录净额，请先核对支付宝/微信到账，再到订单详情确认收款。`
    }
  }
  if (!financeSummary.value.paid_count) {
    return {
      title: '当前筛选范围暂无已支付扫码订单',
      content: '可以调整日期、门店或订单状态筛选；商家订阅费用不会计入本页，避免和顾客交易流水混淆。'
    }
  }
  if (refundRate.value >= 20) {
    return {
      title: `退款率 ${refundRate.value}% 偏高，建议优先复盘售后`,
      content: `当前筛选内 ${financeSummary.value.paid_count} 笔已支付订单，系统记录净额 ${formatMoney(netIncome.value)}，退款 ${formatMoney(totalRefunded.value)}。建议查看退款售后标签页定位原因。`
    }
  }
  if (moduleState.settlement.error || !moduleState.settlement.loaded) {
    return {
      title: moduleState.settlement.loaded ? '结算数据刷新失败，简报暂不下结论' : '结算汇总暂不可用，简报暂不下结论',
      content: moduleState.settlement.loaded
        ? `结算汇总刷新失败，页面保留的是上次成功数据（${moduleState.settlement.at}），不能据此判断当前待结算情况；请重试成功后再查看简报。`
        : '结算汇总尚未成功加载，不能据此判断待结算情况；请点击上方重试，成功后再查看简报。'
    }
  }
  if (financeSummary.value.pending_settlement_count > 0) {
    return {
      title: `${financeSummary.value.pending_settlement_count} 笔订单待进入结算`,
      content: `当前系统记录净额 ${formatMoney(netIncome.value)}，待结算净额 ${formatMoney(settlementSummary.value?.pending_net_amount)}。可导出账单后与平台结算记录核对。`
    }
  }
  return {
    title: `当前系统记录净额 ${formatMoney(netIncome.value)}，账面状态稳定`,
    content: `当前筛选内 ${financeSummary.value.paid_count} 笔已支付订单，退款率 ${refundRate.value}%；可直接导出 XLSX 留存或与平台结算单核对。`
  }
})

const financeParams = () => ({
  start_date: filters.dateRange?.[0] || '',
  end_date: filters.dateRange?.[1] || '',
  store_id: filters.storeId || '',
  status: filters.status || '',
  payment_channel: filters.paymentChannel || ''
})

const assertListPayload = (res) => {
  if (!Array.isArray(res.data?.list) || typeof res.data?.total !== 'number') throw new Error('响应格式异常')
}
const runModule = async (key, task) => {
  try {
    await task()
    moduleState[key].loaded = true
    moduleState[key].error = ''
    moduleState[key].at = new Date().toLocaleString('zh-CN', { hour12: false })
    return true
  } catch (error) {
    moduleState[key].error = error?.response?.status === 403 ? '权限不足' : '加载失败'
    return false
  }
}
const loadSummary = () => runModule('summary', async () => {
  const res = await fetchMerchantFinanceSummary(financeParams())
  if (!res.data?.summary || typeof res.data.summary !== 'object') throw new Error('响应格式异常')
  financeSummary.value = normalizeMerchantFinanceSummary(res.data.summary)
})
const loadStores = () => runModule('stores', async () => {
  const res = await fetchMerchantStores({ page: 1, page_size: 100 })
  assertListPayload(res)
  stores.value = res.data.list
})
const loadIncome = () => runModule('income', async () => {
  const res = await fetchMerchantFinanceOrders({ ...financeParams(), kind: 'income', page: incomePage.value, page_size: pageSize })
  assertListPayload(res)
  incomeOrders.value = res.data.list
  incomeTotal.value = res.data.total
})
const loadExceptions = () => runModule('exception', async () => {
  const res = await fetchMerchantFinanceOrders({ ...financeParams(), kind: 'exception', page: exceptionPage.value, page_size: pageSize })
  assertListPayload(res)
  exceptionOrders.value = res.data.list
  exceptionTotal.value = res.data.total
})
const loadRefunds = () => runModule('refund', async () => {
  const params = financeParams()
  const res = await fetchMerchantRefunds({ start_date: params.start_date, end_date: params.end_date, store_id: params.store_id, page: refundPage.value, page_size: pageSize })
  assertListPayload(res)
  refunds.value = res.data.list
  refundTotal.value = res.data.total
})
const settlementSummaryFields = ['pending_order_count', 'pending_order_amount', 'pending_refund_amount', 'pending_net_amount', 'settlement_count', 'pending_settlement_count', 'paid_settlement_count', 'paid_settlement_amount']
const assertSettlementSummary = (summary) => {
  if (!summary || typeof summary !== 'object' || Array.isArray(summary)
    || settlementSummaryFields.some((field) => typeof summary[field] !== 'number' || !Number.isFinite(summary[field]))) {
    throw new Error('结算汇总响应格式异常')
  }
}
const loadSettlements = () => runModule('settlement', async () => {
  const res = await fetchMerchantSettlements({ page: settlementPage.value, page_size: pageSize })
  assertListPayload(res)
  assertSettlementSummary(res.data.summary)
  settlements.value = res.data.list
  settlementTotal.value = res.data.total
  settlementSummary.value = res.data.summary
})
const moduleLoaders = { summary: loadSummary, stores: loadStores, income: loadIncome, exception: loadExceptions, refund: loadRefunds, settlement: loadSettlements }
const retryModule = (key) => moduleLoaders[key]?.()
const changePage = async (pageRef, page, loader) => {
  const previous = pageRef.value
  pageRef.value = page
  if (!(await loader())) pageRef.value = previous
}
const changeIncomePage = (page) => changePage(incomePage, page, loadIncome)
const changeExceptionPage = (page) => changePage(exceptionPage, page, loadExceptions)
const changeRefundPage = (page) => changePage(refundPage, page, loadRefunds)
const changeSettlementPage = (page) => changePage(settlementPage, page, loadSettlements)

const load = async () => {
  loading.value = true
  incomePage.value = 1
  exceptionPage.value = 1
  refundPage.value = 1
  settlementPage.value = 1
  try {
    await Promise.allSettled([loadSummary(), loadStores(), loadIncome(), loadExceptions(), loadRefunds(), loadSettlements()])
  } finally {
    loading.value = false
  }
}

const resetFilters = () => {
  filters.dateRange = []
  filters.storeId = undefined
  filters.status = ''
  filters.paymentChannel = ''
  load()
}

async function setTodayReconcile() {
  periodMode.value = 'today'
  applyPeriodMode()
  filters.status = ''
  await load()
  activeTab.value = financeSummary.value.unconfirmed_count ? 'exception' : 'income'
}

const applyPeriodMode = () => {
  const now = new Date()
  if (periodMode.value === 'all') {
    filters.dateRange = []
    return
  }
  if (periodMode.value === 'today') {
    const today = formatInputDate(now)
    filters.dateRange = [today, today]
    return
  }
  if (periodMode.value === 'week') {
    const day = now.getDay() || 7
    const start = new Date(now)
    start.setDate(now.getDate() - day + 1)
    filters.dateRange = [formatInputDate(start), formatInputDate(now)]
    return
  }
  if (periodMode.value === 'month') {
    const start = new Date(now.getFullYear(), now.getMonth(), 1)
    filters.dateRange = [formatInputDate(start), formatInputDate(now)]
  }
}

const isConfirmedPaid = (row) => Boolean(row?.paid_at) && Number(row.total_amount ?? row.amount ?? 0) > 0
const orderPaidAmount = (row) => Number(row.total_amount ?? row.amount ?? 0)
const netReceived = (row) => Math.max(orderPaidAmount(row) - Number(row.refunded_amount || 0), 0)
const centsToYuan = (value) => (Number(value || 0) / 100).toFixed(2)
const formatMoney = (value) => `¥${centsToYuan(value)}`
const formatDate = (value) => value ? new Date(value).toLocaleDateString('zh-CN') : '-'
const formatTime = (value) => value ? new Date(value).toLocaleString('zh-CN', { hour12: false }) : '-'
const formatInputDate = (value) => {
  const date = new Date(value)
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  return `${date.getFullYear()}-${month}-${day}`
}
const filterRangeLabel = computed(() => {
  const date = filters.dateRange?.length === 2 ? `${filters.dateRange[0]} 至 ${filters.dateRange[1]}` : '全部日期'
  const store = filters.storeId ? storeName(filters.storeId) : '全部门店'
  const channel = filters.paymentChannel ? channelLabel(filters.paymentChannel) : '全部渠道'
  const status = filters.status ? statusLabel(filters.status) : '全部状态'
  return `${date} / ${store} / ${channel} / ${status}`
})

const storeName = (id) => {
  const store = stores.value.find((item) => Number(item.id) === Number(id))
  return store?.name || '-'
}

const normalizedChannel = (channel) => {
  if (!channel) return 'other'
  if (String(channel).includes('merchant_qr')) return 'merchant_qr'
  if (String(channel).includes('alipay')) return 'alipay'
  if (String(channel).includes('wechat') || String(channel).includes('mock')) return 'mock_wechat'
  return 'other'
}

const channelLabel = (channel) => {
  const current = normalizedChannel(channel)
  if (current === 'merchant_qr') return '商家收款码'
  if (current === 'alipay') return '支付宝'
  if (current === 'mock_wechat') return '微信/模拟'
  return '其他'
}

const settlementLabel = (row) => {
  if (row.settlement_id && isConfirmedPaid(row)) return '已进结算'
  if (['accepted', 'completed'].includes(row.status) && isConfirmedPaid(row)) return '待结算'
  return '暂不可结算'
}

const settlementTagType = (row) => {
  if (row.settlement_id) return 'success'
  if (['accepted', 'completed'].includes(row.status)) return 'warning'
  return 'info'
}

const exceptionType = (row) => {
  if (row.status === 'payment_confirming') {
    return { label: '待确认收款', tag: 'warning', hint: '顾客已标记付款，请核对商家收款账户到账后再确认收款。' }
  }
  if (row.status === 'pending') {
    return { label: '待支付', tag: 'warning', hint: '未付款订单不计入已确认收款，顾客可继续支付，商家不要提前制作。' }
  }
  if (row.status === 'failed') {
    return { label: '支付失败', tag: 'danger', hint: '顾客可回到订单页重新支付，商家只需保留订单记录。' }
  }
  if (Number(row.refunded_amount || 0) > 0 || ['partial', 'full'].includes(row.refund_status)) {
    return { label: '退款核对', tag: 'warning', hint: '核对退款原因、退款金额和支付渠道到账状态。' }
  }
  if (['accepted', 'completed'].includes(row.status) && !row.settlement_id) {
    return { label: '待结算', tag: 'primary', hint: '订单已确认收款但未进入对账单，可在对账周期内归集。' }
  }
  return { label: '需核对', tag: 'info', hint: '请进入订单详情核对状态。' }
}

const statusLabel = (status) => ({
  pending: '待支付',
  submitted: '已提交',
  payment_confirming: '待确认收款',
  preparing: '处理中',
  received: '待接单',
  accepted: '已接单',
  completed: '已完成',
  closed: '已关闭',
  failed: '支付失败',
  refunded: '已退款'
}[status] || (status ? '未知状态' : '-'))

const refundStatusLabel = (status) => ({
  success: '已退款',
  processing: '退款处理中',
  pending: '待处理',
  failed: '退款失败'
}[status] || '未知状态')

const refundStatusType = (status) => ({
  success: 'success',
  processing: 'warning',
  pending: 'warning',
  failed: 'danger'
}[status] || 'info')

const statusType = (status) => ({
  pending: 'warning',
  submitted: 'primary',
  payment_confirming: 'warning',
  preparing: 'success',
  received: 'warning',
  accepted: 'primary',
  completed: 'success',
  closed: 'info',
  refunded: 'danger'
}[status] || 'info')

const exportIncomeXlsx = async () => {
  const params = financeParams()
  const scopeLabel = filterRangeLabel.value
  try {
    const summaryRes = await fetchMerchantFinanceSummary(params)
    if (!summaryRes.data?.summary || typeof summaryRes.data.summary !== 'object') throw new Error('响应格式异常')
    const fresh = normalizeMerchantFinanceSummary(summaryRes.data.summary)
    const exportOrders = []
    let exportPage = 1
    let exportTotal = 0
    do {
      const res = await fetchMerchantFinanceOrders({ ...params, kind: 'income', page: exportPage, page_size: 100 })
      assertListPayload(res)
      exportOrders.push(...res.data.list)
      exportTotal = res.data.total
      exportPage += 1
    } while (exportOrders.length < exportTotal)
    const rows = buildMerchantIncomeExportRows({
      summaryItems: [
        { label: '筛选范围', value: scopeLabel },
        { label: '应收金额', value: centsToYuan(fresh.receivable_amount) },
        { label: '待顾客付款', value: `${fresh.pending_customer_count} 笔 / ${centsToYuan(fresh.pending_customer_amount)}` },
        { label: '待确认收款', value: `${fresh.unconfirmed_count} 笔 / ${centsToYuan(fresh.unconfirmed_amount)}` },
        { label: '已确认收款订单数', value: `${fresh.paid_count} 笔` },
        { label: '已确认收款金额', value: centsToYuan(fresh.paid_amount) },
        { label: '系统记录退款', value: centsToYuan(fresh.refund_amount) },
        { label: '退款处理说明', value: '商家收款码订单的退款记录仅用于系统财务核对，真实退款需在支付宝、微信或线下收款账户执行。' },
        { label: '系统记录净额', value: centsToYuan(fresh.net_amount) },
        { label: '退款率', value: `${fresh.refund_rate_percent}%` },
        { label: '待结算订单', value: `${fresh.pending_settlement_count} 笔` },
        { label: '异常核对订单', value: `${fresh.exception_count} 笔` }
      ],
      details: exportOrders.map((row) => ({
        orderNo: row.order_no,
        storeName: row.store?.name || storeName(row.store_id),
        paymentChannel: channelLabel(row.payment_channel),
        paidAmount: centsToYuan(orderPaidAmount(row)),
        refundAmount: centsToYuan(row.refunded_amount),
        netIncome: centsToYuan(netReceived(row)),
        exceptionType: row.finance_exception ? exceptionType(row).label : '',
        settlementStatus: settlementLabel(row),
        orderStatus: statusLabel(row.status),
        paidAt: formatTime(row.paid_at || row.updated_at)
      }))
    })
    exportRowsToXlsx('商家财务收入明细.xlsx', '收入明细', rows)
    ElMessage.success(`收入导出完成，范围：${scopeLabel}`)
  } catch (error) {
    ElMessage.error(error?.response?.data?.message || '收入导出失败，未生成文件，请重试。')
  }
}

const refundIsManualRecord = (row) => Boolean(row.manual_record)
const refundSyncLabel = (row) => (refundIsManualRecord(row) ? '需人工核对' : '渠道已处理')
const refundSyncType = (row) => (refundIsManualRecord(row) ? 'warning' : 'success')
const refundSyncHint = (row) => {
  if (refundIsManualRecord(row)) return '系统已记账，实际退款请以收款账户为准'
  return '已调用支付渠道退款或返回渠道结果'
}

const exportSettlementXlsx = async () => {
  const [startDate, endDate] = filters.dateRange?.length === 2 ? filters.dateRange : ['', '']
  const storeSelected = Boolean(filters.storeId)
  try {
    const all = []
    let exportPage = 1
    let exportTotal = 0
    do {
      const res = await fetchMerchantSettlements({ page: exportPage, page_size: 100 })
      assertListPayload(res)
      all.push(...res.data.list)
      exportTotal = res.data.total
      exportPage += 1
    } while (all.length < exportTotal)
    const scoped = startDate && endDate
      ? all.filter((row) => row.settlement_period_start && row.settlement_period_end
        && String(row.settlement_period_start).slice(0, 10) <= endDate
        && String(row.settlement_period_end).slice(0, 10) >= startDate)
      : all
    exportRowsToXlsx(
      '商家结算记录.xlsx',
      '结算记录',
      buildMerchantSettlementExportRows(scoped, { centsToYuan, formatDate, formatTime })
    )
    const scopeText = startDate && endDate ? `结算周期与 ${startDate} 至 ${endDate} 重叠的记录` : '全部结算记录'
    if (storeSelected) ElMessage.warning(`结算记录无门店维度，本次导出未按门店筛选；导出范围：${scopeText}。`)
    else ElMessage.success(`结算导出完成，范围：${scopeText}。`)
  } catch (error) {
    ElMessage.error(error?.response?.data?.message || '结算导出失败，未生成文件，请重试。')
  }
}

const exportReconciliationXlsx = async () => {
  reconcileExporting.value = true
  try {
    const res = await fetchMerchantFinanceReconciliation({
      period: reconcilePeriod.value,
      anchor_date: reconcileAnchorDate.value || '',
      store_id: filters.storeId || ''
    })
    const summary = res.data.summary || {}
    const rows = buildMerchantReconciliationExportRows({ summary, centsToYuan })
    const periodLabel = summary.period === 'month' ? '月对账' : '周对账'
    exportRowsToXlsx(`商家财务${periodLabel}-${summary.start_date || ''}-${summary.end_date || ''}.xlsx`, '对账汇总', rows)
  } catch (error) {
    ElMessage.error(error?.response?.data?.message || '对账导出失败，未生成文件，请重试。')
  } finally {
    reconcileExporting.value = false
  }
}

onMounted(() => {
  reconcileAnchorDate.value = formatInputDate(new Date())
  applyPeriodMode()
  load()
})
</script>

<style scoped>
.finance-page {
  display: grid;
  gap: 16px;
}
.finance-page > * { min-width: 0; }
.finance-strip { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); border-radius: 12px; box-shadow: none; overflow: hidden; }
.finance-strip .summary-strip__item { padding: 16px 18px; }
.finance-strip .summary-strip__item + .summary-strip__item { border-left: 1px solid var(--border, #e2e8f0); }
.finance-strip .summary-strip__item:nth-child(4n+1) { border-left: 0; }
.finance-strip .summary-strip__item:nth-child(n+5) { border-top: 1px solid var(--border, #e2e8f0); }
.finance-strip .summary-strip__value { font-size: 20px; white-space: nowrap; }
.finance-strip .summary-strip__item--hero .summary-strip__value { font-size: 26px; }
.finance-table-wrap { overflow-x: auto; }
.finance-page :deep(.el-pagination) { justify-content: flex-end; margin-top: 16px; }
.finance-page :deep(.filter-collapse.el-collapse) { border-radius: 12px; box-shadow: none; }
.filter-note { margin: 0 0 12px; color: #64748b; font-size: 13px; line-height: 1.6; }
.filter-bar :deep(.el-date-editor) { width: min(360px, 100%); flex: none; }
.filter-bar :deep(.el-select) { width: min(220px, 100%); }

.reconcile-focus {
  display: grid;
  gap: 16px;
  padding: 20px;
  border: 1px solid var(--border, #e2e8f0);
  border-radius: 12px;
  background: #ffffff;
  box-shadow: none;
}

.focus-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 18px;
}

.focus-head strong,
.focus-head p {
  display: block;
}

.focus-head strong {
  color: #0f172a;
  font-size: 17px;
  line-height: 1.25;
}

.focus-head p {
  max-width: 860px;
  margin: 8px 0 0;
  color: #64748b;
  line-height: 1.65;
}

.focus-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  justify-content: flex-end;
}

.reconcile-export {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 18px;
  padding: 14px 16px;
  border: 1px solid #e2e8f0;
  border-radius: 12px;
  background: #f8fafc;
}

.reconcile-export__text strong {
  display: block;
  color: #0f2747;
  font-size: 14px;
}

.reconcile-export__text p {
  margin: 4px 0 0;
  color: #64748b;
  font-size: 13px;
  line-height: 1.6;
}

.reconcile-export__controls {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  justify-content: flex-end;
}

.reconcile-export__controls :deep(.el-select) { width: 110px; }
.reconcile-export__controls :deep(.el-date-editor) { width: 180px; }

.refund-ledger-alert {
  margin-bottom: 12px;
}

.settlement-ledger-alert {
  margin-bottom: 12px;
}

.refund-sync-cell {
  display: grid;
  gap: 5px;
}

.refund-sync-cell small {
  color: #64748b;
  line-height: 1.4;
}

@media (max-width: 1100px) {
  .finance-strip { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .finance-strip .summary-strip__item:nth-child(odd) { border-left: 0; }
  .finance-strip .summary-strip__item:nth-child(even) { border-left: 1px solid var(--border, #e2e8f0); }
  .finance-strip .summary-strip__item:nth-child(n+3) { border-top: 1px solid var(--border, #e2e8f0); }
}
@media (max-width: 560px) {
  .finance-strip { grid-template-columns: minmax(0, 1fr); }
  .finance-strip .summary-strip__item + .summary-strip__item { border-left: 0; border-top: 1px solid var(--border, #e2e8f0); }
}
@media (max-width: 1280px) {
  .focus-head {
    align-items: flex-start;
    flex-direction: column;
  }

  .focus-actions {
    justify-content: flex-start;
  }
}
</style>
