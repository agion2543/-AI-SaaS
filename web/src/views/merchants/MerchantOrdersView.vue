<template>
  <div class="orders-page">
    <PageHeader :description="canWrite ? (pageActions.isStaff ? '顾客扫码点单订单 · 接单与确认收款' : '顾客扫码点单订单 · 接单、确认收款与售后处理') : '订阅到期，仅查看历史扫码点单订单'">
      <template #actions>
        <el-button v-if="pageActions.orders.financeEntry" plain @click="router.push('/merchant/finance')">财务对账</el-button>
        <el-button plain @click="router.push('/merchant/orders?quick=pay_issue')">支付异常</el-button>
        <el-button type="primary" :loading="loading" @click="reload">刷新</el-button>
      </template>
    </PageHeader>

    <section class="orders-strip" aria-label="订单汇总">
      <div class="strip-main">
        <span>当前结果</span>
        <strong>{{ hasLoadedForQuery ? total : '—' }}</strong>
        <small>符合当前筛选条件的扫码点单订单</small>
      </div>
      <div class="strip-metrics">
        <div><span>本页待确认收款</span><strong>{{ hasLoadedForQuery ? formatMoney(pageConfirmingAmount) : '—' }}</strong><small>顾客已标记付款，需核对到账</small></div>
        <div><span>本页确认后净额</span><strong>{{ hasLoadedForQuery ? formatMoney(pageNetReceived) : '—' }}</strong><small>已确认收款扣除已记录退款</small></div>
        <div><span>本页应收</span><strong>{{ hasLoadedForQuery ? formatMoney(pageReceivableAmount) : '—' }}</strong><small>含待付款和待确认，不等于到账</small></div>
        <div><span>本页待顾客付款</span><strong>{{ hasLoadedForQuery ? formatMoney(pagePendingPayAmount) : '—' }}</strong><small>待支付、支付失败不计入已确认收款</small></div>
      </div>
    </section>

    <section v-if="canWrite && hasLoadedForQuery && orderNotice.visible" class="order-notice" :class="orderNotice.tone">
      <div>
        <span>{{ orderNotice.label }}</span>
        <strong>{{ orderNotice.title }}</strong>
        <p>{{ orderNotice.text }}</p>
      </div>
      <el-button type="primary" @click="orderNotice.go">{{ orderNotice.button }}</el-button>
    </section>

    <section class="refresh-strip">
      <div>
        <span>自动刷新</span>
        <strong>{{ autoRefreshText }}</strong>
        <p>订单中心会定时同步新订单、待确认收款和支付异常，适合门店营业时常开。</p>
      </div>
      <div class="refresh-actions">
        <el-switch
          v-model="autoRefreshEnabled"
          active-text="开启"
          inactive-text="暂停"
          @change="toggleAutoRefresh"
        />
        <el-button text type="primary" :loading="loading" @click="loadOrders()">立即同步</el-button>
      </div>
    </section>

    <el-alert v-if="loadError" class="order-load-alert" type="error" show-icon :closable="false" :title="loadError">
      <el-button size="small" type="primary" plain :loading="loading" @click="loadOrders()">重试</el-button>
    </el-alert>
    <el-alert v-if="storesError" class="order-load-alert" type="warning" show-icon :closable="false" :title="storesError">
      <el-button size="small" plain @click="loadStores">重试加载门店</el-button>
    </el-alert>

    <DataPanel
      eyebrow="订单"
      title="订单列表"
      description="按状态、订单号、手机号、商品和门店筛选；金额区分应收、待确认与退款后净额。"
    >
      <div class="status-tabs">
        <button
          v-for="item in statusTabs"
          :key="item.value"
          type="button"
          :class="{ active: filters.status === item.value }"
          @click="setStatus(item.value)"
        >
          <span>{{ item.label }}</span>
          <strong>{{ hasLoadedForQuery ? item.count : '—' }}</strong>
        </button>
      </div>

      <p class="count-scope-note">{{ ORDER_COUNT_SCOPE_NOTE }}</p>

      <el-collapse class="workflow-more">
        <el-collapse-item title="展开快捷筛选和交班提示" name="quick">
          <div class="quick-workbench">
            <button
              v-for="item in quickModes"
              :key="item.value"
              type="button"
              :class="['quick-card', item.tone, { active: activeQuickMode === item.value }]"
              @click="setQuickMode(item.value)"
            >
              <span>{{ item.label }}</span>
              <strong>{{ hasLoadedForQuery ? item.count : '—' }}</strong>
              <small>{{ item.hint }}</small>
            </button>
          </div>

          <div class="handoff-strip">
            <div>
              <span>今日处理顺序</span>
              <strong>{{ handoffSummary.title }}</strong>
              <p>{{ handoffSummary.text }}</p>
            </div>
            <el-button type="primary" plain @click="setQuickMode(handoffSummary.quick)">
              {{ handoffSummary.button }}
            </el-button>
          </div>
        </el-collapse-item>
      </el-collapse>

      <div class="filter-row">
        <el-input
          v-model="filters.keyword"
          clearable
          placeholder="搜索订单号、顾客手机号、商品"
          class="keyword-input"
          @keyup.enter="reload"
        />
        <el-button type="primary" @click="reload">查询</el-button>
        <el-button @click="resetFilters">重置</el-button>
      </div>

      <el-collapse class="filter-more">
        <el-collapse-item title="更多筛选：门店与状态" name="more">
          <div class="filter-row">
            <el-select v-model="filters.store_id" clearable placeholder="全部门店" class="filter-item" @change="reload">
              <el-option v-for="store in stores" :key="store.id" :label="store.name" :value="store.id" />
            </el-select>
            <el-select v-model="filters.status" clearable placeholder="全部状态" class="filter-item" @change="reload">
              <el-option label="待支付" value="pending" />
              <el-option label="已提交" value="submitted" />
              <el-option label="待确认收款" value="payment_confirming" />
              <el-option label="处理中" value="preparing" />
              <el-option label="待接单" value="received" />
              <el-option label="已接单" value="accepted" />
              <el-option label="已完成" value="completed" />
              <el-option label="已关闭" value="closed" />
              <el-option label="支付失败" value="failed" />
            </el-select>
          </div>
        </el-collapse-item>
      </el-collapse>

      <el-alert
        class="order-tip"
        :type="workflowNotice.type"
        show-icon
        :closable="false"
        :title="workflowNotice.title"
      />

      <div v-if="canWrite && selectedRows.length" class="batch-strip">
        <div class="batch-summary">
          <span>已选择 {{ selectedRows.length }} 笔订单</span>
          <strong>待处理 {{ selectedReceivedRows.length }} 笔 · 处理中 {{ selectedAcceptedRows.length }} 笔</strong>
          <small>适合高峰期按核对码连续处理，支付异常订单建议先进入详情核对。</small>
        </div>
        <div class="batch-actions">
          <el-button type="primary" :disabled="!selectedReceivedRows.length" :loading="batchSaving" @click="batchAccept">
            批量接单
          </el-button>
          <el-button type="success" :disabled="!selectedAcceptedRows.length" :loading="batchSaving" @click="batchComplete">
            批量完成
          </el-button>
          <el-button plain @click="batchPrint">批量打印</el-button>
          <el-button text @click="clearSelection">清空</el-button>
        </div>
      </div>

      <div class="orders-table-wrap">
      <el-table
        ref="tableRef"
        class="orders-table"
        v-loading="loading"
        :data="displayOrders"
        :row-class-name="orderRowClass"
        :empty-text="emptyText"
        @selection-change="handleSelectionChange"
      >
        <template #empty>
          <el-empty v-if="loadError && !hasLoadedForQuery" description="订单加载失败，无法确认当前是否有订单">
            <el-button type="primary" plain :loading="loading" @click="loadOrders()">重试</el-button>
          </el-empty>
          <el-empty v-else-if="hasLoadedForQuery" :description="emptyText">
            <el-button type="primary" plain @click="resetFilters">清空筛选</el-button>
          </el-empty>
          <el-empty v-else :description="emptyText" />
        </template>
        <el-table-column v-if="canWrite" type="selection" width="42" fixed="left" />
        <el-table-column label="订单 / 核对码" min-width="170">
          <template #default="{ row }">
            <div class="order-main">
              <el-link type="primary" @click="goDetail(row)">{{ row.order_no }}</el-link>
              <el-tag v-if="Number(row.table_no) > 0" size="small" type="warning" effect="plain">{{ row.table_label || `${row.table_no}号桌` }}</el-tag>
              <div class="pickup-code" :class="{ urgent: ['submitted', 'payment_confirming', 'received'].includes(row.status) }">核对码 {{ pickupCode(row) }}</div>
              <small>{{ formatTime(row.created_at) }}</small>
              <small v-if="isActionableOrder(row)" :class="['wait-time', { urgent: orderWaitMinutes(row) >= 10 }]">
                {{ actionAgeLabel(row) }} {{ waitText(row) }}
              </small>
            </div>
          </template>
        </el-table-column>
        <el-table-column label="门店 / 顾客" min-width="130">
          <template #default="{ row }">
            <div class="store-cell">
              <strong>{{ row.store?.name || '-' }}</strong>
              <div class="phone-line">
                <span>{{ row.customer_phone || '未留手机号' }}</span>
                <el-button v-if="row.customer_phone" size="small" text type="primary" @click="goDetail(row)">
                  查看详情联系
                </el-button>
              </div>
            </div>
          </template>
        </el-table-column>
        <el-table-column label="商品明细" min-width="170">
          <template #default="{ row }">
            <div class="items-preview">
              <strong class="items-count">共 {{ itemQuantity(row) }} 件</strong>
              <div v-for="item in row.items?.slice(0, 3) || []" :key="`${row.id}-${item.product_id}-${item.name}`">
                {{ item.name }} x {{ item.quantity }}
              </div>
              <span v-if="(row.items?.length || 0) > 3" class="muted">还有 {{ row.items.length - 3 }} 项</span>
              <span v-if="!(row.items || []).length" class="muted">暂无商品明细</span>
            </div>
          </template>
        </el-table-column>
        <el-table-column label="备注" width="80">
          <template #default="{ row }">
            <div class="notes-cell">
              <el-button v-if="row.has_customer_note" size="small" text type="primary" @click="goDetail(row)">顾客备注</el-button>
              <el-button v-if="row.has_merchant_note" size="small" text type="primary" @click="goDetail(row)">内部备注</el-button>
              <span v-if="!row.has_customer_note && !row.has_merchant_note" class="customer-note">无备注</span>
            </div>
          </template>
        </el-table-column>
        <el-table-column label="金额 / 收款" width="165">
          <template #default="{ row }">
            <div class="money-cell">
              <span>应收 {{ formatMoney(receivableAmount(row)) }}</span>
              <strong :class="['ledger-title', paymentLedgerTone(row)]">{{ paymentLedgerTitle(row) }}</strong>
              <small>{{ paymentLedgerHint(row) }}</small>
              <small v-if="Number(row.refunded_amount || 0) > 0">已退 {{ formatMoney(row.refunded_amount) }}</small>
              <span class="net-amount">退款后净额 {{ formatMoney(netReceived(row)) }}</span>
              <small>{{ netAmountHint(row) }}</small>
            </div>
          </template>
        </el-table-column>
        <el-table-column label="状态 / 售后" width="110">
          <template #default="{ row }">
            <div class="status-cell">
              <el-tag :type="statusType(row.status)" effect="plain">{{ statusLabel(row.status) }}</el-tag>
              <el-tag size="small" :type="refundType(row.refund_status)" effect="plain">
                {{ refundLabel(row.refund_status) }}
              </el-tag>
              <small v-if="Number(row.refunded_amount || 0) > 0" class="risk-text">需核对退款</small>
            </div>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="180" fixed="right">
          <template #default="{ row }">
            <div class="action-row">
              <el-button size="small" @click="goDetail(row)">详情</el-button>
              <el-button v-if="['pending', 'failed'].includes(row.status)" size="small" type="warning" plain @click="goDetail(row)">核对支付</el-button>
              <el-button v-if="canWrite && row.status === 'payment_confirming'" size="small" type="warning" :loading="confirmingPaymentIds.has(row.id)" :disabled="confirmingPaymentIds.has(row.id)" @click="confirmPayment(row)">确认收款</el-button>
              <el-button v-if="canWrite && ['submitted', 'received'].includes(row.status)" size="small" type="primary" @click="acceptAndPrint(row)">接单并打印</el-button>
              <el-button v-if="canWrite && ['preparing', 'accepted'].includes(row.status)" size="small" type="success" @click="complete(row)">完成</el-button>
              <el-button v-if="pageActions.orders.afterSalesEntry && hasRefundRisk(row)" size="small" type="warning" plain @click="goDetail(row)">售后</el-button>
              <el-popconfirm
                v-if="pageActions.orders.closeOrder && canClose(row)"
                title="确认关闭这笔订单吗？关闭后不再计入待接单。"
                confirm-button-text="关闭"
                cancel-button-text="取消"
                @confirm="close(row)"
              >
                <template #reference>
                  <el-button size="small" type="danger" plain>关闭</el-button>
                </template>
              </el-popconfirm>
              <el-button v-if="pageActions.orders.noteEdit" size="small" @click="openNote(row)">备注</el-button>
              <el-button size="small" plain @click="printReceipt(row)">打印</el-button>
            </div>
          </template>
        </el-table-column>
      </el-table>
      </div>

      <div v-if="hasLoadedForQuery" class="orders-pagination">
        <el-pagination
          background
          layout="total, prev, pager, next"
          :total="total"
          :page-size="pageSize"
          :current-page="page"
          @current-change="changePage"
        />
      </div>
    </DataPanel>

    <section v-if="hasLoadedForQuery" class="cashier-handoff">
      <div class="handoff-main">
        <span>收银交接</span>
        <strong>{{ cashierHandoff.title }}</strong>
        <p>{{ cashierHandoff.text }}</p>
      </div>
      <div class="handoff-ledger">
        <article v-for="item in cashierCards" :key="item.label" :class="item.tone">
          <span>{{ item.label }}</span>
          <strong>{{ item.value }}</strong>
          <small>{{ item.hint }}</small>
        </article>
      </div>
      <div class="handoff-actions">
        <el-button type="primary" @click="setQuickMode(cashierHandoff.quick)">{{ cashierHandoff.button }}</el-button>
        <el-button v-if="pageActions.orders.financeEntry" plain @click="router.push('/merchant/finance')">去财务对账</el-button>
      </div>
    </section>

    <section v-if="canWrite && hasLoadedForQuery && urgentQueue.length" class="queue-board">
      <div class="queue-head">
        <div>
          <span>待办</span>
          <strong>营业待办队列</strong>
          <p>按确认收款、待处理、处理中、售后顺序排前 {{ urgentQueue.length }} 笔，适合营业高峰快速处理。</p>
        </div>
        <el-button plain type="primary" @click="setQuickMode(handoffSummary.quick)">查看当前优先项</el-button>
      </div>
      <div class="queue-list">
        <article v-for="row in urgentQueue" :key="`queue-${row.id}`" :class="queueTone(row)">
          <div class="queue-main">
            <span>{{ queueLabel(row) }}</span>
            <strong>{{ pickupCode(row) }} · {{ formatMoney(receivableAmount(row)) }}</strong>
            <p>{{ row.store?.name || '-' }} · {{ itemQuantity(row) }} 件 · {{ row.has_customer_note ? '顾客有备注，详情查看' : '无顾客备注' }}</p>
          </div>
          <div class="queue-actions">
            <el-button v-if="canWrite && row.status === 'payment_confirming'" size="small" type="warning" :loading="confirmingPaymentIds.has(row.id)" :disabled="confirmingPaymentIds.has(row.id)" @click="confirmPayment(row)">确认收款</el-button>
            <el-button v-if="canWrite && ['submitted', 'received'].includes(row.status)" size="small" type="primary" @click="acceptAndPrint(row)">接单打印</el-button>
            <el-button v-if="canWrite && ['preparing', 'accepted'].includes(row.status)" size="small" type="success" @click="complete(row)">完成</el-button>
            <el-button size="small" plain @click="goDetail(row)">详情</el-button>
          </div>
        </article>
      </div>
    </section>


    <el-dialog v-model="noteDialogVisible" title="订单内部备注" width="min(520px, calc(100vw - 32px))">
      <el-input
        v-model="noteForm.merchant_note"
        type="textarea"
        :rows="4"
        maxlength="500"
        show-word-limit
        placeholder="可记录顾客偏好、异常情况、履约提醒等，仅商家端可见。"
      />
      <template #footer>
        <el-button @click="noteDialogVisible = false">取消</el-button>
        <el-button type="primary" @click="saveNote">保存备注</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { useMerchantAuthStore } from '../../stores/merchantAuth'
