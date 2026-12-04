<template>
  <div class="finance-page">
    <nav class="page-crumb" aria-label="面包屑">
      <span>订单</span><i>/</i><span class="current">财务对账</span>
    </nav>
    <PageHero
      eyebrow="订单"
      title="财务对账"
      :description="canWrite ? '只处理顾客扫码点单经营流水，商家订阅费用不计入本页；应收、待付款、待确认、实收和退款口径与订单中心保持一致。' : '订阅到期后仅可只读核对历史营业额、退款和结算记录；确认收款、退款处理和数据导出需续费后恢复。'"
      compact
    >
      <template #actions>
        <el-button v-if="canWrite" plain @click="exportIncomeXlsx">导出收入 XLSX</el-button>
        <el-button v-if="canWrite" plain @click="exportSettlementXlsx">导出结算 XLSX</el-button>
        <el-button type="primary" :loading="loading" @click="load">刷新财务</el-button>
      </template>
    </PageHero>

    <section class="reconcile-focus">
      <div class="focus-head">
        <div>
          <span>RECONCILE WORKBENCH</span>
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
          <p>按周/月汇总实收、折扣、赠券、成功退款与净额（含每日明细）。业务流水，非计税凭证；仅本平台交易，不等于门店全部营收。</p>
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

      <div class="summary-strip">
        <div class="summary-strip__item summary-strip__item--hero">
          <span class="summary-strip__label">今日核账净实收</span>
          <strong class="summary-strip__value">{{ formatMoney(netIncome) }}</strong>
          <p class="summary-strip__hint">净实收；{{ financeSummary.unconfirmed_count }} 笔待确认收款</p>
        </div>
        <div class="summary-strip__item">
          <span class="summary-strip__label">异常核对</span>
          <strong class="summary-strip__value">{{ financeSummary.exception_count }} 笔</strong>
          <p class="summary-strip__hint">{{ financeSummary.exception_count ? '待支付、待确认、退款或待结算需要复核' : '当前筛选范围无异常' }}</p>
        </div>
        <div class="summary-strip__item">
          <span class="summary-strip__label">导出明细</span>
          <strong class="summary-strip__value">{{ financeSummary.paid_count }} 笔</strong>
          <p class="summary-strip__hint">导出当前筛选范围收入明细，便于每日留档</p>
        </div>
        <div class="summary-strip__item">
          <span class="summary-strip__label">结算参考</span>
          <strong class="summary-strip__value">{{ formatMoney(settlementSummary?.pending_net_amount) }}</strong>
          <p class="summary-strip__hint">{{ financeSummary.pending_settlement_count }} 笔订单待进入结算</p>
        </div>
      </div>

      <el-collapse class="filter-collapse">
        <el-collapse-item title="展开查看核账金额明细" name="metrics">
          <div class="summary-strip">
            <div v-for="item in primaryMetrics" :key="item.label" class="summary-strip__item">
              <span class="summary-strip__label">{{ item.label }}</span>
              <strong class="summary-strip__value">{{ item.value }}</strong>
              <p class="summary-strip__hint">{{ item.hint }}</p>
            </div>
          </div>
        </el-collapse-item>
      </el-collapse>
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

    <DataPanel title="结算进度" description="展示平台与商家之间的人工结算状态，不包含商家订阅 SaaS 费用。">
      <div class="summary-strip">
        <div class="summary-strip__item">
          <span class="summary-strip__label">待结算订单</span>
          <strong class="summary-strip__value">{{ settlementSummary.pending_order_count || 0 }} 笔</strong>
          <p class="summary-strip__hint">已接单/已完成但未生成结算单</p>
        </div>
        <div class="summary-strip__item">
          <span class="summary-strip__label">待结算实付</span>
          <strong class="summary-strip__value">{{ formatMoney(settlementSummary.pending_order_amount) }}</strong>
          <p class="summary-strip__hint">未归集订单的顾客实付金额</p>
        </div>
        <div class="summary-strip__item">
          <span class="summary-strip__label">待结算退款</span>
          <strong class="summary-strip__value">{{ formatMoney(settlementSummary.pending_refund_amount) }}</strong>
          <p class="summary-strip__hint">未归集订单中已发生的退款</p>
        </div>
        <div class="summary-strip__item">
          <span class="summary-strip__label">待结算净额</span>
          <strong class="summary-strip__value">{{ formatMoney(settlementSummary.pending_net_amount) }}</strong>
          <p class="summary-strip__hint">平台后续应结给商家的参考金额</p>
        </div>
      </div>
    </DataPanel>

    <DataPanel title="对账明细" description="收入、退款和结算记录集中查看，方便商家每天核账。">
      <el-tabs v-model="activeTab">
        <el-tab-pane label="收入明细" name="income">
          <el-table v-loading="loading" :data="incomeOrders">
            <template #empty>
              <el-empty description="暂无已支付扫码订单，调整日期或门店筛选后重试">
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
          <el-pagination background layout="prev, pager, next, total" :total="incomeTotal" :page-size="pageSize" :current-page="incomePage" @current-change="changeIncomePage" />
        </el-tab-pane>

        <el-tab-pane :label="`异常核对 ${financeSummary.exception_count}`" name="exception">
          <el-table v-loading="loading" :data="exceptionOrders">
            <template #empty>
              <el-empty description="当前筛选内暂无异常订单">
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
          <el-table v-loading="loading" :data="refunds">
            <template #empty>
              <el-empty description="暂无退款记录，产生退款后出现在这里">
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
            <el-table-column label="退款金额" width="120">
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
              <template #default="{ row }">{{ row.operator_role === 'admin' ? '平台后台' : '商家端' }}</template>
            </el-table-column>
            <el-table-column label="状态" width="100">
              <template #default="{ row }"><el-tag type="success">{{ row.status || 'success' }}</el-tag></template>
            </el-table-column>
            <el-table-column label="创建时间" min-width="170">
              <template #default="{ row }">{{ formatTime(row.created_at) }}</template>
            </el-table-column>
          </el-table>
          <el-pagination background layout="prev, pager, next, total" :total="refundTotal" :page-size="pageSize" :current-page="refundPage" @current-change="changeRefundPage" />
        </el-tab-pane>

        <el-tab-pane label="结算记录" name="settlement">
          <el-alert
            class="settlement-ledger-alert"
            type="info"
            show-icon
            :closable="false"
            title="结算单按净额核对：订单实付 - 已记录退款 = 净结算。商家收款码模式下，平台结算仅作对账参考。"
          />
          <el-table v-loading="loading" :data="settlements">
            <template #empty>
              <el-empty description="暂无结算单，平台生成结算单后出现在这里">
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
            <el-table-column label="净结算" width="130">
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
                <el-tag :type="row.status === 'paid' ? 'success' : 'warning'">{{ row.status === 'paid' ? '已付款' : '待付款' }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column label="付款时间" min-width="170">
              <template #default="{ row }">{{ formatTime(row.paid_at) }}</template>
            </el-table-column>
            <el-table-column prop="remark" label="备注/凭证" min-width="220" show-overflow-tooltip />
          </el-table>
          <el-pagination background layout="prev, pager, next, total" :total="settlementTotal" :page-size="pageSize" :current-page="settlementPage" @current-change="changeSettlementPage" />
        </el-tab-pane>
      </el-tabs>
    </DataPanel>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import {
  fetchMerchantFinanceOrders,
  fetchMerchantFinanceReconciliation,
  fetchMerchantFinanceSummary,
  fetchMerchantRefunds,
  fetchMerchantSettlements,
  fetchMerchantStores
} from '../../api/modules'
import DataPanel from '../../components/design/DataPanel.vue'
import PageHero from '../../components/design/PageHero.vue'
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

const totalPaid = computed(() => financeSummary.value.paid_amount)
const totalReceivable = computed(() => financeSummary.value.receivable_amount)
const customerPendingAmount = computed(() => financeSummary.value.pending_customer_amount)
const unconfirmedAmount = computed(() => financeSummary.value.unconfirmed_amount)
const totalRefunded = computed(() => financeSummary.value.refund_amount)
const netIncome = computed(() => financeSummary.value.net_amount)
const refundRate = computed(() => financeSummary.value.refund_rate_percent)
const primaryMetrics = computed(() => [
  {
    label: '应收金额',
    value: formatMoney(totalReceivable.value),
    hint: '当前筛选内订单账面金额',
    tone: 'primary'
  },
  {
    label: '待顾客付款',
    value: formatMoney(customerPendingAmount.value),
    hint: `${financeSummary.value.pending_customer_count} 笔待支付/支付失败，不计入实收`,
    tone: financeSummary.value.pending_customer_count ? 'warning' : 'muted'
  },
  {
    label: '待确认收款',
    value: formatMoney(unconfirmedAmount.value),
    hint: `${financeSummary.value.unconfirmed_count} 笔顾客已标记付款，需核对到账`,
    tone: financeSummary.value.unconfirmed_count ? 'warning' : 'muted'
  },
  {
    label: '已确认实收',
    value: formatMoney(totalPaid.value),
    hint: `${financeSummary.value.paid_count} 笔已进入经营流水`,
    tone: 'success'
  },
  {
    label: '退款金额',
    value: formatMoney(totalRefunded.value),
    hint: `退款率 ${refundRate.value}%`,
    tone: totalRefunded.value ? 'warning' : 'muted'
  },
  {
    label: '净实收',
    value: formatMoney(netIncome.value),
    hint: '确认实收 - 已记录退款',
    tone: 'success'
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
    hint: `${formatMoney(settlementSummary.value?.pending_net_amount)} 参考净额`,
    tone: financeSummary.value.pending_settlement_count ? 'warning' : 'muted',
    go: () => { activeTab.value = 'settlement' }
  }
])
const reconcileBrief = computed(() => {
  if (!canWrite.value) return { title: '财务记录仅供只读核对', content: '可查看历史营业额、退款和结算状态；确认收款、退款处理及导出需续费后恢复。' }
  if (financeSummary.value.unconfirmed_count > 0) {
    return {
      title: `${financeSummary.value.unconfirmed_count} 笔订单等待确认收款`,
      content: `待确认金额 ${formatMoney(unconfirmedAmount.value)}。这些订单暂不计入经营净收入，请先核对支付宝/微信到账，再到订单详情确认收款。`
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
      content: `当前筛选内 ${financeSummary.value.paid_count} 笔已支付订单，净收入 ${formatMoney(netIncome.value)}，退款 ${formatMoney(totalRefunded.value)}。建议查看退款售后标签页定位原因。`
    }
  }
  if (financeSummary.value.pending_settlement_count > 0) {
    return {
      title: `${financeSummary.value.pending_settlement_count} 笔订单待进入结算`,
      content: `当前净收入 ${formatMoney(netIncome.value)}，待结算净额 ${formatMoney(settlementSummary.value?.pending_net_amount)}。可导出账单后与平台结算记录核对。`
    }
  }
  return {
    title: `当前净收入 ${formatMoney(netIncome.value)}，账面状态稳定`,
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

const loadIncome = async () => {
  const res = await fetchMerchantFinanceOrders({ ...financeParams(), kind: 'income', page: incomePage.value, page_size: pageSize })
  incomeOrders.value = res.data.list || []
  incomeTotal.value = res.data.total || 0
}
const loadExceptions = async () => {
  const res = await fetchMerchantFinanceOrders({ ...financeParams(), kind: 'exception', page: exceptionPage.value, page_size: pageSize })
  exceptionOrders.value = res.data.list || []
  exceptionTotal.value = res.data.total || 0
}
const loadRefunds = async () => {
  const params = financeParams()
  const res = await fetchMerchantRefunds({ start_date: params.start_date, end_date: params.end_date, store_id: params.store_id, page: refundPage.value, page_size: pageSize })
  refunds.value = res.data.list || []
  refundTotal.value = res.data.total || 0
}
const loadSettlements = async () => {
  const res = await fetchMerchantSettlements({ page: settlementPage.value, page_size: pageSize })
  settlements.value = res.data.list || []
  settlementTotal.value = res.data.total || 0
  settlementSummary.value = res.data.summary || {}
}
const changeIncomePage = async (page) => { incomePage.value = page; await loadIncome() }
const changeExceptionPage = async (page) => { exceptionPage.value = page; await loadExceptions() }
const changeRefundPage = async (page) => { refundPage.value = page; await loadRefunds() }
const changeSettlementPage = async (page) => { settlementPage.value = page; await loadSettlements() }

const load = async () => {
  loading.value = true
  incomePage.value = 1
  exceptionPage.value = 1
  refundPage.value = 1
  settlementPage.value = 1
  try {
    const [summaryRes, storesRes] = await Promise.all([
      fetchMerchantFinanceSummary(financeParams()),
      fetchMerchantStores({ page: 1, page_size: 100 })
    ])
    financeSummary.value = normalizeMerchantFinanceSummary(summaryRes.data.summary)
    stores.value = storesRes.data.list || []
    await Promise.all([loadIncome(), loadExceptions(), loadRefunds(), loadSettlements()])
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
    return { label: '待支付', tag: 'warning', hint: '未付款订单不计入实收，顾客可继续支付，商家不要提前制作。' }
  }
  if (row.status === 'failed') {
    return { label: '支付失败', tag: 'danger', hint: '顾客可回到订单页重新支付，商家只需保留订单记录。' }
  }
  if (Number(row.refunded_amount || 0) > 0 || ['partial', 'full'].includes(row.refund_status)) {
    return { label: '退款核对', tag: 'warning', hint: '核对退款原因、退款金额和支付渠道到账状态。' }
  }
  if (['accepted', 'completed'].includes(row.status) && !row.settlement_id) {
    return { label: '待结算', tag: 'primary', hint: '订单已形成实收但未进入结算单，可在结算周期内归集。' }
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
  refunded: '已退款'
}[status] || status || '-')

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
  const exportOrders = []
  let exportPage = 1
  let exportTotal = 0
  do {
    const res = await fetchMerchantFinanceOrders({ ...financeParams(), kind: 'income', page: exportPage, page_size: 100 })
    exportOrders.push(...(res.data.list || []))
    exportTotal = res.data.total || 0
    exportPage += 1
  } while (exportOrders.length < exportTotal)
  const rows = buildMerchantIncomeExportRows({
    summaryItems: [
      { label: '筛选范围', value: filterRangeLabel.value },
      { label: '应收金额', value: centsToYuan(totalReceivable.value) },
      { label: '待顾客付款', value: `${financeSummary.value.pending_customer_count} 笔 / ${centsToYuan(customerPendingAmount.value)}` },
      { label: '待确认收款', value: `${financeSummary.value.unconfirmed_count} 笔 / ${centsToYuan(unconfirmedAmount.value)}` },
      { label: '已确认收款订单数', value: `${financeSummary.value.paid_count} 笔` },
      { label: '已确认收款金额', value: centsToYuan(totalPaid.value) },
      { label: '退款金额', value: centsToYuan(totalRefunded.value) },
      { label: '退款处理说明', value: '商家收款码订单的退款记录仅用于系统财务核对，真实退款需在支付宝、微信或线下收款账户执行。' },
      { label: '经营净收入', value: centsToYuan(netIncome.value) },
      { label: '退款率', value: `${refundRate.value}%` },
      { label: '待结算订单', value: `${financeSummary.value.pending_settlement_count} 笔` },
      { label: '异常核对订单', value: `${financeSummary.value.exception_count} 笔` }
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
}

const refundIsManualRecord = (row) => Boolean(row.manual_record)
const refundSyncLabel = (row) => (refundIsManualRecord(row) ? '需人工核对' : '渠道已处理')
const refundSyncType = (row) => (refundIsManualRecord(row) ? 'warning' : 'success')
const refundSyncHint = (row) => {
  if (refundIsManualRecord(row)) return '系统已记账，实际退款请以收款账户为准'
  return '已调用支付渠道退款或返回渠道结果'
}

const exportSettlementXlsx = async () => {
  const exportSettlements = []
  let exportPage = 1
  let exportTotal = 0
  do {
    const res = await fetchMerchantSettlements({ page: exportPage, page_size: 100 })
    exportSettlements.push(...(res.data.list || []))
    exportTotal = res.data.total || 0
    exportPage += 1
  } while (exportSettlements.length < exportTotal)
  exportRowsToXlsx(
    '商家结算记录.xlsx',
    '结算记录',
    buildMerchantSettlementExportRows(exportSettlements, { centsToYuan, formatDate, formatTime })
  )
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
.page-crumb { display: flex; gap: 8px; align-items: center; color: #94a3b8; font-size: 12px; }
.page-crumb i { font-style: normal; color: #cbd5e1; }
.page-crumb .current { color: #0f172a; font-weight: 600; }
.filter-note { margin: 0 0 12px; color: #64748b; font-size: 13px; line-height: 1.6; }
.filter-bar :deep(.el-date-editor) { width: 360px; flex: none; }

.reconcile-focus {
  display: grid;
  gap: 16px;
  padding: 20px;
  border: 1px solid #dbeafe;
  border-radius: 16px;
  background: #ffffff;
}

.focus-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 18px;
}

.focus-head span,
.focus-head strong,
.focus-head p {
  display: block;
}

.focus-head span {
  color: #2563eb;
  font-size: 12px;
  font-weight: 600;
}

.focus-head strong {
  margin-top: 6px;
  color: #0f2747;
  font-size: 20px;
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