import { merchantCanWriteBusiness, merchantRoleFromToken } from '../../utils/merchantSubscriptionState'
import { ORDER_COUNT_SCOPE_NOTE } from '../../utils/merchantPcCountScope'
import { merchantPcActionVisibility } from '../../utils/merchantStaff'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  acceptMerchantOrder,
  closeMerchantOrder,
  confirmMerchantOrderPayment,
  completeMerchantOrder,
  fetchMerchantOrders,
  fetchMerchantOrderDetail,
  fetchMerchantStores,
  updateMerchantOrderNote
} from '../../api/modules'
import DataPanel from '../../components/design/DataPanel.vue'
import PageHeader from '../../components/design/PageHeader.vue'
import {
  mergeMerchantOrderRouteState,
  normalizeMerchantOrderRouteState,
  shouldReloadOrdersForQuickModeChange
} from '../../utils/merchantOrderRouteState'
import { orderReceiptPrintability, printStoreOrderReceipt } from '../../utils/orderReceipt'
import { createLatestRequestGuard } from '../../utils/latestRequest'

const route = useRoute()
const router = useRouter()
const authStore = useMerchantAuthStore()
const canWrite = computed(() => merchantCanWriteBusiness(authStore.merchant || {}))
const pageActions = computed(() => merchantPcActionVisibility(merchantRoleFromToken(authStore.token), canWrite.value))
const initialOrderRouteState = normalizeMerchantOrderRouteState(route.query)
const orders = ref([])
const stores = ref([])
const total = ref(0)
const page = ref(1)
const pageSize = 10
const loading = ref(false)
const confirmingPaymentIds = ref(new Set())
const tableRef = ref(null)
const selectedRows = ref([])
const noteDialogVisible = ref(false)
const editingOrderId = ref(null)
const noteForm = reactive({ merchant_note: '' })
const filters = reactive({ keyword: '', status: initialOrderRouteState.status, store_id: undefined })
const activeQuickMode = ref(initialOrderRouteState.quick)
const autoRefreshEnabled = ref(true)
const lastRefreshAt = ref('')
const previousActionCount = ref(null)
const hasLoaded = ref(false)
const loadError = ref('')
const storesError = ref('')
const lastSuccessQueryKey = ref('')
let refreshTimer = null
const ordersLoadGuard = createLatestRequestGuard()
const storesLoadGuard = createLatestRequestGuard()
const refreshIntervalMs = 20000

const pageReceivableAmount = computed(() => orders.value.reduce((sum, item) => sum + receivableAmount(item), 0))
const pagePendingPayAmount = computed(() => orders.value
  .filter((item) => ['pending', 'failed'].includes(item.status))
  .reduce((sum, item) => sum + receivableAmount(item), 0))
const pageConfirmingAmount = computed(() => orders.value
  .filter((item) => item.status === 'payment_confirming')
  .reduce((sum, item) => sum + receivableAmount(item), 0))
const pageNetReceived = computed(() => orders.value.reduce((sum, item) => sum + netReceived(item), 0))
const pageRefundAmount = computed(() => orders.value.reduce((sum, item) => sum + Number(item.refunded_amount || 0), 0))
const pageStatusCount = computed(() => orders.value.reduce((acc, item) => {
  acc[item.status] = (acc[item.status] || 0) + 1
  return acc
}, { pending: 0, failed: 0, submitted: 0, payment_confirming: 0, preparing: 0, received: 0, accepted: 0, completed: 0, closed: 0 }))
const pageRefundCount = computed(() => orders.value.filter((item) => hasRefundRisk(item)).length)
const pageNoteCount = computed(() => orders.value.filter((item) => Boolean(item.has_customer_note)).length)
const pagePaymentIssueCount = computed(() => orders.value.filter((item) => ['pending', 'failed'].includes(item.status)).length)
const overdueActionRows = computed(() => orders.value.filter((item) => isActionableOrder(item) && orderWaitMinutes(item) >= 10))
const urgentQueue = computed(() => priorityOrders.value
  .filter((item) => ['payment_confirming', 'submitted', 'received', 'preparing', 'accepted'].includes(item.status) || hasRefundRisk(item))
  .slice(0, 4))
const orderNotice = computed(() => {
  if (pageStatusCount.value.payment_confirming > 0) {
    return {
      visible: true,
      tone: 'warning',
      label: '优先处理',
      title: `${pageStatusCount.value.payment_confirming} 笔订单待确认收款`,
      text: '顾客已标记付款，确认到账后才会计入确认后净额。建议先处理这些订单。',
      button: '只看确认收款',
      go: () => setStatus('payment_confirming')
    }
  }
  const waitingCount = (pageStatusCount.value.submitted || 0) + (pageStatusCount.value.received || 0)
  if (overdueActionRows.value.length > 0) {
    return {
      visible: true,
      tone: 'warning',
      label: '超时待办',
      title: `${overdueActionRows.value.length} 笔订单已等待超过 10 分钟`,
      text: '建议先处理等待时间较长的订单，避免顾客反复咨询或漏单。',
      button: '只看超时',
      go: () => setQuickMode('overdue')
    }
  }
  if (waitingCount > 0) {
    return {
      visible: true,
      tone: 'primary',
      label: '待处理',
      title: `${waitingCount} 笔订单等待处理`,
      text: '建议优先确认订单并打印小票，避免顾客长时间等待。',
      button: '只看待处理',
      go: () => setQuickMode('received')
    }
  }
  if (pagePaymentIssueCount.value > 0) {
    return {
      visible: true,
      tone: 'pay',
      label: '支付异常',
      title: `${pagePaymentIssueCount.value} 笔订单支付未完成`,
      text: '这些订单暂不计入收入，顾客咨询时可引导其继续支付。',
      button: '只看异常',
      go: () => setQuickMode('pay_issue')
    }
  }
  return { visible: false }
})
const statusTabs = computed(() => [
  { label: '全部', value: '', count: total.value },
  { label: '待支付', value: 'pending', count: pageStatusCount.value.pending || 0 },
  { label: '已提交', value: 'submitted', count: pageStatusCount.value.submitted || 0 },
  { label: '待确认收款', value: 'payment_confirming', count: pageStatusCount.value.payment_confirming || 0 },
  { label: '处理中', value: 'preparing', count: pageStatusCount.value.preparing || 0 },
  { label: '待接单', value: 'received', count: pageStatusCount.value.received || 0 },
  { label: '已接单', value: 'accepted', count: pageStatusCount.value.accepted || 0 },
  { label: '已完成', value: 'completed', count: pageStatusCount.value.completed || 0 },
  { label: '已关闭', value: 'closed', count: pageStatusCount.value.closed || 0 },
  { label: '失败', value: 'failed', count: pageStatusCount.value.failed || 0 }
])
const quickModes = computed(() => [
  { label: '当前页全部', value: 'all', count: orders.value.length, hint: '本页按处理优先级排序', tone: 'primary' },
  { label: '支付异常', value: 'pay_issue', count: pagePaymentIssueCount.value, hint: '待支付/失败不处理', tone: 'pay' },
  { label: '确认收款', value: 'payment_confirming', count: pageStatusCount.value.payment_confirming || 0, hint: '核对到账后确认', tone: 'warning' },
  { label: '超时待办', value: 'overdue', count: overdueActionRows.value.length, hint: '等待超过 10 分钟', tone: 'danger' },
  { label: '待处理', value: 'received', count: (pageStatusCount.value.received || 0) + (pageStatusCount.value.submitted || 0), hint: '优先确认并打印', tone: 'warning' },
  { label: '处理中', value: 'accepted', count: (pageStatusCount.value.accepted || 0) + (pageStatusCount.value.preparing || 0), hint: '完成后及时标记', tone: 'success' },
  { label: '售后异常', value: 'refund', count: pageRefundCount.value, hint: '核对退款与已确认收款', tone: 'danger' },
  { label: '顾客备注', value: 'note', count: pageNoteCount.value, hint: '处理前重点看', tone: 'note' }
])
const priorityOrders = computed(() => [...orders.value].sort((a, b) => {
  const priority = { payment_confirming: 0, submitted: 1, received: 1, preparing: 2, accepted: 2, pending: 3, failed: 4, completed: 5, closed: 6 }
  const priorityDiff = (priority[a.status] ?? 9) - (priority[b.status] ?? 9)
  if (priorityDiff !== 0) return priorityDiff
  if (isActionableOrder(a) || isActionableOrder(b)) return orderWaitMinutes(b) - orderWaitMinutes(a)
  return Number(new Date(b.created_at || 0)) - Number(new Date(a.created_at || 0))
}))
const visibleOrders = computed(() => {
  if (activeQuickMode.value === 'pay_issue') return priorityOrders.value.filter((item) => ['pending', 'failed'].includes(item.status))
  if (activeQuickMode.value === 'payment_confirming') return priorityOrders.value.filter((item) => item.status === 'payment_confirming')
  if (activeQuickMode.value === 'overdue') return priorityOrders.value.filter((item) => isActionableOrder(item) && orderWaitMinutes(item) >= 10)
  if (activeQuickMode.value === 'received') return priorityOrders.value.filter((item) => ['submitted', 'received'].includes(item.status))
  if (activeQuickMode.value === 'accepted') return priorityOrders.value.filter((item) => ['preparing', 'accepted'].includes(item.status))
  if (activeQuickMode.value === 'refund') return priorityOrders.value.filter((item) => hasRefundRisk(item))
  if (activeQuickMode.value === 'note') return priorityOrders.value.filter((item) => Boolean(item.has_customer_note))
  return priorityOrders.value
})
const selectedReceivedRows = computed(() => selectedRows.value.filter((item) => ['submitted', 'received'].includes(item.status)))
const selectedAcceptedRows = computed(() => selectedRows.value.filter((item) => ['preparing', 'accepted'].includes(item.status)))
const workflowNotice = computed(() => {
  if (!canWrite.value) return { type: 'info', title: '订阅到期后订单仅供只读查看；确认收款、接单、完成、关闭、备注和退款处理需续费后恢复。' }
  if (pagePaymentIssueCount.value && activeQuickMode.value === 'pay_issue') {
    return { type: 'warning', title: `当前页有 ${pagePaymentIssueCount.value} 笔支付未完成订单。它们不计入已确认收款，顾客可在订单状态页继续支付，商家无需提前处理。` }
  }
  if (pageStatusCount.value.payment_confirming) {
    return { type: 'warning', title: `当前页有 ${pageStatusCount.value.payment_confirming} 笔订单等待确认收款。请先核对支付宝/微信到账，再点击确认。` }
  }
  const waitingCount = (pageStatusCount.value.submitted || 0) + (pageStatusCount.value.received || 0)
  if (overdueActionRows.value.length) {
    return { type: 'warning', title: `当前页有 ${overdueActionRows.value.length} 笔超时待办。建议按等待时间优先处理，减少漏单和顾客催单。` }
  }
  if (waitingCount) {
    return { type: 'warning', title: `当前页有 ${waitingCount} 笔待处理订单，建议优先使用“接单并打印”，避免顾客等待。` }
  }
  if (pageRefundCount.value) {
    return { type: 'warning', title: `当前页有 ${pageRefundCount.value} 笔售后/退款订单，建议核对退款渠道和确认后净额。` }
  }
  return { type: 'info', title: '应收用于核对订单规模；待顾客付款、待确认收款不计入已确认收款；退款后净额 = 已确认收款 - 已记录退款。' }
})
const currentQueryKey = computed(() => JSON.stringify({
  page: page.value,
  keyword: filters.keyword || '',
  status: filters.status || '',
  store_id: filters.store_id || ''
}))
const hasLoadedForQuery = computed(() => hasLoaded.value && lastSuccessQueryKey.value === currentQueryKey.value)
const displayOrders = computed(() => (hasLoadedForQuery.value ? visibleOrders.value : []))
const emptyText = computed(() => (!hasLoadedForQuery.value ? '正在加载订单…' : activeQuickMode.value === 'all' ? '暂无扫码点单订单' : '当前快捷视图暂无订单'))
const autoRefreshText = computed(() => (
  loadError.value
    ? `同步失败${lastRefreshAt.value ? `，上次成功 ${lastRefreshAt.value}` : ''}，请重试`
    : autoRefreshEnabled.value
    ? `已开启，每 ${Math.round(refreshIntervalMs / 1000)} 秒同步一次${lastRefreshAt.value ? `，上次 ${lastRefreshAt.value}` : ''}`
    : `已暂停${lastRefreshAt.value ? `，上次 ${lastRefreshAt.value}` : ''}`
))
const handoffSummary = computed(() => {
  const waitingCount = (pageStatusCount.value.submitted || 0) + (pageStatusCount.value.received || 0)
  const processingCount = (pageStatusCount.value.preparing || 0) + (pageStatusCount.value.accepted || 0)
  if (pageStatusCount.value.payment_confirming > 0) {
    return {
      title: `先确认 ${pageStatusCount.value.payment_confirming} 笔收款`,
      text: '顾客已标记付款，确认到账后订单才会计入已确认收款和财务对账。',
      button: '只看确认收款',
      quick: 'payment_confirming'
    }
  }
  if (overdueActionRows.value.length > 0) {
    return {
      title: `先处理 ${overdueActionRows.value.length} 笔超时待办`,
      text: '这些订单已等待超过 10 分钟，建议按队列优先处理，避免漏单。',
      button: '只看超时待办',
      quick: 'overdue'
    }
  }
  if (waitingCount > 0) {
    return {
      title: `先处理 ${waitingCount} 笔待处理`,
      text: '订单已进入商家处理队列，建议确认后打印小票或继续处理。',
      button: '只看待处理',
      quick: 'received'
    }
  }
  if (processingCount > 0) {
    return {
      title: `核对 ${processingCount} 笔处理中订单`,
      text: '这些订单已经接单，完成后及时标记，财务和复购数据才准确。',
      button: '只看处理中',
      quick: 'accepted'
    }
  }
  if (pagePaymentIssueCount.value > 0) {
    return {
      title: `${pagePaymentIssueCount.value} 笔支付未完成`,
      text: '支付异常订单只做核对和顾客引导，不建议提前处理或计入收入。',
      button: '只看异常',
      quick: 'pay_issue'
    }
  }
  if (pageRefundCount.value > 0) {
    return {
      title: `${pageRefundCount.value} 笔售后需要核对`,
      text: '建议进入详情核对退款金额、原因和订单确认后净额。',
      button: '只看售后',
      quick: 'refund'
    }
  }
  return {
    title: '当前页暂无紧急待办',
    text: '可以继续查看财务对账或优化商品和活动。',
    button: '查看全部',
    quick: 'all'
  }
})
const cashierCards = computed(() => [
  { label: '应收', value: formatMoney(pageReceivableAmount.value), hint: `本页 ${orders.value.length} 笔订单账面金额`, tone: 'primary' },
  { label: '待付款', value: formatMoney(pagePendingPayAmount.value), hint: `${pagePaymentIssueCount.value} 笔未完成支付`, tone: pagePaymentIssueCount.value ? 'warning' : 'muted' },
  { label: '待确认', value: formatMoney(pageConfirmingAmount.value), hint: `${pageStatusCount.value.payment_confirming || 0} 笔需核对到账`, tone: pageStatusCount.value.payment_confirming ? 'warning' : 'muted' },
  { label: '已退款', value: formatMoney(pageRefundAmount.value), hint: `${pageRefundCount.value} 笔售后记录`, tone: pageRefundCount.value ? 'danger' : 'muted' },
  { label: '确认后净额', value: formatMoney(pageNetReceived.value), hint: '本页确认后净额 - 已记录退款', tone: 'success' }
])
const cashierHandoff = computed(() => {
  if (pageStatusCount.value.payment_confirming > 0) {
    return {
      title: '先核对顾客已标记付款的订单',
      text: `当前页还有 ${pageStatusCount.value.payment_confirming} 笔待确认收款，确认前不计入确认后净额。`,
      button: '只看待确认收款',
      quick: 'payment_confirming'
    }
  }
  if (pagePaymentIssueCount.value > 0) {
    return {
      title: '还有订单未完成支付',
      text: `${pagePaymentIssueCount.value} 笔待付款或支付失败订单暂不处理履约，顾客咨询时引导继续支付。`,
      button: '只看支付异常',
      quick: 'pay_issue'
    }
  }
  if (pageRefundCount.value > 0) {
    return {
      title: '退款订单需要交班核对',
      text: `当前页已记录退款 ${formatMoney(pageRefundAmount.value)}，请确认真实退款渠道和确认后净额一致。`,
      button: '只看售后异常',
      quick: 'refund'
    }
  }
  return {
    title: '当前页收银口径清楚',
    text: `确认后净额 ${formatMoney(pageNetReceived.value)}，暂无待确认收款。收店前可进入财务对账做日期维度复核。`,
    button: '查看全部订单',
    quick: 'all'
  }
})

const receivableAmount = (row) => Number(row.total_amount ?? row.amount ?? 0)
const orderAmount = (row) => Number(row.total_amount ?? row.amount ?? 0)
const isPaidOrder = (row) => Boolean(row.paid_at) && orderAmount(row) > 0
const netReceived = (row) => {
  if (!isPaidOrder(row)) return 0
  return Math.max(orderAmount(row) - Number(row.refunded_amount || 0), 0)
}
const paymentLedgerTitle = (row) => {
  if (['pending', 'failed'].includes(row.status)) return '待顾客付款'
  if (row.status === 'payment_confirming') return '待确认收款'
  if (isPaidOrder(row)) return '已确认收款'
  if (['submitted', 'preparing'].includes(row.status)) return '已提交未结算'
  return '不计入已确认收款'
}
const paymentLedgerTone = (row) => {
  if (['pending', 'failed'].includes(row.status)) return 'pending'
  if (row.status === 'payment_confirming') return 'confirming'
  if (isPaidOrder(row)) return 'confirmed'
  if (['submitted', 'preparing'].includes(row.status)) return 'submitted'
  return 'muted'
}
const paymentLedgerHint = (row) => {
  if (['pending', 'failed'].includes(row.status)) return '顾客未完成付款'
  if (row.status === 'payment_confirming') return '需核对到账后确认'
  if (isPaidOrder(row)) return '已计入财务对账'
  if (['submitted', 'preparing'].includes(row.status)) return '可后续统一结算'
  return '关闭或异常订单'
}
const netAmountHint = (row) => {
  if (!isPaidOrder(row)) return '未确认收款'
  if (Number(row.refunded_amount || 0) > 0) return '已扣除退款'
  return '无退款'
}
const hasRefundRisk = (row) => ['partial', 'full'].includes(row.refund_status) || Number(row.refunded_amount || 0) > 0
const itemQuantity = (row) => (Array.isArray(row.items) ? row.items : []).reduce((sum, item) => sum + Number(item.quantity || 0), 0)
const pickupCode = (row) => {
  const text = String(row.order_no || row.id || '')
  return text ? text.slice(-4).toUpperCase() : '-'
}
const isActionableOrder = (row) => ['payment_confirming', 'submitted', 'received', 'preparing', 'accepted'].includes(row.status)
const escapeHtml = (value) => String(value ?? '').replace(/[&<>"']/g, (char) => ({
  '&': '&amp;',
  '<': '&lt;',
  '>': '&gt;',
  '"': '&quot;',
  "'": '&#39;'
}[char]))
const confirmPaymentHtml = (row) => `
  <div class="confirm-payment-card">
    <p>请先打开商家的支付宝/微信收款账户，确认该笔款项已经到账，再点击确认。</p>
	    <div><span>应收金额</span><strong>${escapeHtml(formatMoney(row.total_amount ?? row.amount ?? 0))}</strong></div>
    <div><span>订单号</span><strong>${escapeHtml(row.order_no || '-')}</strong></div>
    <div><span>核对码</span><strong>${escapeHtml(pickupCode(row))}</strong></div>
    <div><span>顾客手机号</span><strong>${escapeHtml(row.customer_phone || '未留手机号')}</strong></div>
    <div><span>商品数量</span><strong>${escapeHtml(itemQuantity(row))} 件</strong></div>
  </div>
`
const orderWaitMinutes = (row) => {
  const baseTime = row.paid_at || row.created_at
  const timestamp = baseTime ? new Date(baseTime).getTime() : 0
  if (!timestamp) return 0
  return Math.max(Math.floor((Date.now() - timestamp) / 60000), 0)
}
const waitText = (row) => {
  const minutes = orderWaitMinutes(row)
  if (minutes < 60) return `${minutes} 分钟`
  const hours = Math.floor(minutes / 60)
  const rest = minutes % 60
  return rest ? `${hours} 小时 ${rest} 分钟` : `${hours} 小时`
}
const actionAgeLabel = (row) => {
  if (row.status === 'payment_confirming') return '待确认'
  if (['submitted', 'received'].includes(row.status)) return '待处理'
  if (['preparing', 'accepted'].includes(row.status)) return '处理中'
  return '已等待'
}
const orderRowClass = ({ row }) => {
  if (['payment_confirming', 'submitted', 'received'].includes(row.status) && orderWaitMinutes(row) >= 10) return 'row-urgent'
  if (['payment_confirming', 'submitted', 'received'].includes(row.status)) return 'row-received'
  if (Number(row.refunded_amount || 0) > 0) return 'row-refunded'
  return ''
}
const queueLabel = (row) => {
  if (row.status === 'payment_confirming') return '待确认收款'
  if (['submitted', 'received'].includes(row.status)) return '待处理'
  if (['preparing', 'accepted'].includes(row.status)) return '处理中'
  if (hasRefundRisk(row)) return '售后核对'
  return statusLabel(row.status)
}
const queueTone = (row) => {
  if (row.status === 'payment_confirming') return 'confirming'
  if (['submitted', 'received'].includes(row.status)) return orderWaitMinutes(row) >= 10 ? 'urgent' : 'received'
  if (['preparing', 'accepted'].includes(row.status)) return 'processing'
  if (hasRefundRisk(row)) return 'refund'
  return ''
}

const loadStores = async () => {
  const token = storesLoadGuard.begin()
  try {
    const res = await fetchMerchantStores({ page: 1, page_size: 100 })
    if (!storesLoadGuard.isCurrent(token)) return false
    if (!Array.isArray(res.data?.list)) throw new Error('门店列表接口返回数据格式异常')
    stores.value = res.data.list
    storesError.value = ''
    return true
  } catch (error) {
    if (!storesLoadGuard.isCurrent(token)) return false
    storesError.value = error?.response?.status === 403
      ? '权限不足：当前账号无权查看门店列表，门店筛选不可用（订单列表不受影响）。'
      : '门店列表加载失败，门店筛选不可用（订单列表不受影响），请重试。'
    return false
  }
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
      message: `订单待办增加 ${nextCount - previousCount} 笔，请优先核对收款或处理订单。`,
      showClose: true,
      duration: 5000
    })
  }
}

const loadOrders = async ({ silent = false, notify = false } = {}) => {
  const token = ordersLoadGuard.begin()
  const queryKey = currentQueryKey.value
  if (!silent) loading.value = true
  try {
    const params = { page: page.value, page_size: pageSize }
    if (filters.keyword) params.keyword = filters.keyword
    if (filters.status) params.status = filters.status
    if (filters.store_id) params.store_id = filters.store_id
    const res = await fetchMerchantOrders(params)
    if (!ordersLoadGuard.isCurrent(token)) return false
    if (!Array.isArray(res.data?.list) || typeof res.data?.total !== 'number') {
      throw new Error('订单接口返回数据格式异常')
    }
    const nextOrders = res.data.list
    orders.value = nextOrders
    total.value = res.data.total
    hasLoaded.value = true
    lastSuccessQueryKey.value = queryKey
    loadError.value = ''
    updateRefreshSnapshot(nextOrders, notify)
    return true
  } catch (error) {
    if (!ordersLoadGuard.isCurrent(token)) return false
    const forbidden = error?.response?.status === 403
    if (hasLoaded.value && lastSuccessQueryKey.value === queryKey) {
      loadError.value = forbidden
        ? `同步失败：权限不足，以下为上次成功数据（${lastRefreshAt.value}），不是最新订单。`
        : `同步失败，以下为上次成功数据（${lastRefreshAt.value}），不是最新订单，请重试。`
    } else {
      loadError.value = forbidden
        ? '权限不足：当前账号无权查看订单列表。'
        : '订单加载失败，无法确认当前是否有订单，请重试。'
    }
    return false
  } finally {
    if (ordersLoadGuard.isCurrent(token)) loading.value = false
  }
}

watch(
  () => [route.query.status, route.query.quick],
  ([status, quick]) => {
    const nextState = normalizeMerchantOrderRouteState({ status, quick })
    const statusChanged = filters.status !== nextState.status
    if (!statusChanged && activeQuickMode.value === nextState.quick) return

    filters.status = nextState.status
    activeQuickMode.value = nextState.quick
    page.value = 1
    clearSelection()
    if (statusChanged) void loadOrders()
  }
)

const reload = async () => {
  page.value = 1
  await loadOrders()
}

const setStatus = async (status) => {
  filters.status = status
  activeQuickMode.value = 'all'
  page.value = 1
  clearSelection()
  await router.replace({
    query: mergeMerchantOrderRouteState(route.query, { status, quick: 'all' })
  })
  await loadOrders()
}

const setQuickMode = async (mode) => {
  const statusWasFiltered = Boolean(filters.status)
  const shouldReload = shouldReloadOrdersForQuickModeChange({
    statusWasFiltered,
    currentPage: page.value
  })
  activeQuickMode.value = mode
  filters.status = ''
  page.value = 1
  clearSelection()
  await router.replace({
    query: mergeMerchantOrderRouteState(route.query, { status: '', quick: mode })
  })
  if (shouldReload) await loadOrders()
}

const resetFilters = async () => {
  filters.keyword = ''
  filters.status = ''
  filters.store_id = undefined
  activeQuickMode.value = 'all'
  clearSelection()
  await router.replace({
    query: mergeMerchantOrderRouteState(route.query, { status: '', quick: 'all' })
  })
  await reload()
}

const changePage = async (nextPage) => {
  page.value = nextPage
  await loadOrders()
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
    loadOrders({ silent: true, notify: true })
  }, refreshIntervalMs)
}

const toggleAutoRefresh = () => {
  if (autoRefreshEnabled.value) {
    loadOrders({ silent: true })
    startAutoRefresh()
    return
  }
  stopAutoRefresh()
}

const goDetail = (row) => {
  router.push(`/merchant/orders/${row.id}`)
}

const handleSelectionChange = (rows) => {
  selectedRows.value = rows
}

const clearSelection = () => {
  tableRef.value?.clearSelection?.()
  selectedRows.value = []
}

const accept = async (row) => {
  await acceptMerchantOrder(row.id)
  ElMessage.success('订单已接单')
  await loadOrders()
}

const confirmPayment = async (row) => {
  if (!row?.id || confirmingPaymentIds.value.has(row.id)) return
  confirmingPaymentIds.value = new Set([...confirmingPaymentIds.value, row.id])
  try {
    await ElMessageBox.confirm(confirmPaymentHtml(row), '确认收款核对', {
      type: 'warning',
      dangerouslyUseHTMLString: true,
      confirmButtonText: '已核对到账，确认收款',
      cancelButtonText: '先不确认'
    })
    await confirmMerchantOrderPayment(row.id)
    ElMessage.success('已按门店核对结果确认收款，订单进入已付款处理流程')
    await loadOrders()
  } catch (error) {
    if (error !== 'cancel' && error !== 'close') {
      ElMessage.error(error?.response?.data?.message || '确认收款失败，请刷新订单状态后重试')
    }
  } finally {
    const next = new Set(confirmingPaymentIds.value)
    next.delete(row.id)
    confirmingPaymentIds.value = next
  }
}

const acceptAndPrint = async (row) => {
  if (await printReceipt(row)) {
    await accept(row)
  }
}

const complete = async (row) => {
  await completeMerchantOrder(row.id)
  ElMessage.success('订单已完成')
  await loadOrders()
}

const batchSaving = ref(false)

const batchAccept = async () => {
  const rows = [...selectedReceivedRows.value]
  if (!rows.length || batchSaving.value) return
  await ElMessageBox.confirm(`确认批量接单 ${rows.length} 笔订单？`, '批量接单', { type: 'warning' })
  batchSaving.value = true
  try {
    for (const row of rows) {
      await acceptMerchantOrder(row.id)
    }
    ElMessage.success(`已接单 ${rows.length} 笔订单`)
    clearSelection()
    await loadOrders()
  } finally {
    batchSaving.value = false
  }
}

const batchComplete = async () => {
  const rows = [...selectedAcceptedRows.value]
  if (!rows.length || batchSaving.value) return
  await ElMessageBox.confirm(`确认批量完成 ${rows.length} 笔履约中订单？`, '批量完成', { type: 'warning' })
  batchSaving.value = true
  try {
    for (const row of rows) {
      await completeMerchantOrder(row.id)
    }
    ElMessage.success(`已完成 ${rows.length} 笔订单`)
    clearSelection()
    await loadOrders()
  } finally {
    batchSaving.value = false
  }
}

const close = async (row) => {
  await closeMerchantOrder(row.id)
  ElMessage.success('订单已关闭')
  await loadOrders()
}

const openNote = async (row) => {
  try {
    const response = await fetchMerchantOrderDetail(row.id)
    editingOrderId.value = row.id
    noteForm.merchant_note = response.data?.order?.merchant_note || ''
    noteDialogVisible.value = true
  } catch {
    ElMessage.error('读取订单详情失败，请重试')
  }
}

const saveNote = async () => {
  await updateMerchantOrderNote(editingOrderId.value, { merchant_note: noteForm.merchant_note })
  ElMessage.success('备注已保存')
  noteDialogVisible.value = false
  await loadOrders()
}

const printReceipt = async (row, targetWindow) => {
  const printWindow = targetWindow === undefined
    ? window.open('', '_blank', 'width=420,height=720')
    : targetWindow
  if (!printWindow) {
    ElMessage.warning('打印窗口打开失败，可能是浏览器拦截弹窗，请允许弹窗后重试')
    return false
  }
  try {
    const response = await fetchMerchantOrderDetail(row.id)
    const detail = response.data?.order
    const printability = orderReceiptPrintability(detail)
    if (!printability.ok) {
      printWindow.close()
      ElMessage.warning(printability.message)
      return false
    }
    if (!printStoreOrderReceipt(detail, printWindow)) {
      printWindow.close()
      ElMessage.error('小票生成失败，请刷新订单详情后重试')
      return false
    }
    return true
  } catch {
    printWindow.close()
    ElMessage.error('读取订单详情失败，未能生成小票，请检查网络后重试')
    return false
  }
}

const batchPrint = async () => {
  const rows = [...selectedRows.value]
  if (!rows.length) return
  const windows = rows.map(() => window.open('', '_blank', 'width=420,height=720'))
  let printedCount = 0
  for (const [index, row] of rows.entries()) {
    if (await printReceipt(row, windows[index])) printedCount += 1
  }
  if (printedCount) ElMessage.success(`已打开 ${printedCount} 张小票打印窗口`)
}

const canClose = (row) => ['submitted', 'payment_confirming', 'received', 'preparing', 'accepted'].includes(row.status)
const formatMoney = (value) => `¥${(Number(value || 0) / 100).toFixed(2)}`
const formatTime = (value) => value ? new Date(value).toLocaleString('zh-CN', { hour12: false }) : '-'
const statusLabel = (status) => ({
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
const statusType = (status) => ({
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
const refundLabel = (status) => ({
  partial: '部分退款',
  full: '全额退款',
  none: '未退款'
}[status] || '未退款')
const refundType = (status) => ({
  partial: 'warning',
  full: 'success'
}[status] || 'info')

onMounted(async () => {
  await Promise.all([loadStores(), loadOrders()])
  startAutoRefresh()
})

onUnmounted(() => {
  stopAutoRefresh()
})
</script>

<style scoped>
.order-load-alert { margin-bottom: 12px; }
.orders-page {
  display: grid;
  gap: 16px;
}

.orders-table-wrap {
  max-width: 100%;
  overflow-x: auto;
}

.orders-table-wrap :deep(.orders-table) {
  min-width: 1040px;
}

.notes-cell {
  display: grid;
  justify-items: start;
  gap: 2px;
}

.notes-cell :deep(.el-button) {
  margin-left: 0;
  padding: 2px 0;
}

.net-amount {
  margin-top: 4px;
  color: #0f2747;
  font-weight: 800;
}

.orders-summary,
.metric-grid {
  display: grid;
  gap: 14px;
}

.orders-summary {
  grid-template-columns: repeat(3, minmax(0, 1fr));
}

.summary-more {
  grid-column: 1 / -1;
  border: 1px solid #dbeafe;
  border-radius: 8px;
  overflow: hidden;
  background: #ffffff;
}

.metric-grid {
  grid-template-columns: repeat(5, minmax(0, 1fr));
}

.metric-grid.compact {
  grid-template-columns: repeat(2, minmax(0, 1fr));
}

.cashier-handoff {
  display: grid;
  grid-template-columns: minmax(260px, 0.9fr) minmax(0, 1.7fr) auto;
  gap: 14px;
  align-items: stretch;
  padding: 16px;
  border: 1px solid #bfdbfe;
  border-radius: 8px;
  background: #ffffff;
}

.handoff-main,
.handoff-actions,
.handoff-ledger article {
  display: grid;
  align-content: center;
}

.handoff-main span,
.handoff-main strong,
.handoff-main p,
.handoff-ledger span,
.handoff-ledger strong,
.handoff-ledger small {
  display: block;
}

.handoff-main span {
  color: #2563eb;
  font-size: 12px;
  font-weight: 600;
  letter-spacing: 0;
}

.handoff-main strong {
  margin-top: 8px;
  color: #0f2747;
  font-size: 20px;
}

.handoff-main p {
  margin: 8px 0 0;
  color: #64748b;
  line-height: 1.6;
}

.handoff-ledger {
  display: grid;
  grid-template-columns: repeat(5, minmax(0, 1fr));
  gap: 10px;
}

.handoff-ledger article {
  min-height: 86px;
  padding: 12px;
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  background: #ffffff;
}

.handoff-ledger article.warning {
  border-color: #fed7aa;
  background: #fff7ed;
}

.handoff-ledger article.danger {
  border-color: #fecaca;
  background: #fef2f2;
}

.handoff-ledger article.success {
  border-color: #bbf7d0;
  background: #f0fdf4;
}

.handoff-ledger article.primary {
  border-color: #bfdbfe;
  background: #eff6ff;
}

.handoff-ledger span {
  color: #64748b;
  font-size: 12px;
  font-weight: 800;
}

.handoff-ledger strong {
  margin-top: 6px;
  color: #0f2747;
  font-size: 18px;
}

.handoff-ledger small {
  margin-top: 4px;
  color: #64748b;
  line-height: 1.4;
}

.handoff-actions {
  gap: 8px;
  min-width: 132px;
}

.count-scope-note { margin: 8px 2px 0; color: #64748b; font-size: 12px; }
.status-tabs {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-bottom: 14px;
}

.status-tabs button {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  min-height: 36px;
  padding: 7px 12px;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: #ffffff;
  cursor: pointer;
  transition: border-color 150ms ease, background 150ms ease;
}

.status-tabs button.active,
.status-tabs button:hover {
  border-color: #2563eb;
  background: #eff6ff;
  box-shadow: none;
}

.status-tabs span {
  color: #475569;
  font-size: 13px;
}

.status-tabs strong {
  color: #0f172a;
  font-size: 14px;
  font-variant-numeric: tabular-nums;
}

.status-tabs button.active span,
.status-tabs button.active strong {
  color: #1d4ed8;
}

.quick-workbench {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(148px, 1fr));
  gap: 10px;
  margin-bottom: 14px;
}

.workflow-more {
  margin-bottom: 14px;
  border: 1px solid #dbeafe;
  border-radius: 8px;
  overflow: hidden;
  background: #ffffff;
}

.quick-card {
  min-height: 72px;
  padding: 12px;
  text-align: left;
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  background: #ffffff;
  cursor: pointer;
  transition: 0.2s ease;
}

.quick-card span,
.quick-card strong,
.quick-card small {
  display: block;
}

.quick-card span {
  color: #64748b;
  font-size: 12px;
  font-weight: 700;
}

.quick-card strong {
  margin: 6px 0 4px;
  color: #0f172a;
  font-size: 22px;
}

.quick-card small {
  color: #64748b;
  line-height: 1.4;
}

.quick-card:hover,
.quick-card.active {
  transform: none;
  box-shadow: none;
}

.quick-card.primary.active {
  border-color: #2563eb;
  background: #eff6ff;
}

.quick-card.pay.active,
.quick-card.pay:hover {
  border-color: #f97316;
  background: #fff7ed;
}

.quick-card.warning.active,
.quick-card.warning:hover {
  border-color: #f59e0b;
  background: #fffbeb;
}

.quick-card.success.active,
.quick-card.success:hover {
  border-color: #10b981;
  background: #ecfdf5;
}

.quick-card.danger.active,
.quick-card.danger:hover {
  border-color: #ef4444;
  background: #fef2f2;
}

.quick-card.note.active,
.quick-card.note:hover {
  border-color: #f97316;
  background: #fff7ed;
}

.filter-row,
.action-row {
  display: flex;
  gap: 10px;
  flex-wrap: wrap;
}

.filter-more {
  margin-top: 12px;
}

.refresh-strip {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 13px 16px;
  border: 1px solid #dbeafe;
  border-radius: 8px;
  background: #f8fbff;
}

.refresh-strip span,
.refresh-strip strong,
.refresh-strip p {
  display: block;
}

.refresh-strip span {
  color: #2563eb;
  font-size: 12px;
  font-weight: 600;
  letter-spacing: 0;
}

.refresh-strip strong {
  margin-top: 4px;
  color: #0f2747;
}

.refresh-strip p {
  margin: 4px 0 0;
  color: #64748b;
  line-height: 1.55;
}

.refresh-actions {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}

.queue-board {
  display: grid;
  gap: 12px;
  padding: 16px;
  border: 1px solid #bfdbfe;
  border-radius: 8px;
  background: #ffffff;
}

.queue-head {
  display: flex;
  justify-content: space-between;
  gap: 14px;
  align-items: flex-start;
}

.queue-head span,
.queue-head strong,
.queue-head p,
.queue-main span,
.queue-main strong,
.queue-main p {
  display: block;
}

.queue-head span {
  color: #2563eb;
  font-size: 12px;
  font-weight: 600;
  letter-spacing: 0;
}

.queue-head strong {
  margin-top: 4px;
  color: #0f2747;
  font-size: 18px;
}

.queue-head p {
  margin: 5px 0 0;
  color: #64748b;
  line-height: 1.55;
}

.queue-list {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
}

.queue-list article {
  display: flex;
  justify-content: space-between;
  gap: 12px;
  align-items: flex-start;
  min-height: 106px;
  padding: 12px;
  border: 1px solid #dbeafe;
  border-radius: 8px;
  background: #f8fbff;
}

.queue-list article.confirming,
.queue-list article.urgent {
  border-color: #f59e0b;
  background: #fffbeb;
}

.queue-list article.processing {
  border-color: #bbf7d0;
  background: #ecfdf5;
}

.queue-list article.refund {
  border-color: #fed7aa;
  background: #fff7ed;
}

.queue-main {
  min-width: 0;
}

.queue-main span {
  color: #64748b;
  font-size: 12px;
  font-weight: 600;
}

.queue-main strong {
  margin-top: 5px;
  color: #0f2747;
  font-size: 17px;
}

.queue-main p {
  margin: 5px 0 0;
  color: #64748b;
  line-height: 1.45;
}

.queue-actions {
  display: flex;
  flex-direction: column;
  gap: 6px;
  flex: 0 0 auto;
}

.order-notice {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 16px 18px;
  border: 1px solid #fed7aa;
  border-radius: 8px;
  background: #ffffff;
  box-shadow: none;
}

.order-notice.primary {
  border-color: #bfdbfe;
  background: #ffffff;
}

.order-notice.pay {
  border-color: #fde68a;
  background: #ffffff;
}

.order-notice span,
.order-notice strong,
.order-notice p {
  display: block;
}

.order-notice span {
  color: #f97316;
  font-size: 12px;
  font-weight: 600;
  letter-spacing: 0;
}

.order-notice.primary span {
  color: #2563eb;
}

.order-notice strong {
  margin-top: 4px;
  color: #0f2747;
  font-size: 18px;
}

.order-notice p {
  margin: 5px 0 0;
  color: #64748b;
  line-height: 1.6;
}

.handoff-strip {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  margin-bottom: 14px;
  padding: 14px 16px;
  border: 1px solid #bfdbfe;
  border-radius: 12px;
  background: #ffffff;
}

.handoff-strip span,
.handoff-strip strong,
.handoff-strip p {
  display: block;
}

.handoff-strip span {
  color: #2563eb;
  font-size: 12px;
  font-weight: 600;
  letter-spacing: 0;
}

.handoff-strip strong {
  margin-top: 5px;
  color: #0f2747;
  font-size: 18px;
}

.handoff-strip p {
  margin: 6px 0 0;
  color: #64748b;
  line-height: 1.55;
}

.filter-row {
  margin-bottom: 12px;
}

.order-tip {
  margin-bottom: 14px;
}

.batch-strip {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  margin-bottom: 14px;
  padding: 12px 14px;
  border: 1px solid #bfdbfe;
  border-radius: 8px;
  background: #eff6ff;
}

.batch-summary,
.batch-summary span,
.batch-summary strong,
.batch-summary small {
  display: block;
}

.batch-summary span {
  color: #2563eb;
  font-size: 12px;
  font-weight: 800;
}

.batch-summary strong {
  margin-top: 4px;
  color: #0f2747;
}

.batch-summary small {
  margin-top: 3px;
  color: #64748b;
}

.batch-actions,
.phone-line {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.keyword-input {
  width: 310px;
}

.filter-item {
  width: 160px;
}

.order-main,
.store-cell,
.money-cell,
.items-preview,
.status-cell {
  display: grid;
  gap: 3px;
  line-height: 1.55;
}

.pickup-code {
  display: inline-flex;
  width: fit-content;
  margin-top: 3px;
  padding: 3px 8px;
  border: 1px solid #bfdbfe;
  border-radius: 999px;
  color: #1d4ed8;
  background: #eff6ff;
  font-size: 12px;
  font-weight: 800;
}

.pickup-code.urgent {
  border-color: #2563eb;
  color: #ffffff;
  background: #2563eb;
}

.wait-time {
  display: inline-flex;
  width: fit-content;
  padding: 2px 6px;
  border-radius: 999px;
  background: #f8fafc;
}

.wait-time.urgent {
  color: #b45309;
  background: #fffbeb;
  font-weight: 800;
}

.items-count {
  color: #0f2747;
  font-size: 13px;
}

.order-main small,
.store-cell span,
.money-cell span,
.money-cell small,
.muted {
  color: #64748b;
  font-size: 12px;
}

.risk-text {
  color: #b45309;
  font-size: 12px;
  font-weight: 700;
}

.money-cell strong {
  color: #0f2747;
}

.ledger-title {
  width: fit-content;
  padding: 2px 7px;
  border-radius: 999px;
  font-size: 12px;
}

.ledger-title.pending,
.ledger-title.confirming {
  color: #92400e;
  background: #fffbeb;
}

.ledger-title.confirmed {
  color: #047857;
  background: #ecfdf5;
}

.ledger-title.submitted {
  color: #1d4ed8;
  background: #eff6ff;
}

.ledger-title.muted {
  color: #64748b;
  background: #f8fafc;
}

.customer-note {
  color: #94a3b8;
}

.customer-note.active {
  display: inline-flex;
  max-width: 100%;
  padding: 4px 8px;
  border: 1px solid #fed7aa;
  border-radius: 999px;
  color: #9a3412;
  background: #fff7ed;
  font-weight: 700;
}

:deep(.row-received) {
  --el-table-tr-bg-color: #eff6ff;
}

:deep(.row-received td:first-child) {
  border-left: 4px solid #2563eb;
}

:deep(.row-urgent) {
  --el-table-tr-bg-color: #fffbeb;
}

:deep(.row-urgent td:first-child) {
  border-left: 4px solid #f59e0b;
}

:deep(.row-refunded) {
  --el-table-tr-bg-color: #fff7ed;
}

:global(.confirm-payment-card) {
  display: grid;
  gap: 8px;
  color: #1f2937;
}

:global(.confirm-payment-card p) {
  margin: 0 0 4px;
  color: #92400e;
  line-height: 1.6;
}

:global(.confirm-payment-card div) {
  display: flex;
  justify-content: space-between;
  gap: 12px;
  padding: 8px 10px;
  border: 1px solid #fde68a;
  border-radius: 10px;
  background: #fffbeb;
}

:global(.confirm-payment-card span) {
  color: #6b7280;
}

:global(.confirm-payment-card strong) {
  text-align: right;
  color: #111827;
}

.orders-pagination {
  display: flex;
  justify-content: flex-end;
  margin-top: 16px;
}

@media (max-width: 1180px) {
  .orders-summary,
  .metric-grid,
  .cashier-handoff,
  .status-tabs,
  .quick-workbench {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .handoff-ledger {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
}

@media (max-width: 760px) {
  .orders-summary,
  .metric-grid,
  .cashier-handoff,
  .handoff-ledger,
  .status-tabs,
  .quick-workbench {
    grid-template-columns: 1fr;
  }

  .handoff-strip {
    align-items: flex-start;
    flex-direction: column;
  }

  .order-notice {
    align-items: stretch;
    flex-direction: column;
  }

  .refresh-strip {
    align-items: stretch;
    flex-direction: column;
  }

  .queue-head,
  .queue-list article {
    flex-direction: column;
  }

  .queue-list {
    grid-template-columns: 1fr;
  }

  .queue-actions {
    flex-direction: row;
    flex-wrap: wrap;
  }

  .batch-strip {
    align-items: stretch;
    flex-direction: column;
  }

  .keyword-input,
  .filter-item {
    width: 100%;
  }
}

/* UI V1：与经营总览样板同一汇总带语言 */
.orders-page { min-width: 0; font-variant-numeric: tabular-nums; }
.orders-page > * { min-width: 0; }
.orders-strip { display: grid; grid-template-columns: minmax(200px, .75fr) 2.6fr; background: #fff; border: 1px solid var(--border); border-radius: 12px; overflow: hidden; }
.strip-main { padding: 18px 22px; border-right: 1px solid var(--border); }
.strip-main span, .strip-metrics span { display: block; color: var(--muted); font-size: 13px; }
.strip-main strong { display: block; margin: 7px 0 5px; font-size: 30px; line-height: 1.1; color: #0f172a; }
.strip-main small, .strip-metrics small { display: block; color: var(--muted); font-size: 12px; line-height: 1.5; }
.strip-metrics { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); }
.strip-metrics > div { padding: 18px 20px; }
.strip-metrics > div + div { border-left: 1px solid #eef2f7; }
.strip-metrics strong { display: block; margin: 7px 0 5px; font-size: 20px; line-height: 1.15; color: #0f172a; white-space: nowrap; }
.orders-table-wrap :deep(.el-table) { border-radius: 8px; }
.orders-table-wrap :deep(.el-table__cell) { padding: 10px 0; }
.orders-table-wrap :deep(.el-empty) { padding: 36px 0; }
.action-row :deep(.el-button) { margin-left: 0; }
@media (max-width: 1180px) {
  .orders-strip { grid-template-columns: 1fr; }
  .strip-main { border-right: 0; border-bottom: 1px solid var(--border); }
  .strip-metrics { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .strip-metrics > div:nth-child(odd) { border-left: 0; }
  .strip-metrics > div:nth-child(n+3) { border-top: 1px solid #eef2f7; }
}
@media (max-width: 640px) {
  .strip-metrics { grid-template-columns: 1fr; }
  .strip-metrics > div + div { border-left: 0; border-top: 1px solid #eef2f7; }
}

/* A-7 首屏密度：汇总/异常/自动刷新压缩为行，列表优先 */
.orders-page { gap: 10px; }
.strip-main { padding: 10px 16px; }
.strip-main strong { display: inline-block; margin: 2px 8px 0 0; font-size: 22px; }
.strip-main small { display: inline; }
.strip-metrics > div { padding: 10px 14px; }
.strip-metrics strong { margin: 2px 0 0; font-size: 17px; }
.strip-metrics small { display: none; }
.order-notice { padding: 9px 14px; }
.order-notice span { display: inline; margin-right: 10px; }
.order-notice strong { display: inline; font-size: 15px; }
.order-notice p { display: inline; margin-left: 10px; }
.refresh-strip { padding: 7px 14px; }
.refresh-strip span { display: inline; margin-right: 10px; }
.refresh-strip strong { display: inline; }
.refresh-strip p { display: none; }
.orders-page :deep(.ds-data-panel) { padding: 12px 14px; }
.orders-page :deep(.ds-panel-head) { margin-bottom: 8px; }
.orders-page :deep(.ds-panel-head p) { display: none; }
.status-tabs { flex-wrap: nowrap; overflow-x: auto; margin-bottom: 6px; padding-bottom: 2px; }
.status-tabs button { flex: none; min-height: 32px; padding: 5px 10px; }
.count-scope-note { margin-top: 2px; }
.workflow-more { margin: 8px 0; }
.filter-more { margin-top: 8px; }
.order-tip { margin-top: 8px; padding: 6px 12px; }
@media (max-width: 1180px) {
  .orders-strip { grid-template-columns: minmax(150px, .6fr) 2.6fr; }
  .strip-main { border-right: 1px solid var(--border); border-bottom: 0; }
  .strip-metrics { grid-template-columns: repeat(4, minmax(0, 1fr)); }
  .strip-metrics > div + div { border-left: 1px solid #eef2f7; border-top: 0; }
}

@media (max-width: 1180px) {
  .strip-main small, .order-notice p { display: none; }
  .orders-page :deep(.ds-eyebrow) { display: none; }
  .orders-page :deep(.el-collapse-item__header) { height: 38px; line-height: 38px; }
}
</style>
