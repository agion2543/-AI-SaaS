<template>
  <div class="table-board-page">
    <PageHeader description="按门店实时查看桌台占用与多轮订单进度；就餐中可继续加菜，顾客离店并清台后才恢复空闲。">
      <template #actions>
        <span class="sound-toggle-label">新待处理提示音</span>
        <el-switch
          v-model="soundEnabled"
          aria-label="新待处理桌提示音开关"
          @change="handleSoundToggle"
        />
        <el-button plain :loading="loading || refreshing" @click="loadBoard({ manual: true })">立即刷新</el-button>
        <el-button v-if="pageActions.tableBoard.configureTables" plain @click="router.push('/merchant/stores')">配置桌台</el-button>
      </template>
    </PageHeader>

    <section class="board-toolbar" aria-label="桌台看板筛选">
      <div class="store-picker">
        <label for="table-board-store">门店</label>
        <el-select
          id="table-board-store"
          v-model="selectedStoreId"
          class="store-select"
          placeholder="选择门店"
          :loading="storesLoading"
          :disabled="storesLoading || !stores.length"
          @change="handleStoreChange"
        >
          <el-option v-for="store in stores" :key="store.id" :label="store.name" :value="store.id" />
        </el-select>
      </div>
      <div class="refresh-state" role="status">
        <span class="refresh-dot" :class="{ paused: documentHidden }"></span>
        <span>{{ documentHidden ? '页面隐藏，轮询已暂停' : '每 5 秒自动刷新' }}</span>
        <span v-if="lastUpdatedText">· 更新于 {{ lastUpdatedText }}</span>
      </div>
    </section>

    <el-alert
      v-if="!canWrite"
      class="readonly-alert"
      type="warning"
      show-icon
      :closable="false"
      title="订阅已到期：桌台状态可只读查看，确认收款、接单、出餐和清台等写操作已锁定。"
    />

    <div v-if="storesLoading || loading" class="board-state" role="status" aria-label="正在加载桌台看板">
      <div v-for="index in 8" :key="index" class="motion-skeleton skeleton-card"></div>
    </div>

    <el-alert
      v-else-if="loadError"
      class="board-error"
      type="error"
      show-icon
      :closable="false"
      title="桌台看板加载失败"
      :description="loadError"
    >
      <template #default>
        <el-button size="small" type="primary" plain @click="loadInitial">重试</el-button>
      </template>
    </el-alert>

    <el-empty
      v-else-if="!stores.length"
      :description="pageActions.isStaff ? '暂无可查看门店。' : canWrite ? '暂无门店。请先创建门店，再配置桌台二维码。' : '暂无可查看门店，续费后可创建门店并配置桌台。'"
    >
      <el-button v-if="pageActions.tableBoard.createStore" type="primary" @click="router.push('/merchant/stores')">去创建门店</el-button>
    </el-empty>

    <template v-else>
      <section class="board-strip" aria-label="桌台汇总">
        <div class="strip-main">
          <span>全部桌台</span>
          <strong>{{ counts.all || 0 }}</strong>
          <small>当前门店已配置桌台</small>
        </div>
        <div class="strip-metrics">
          <div><span>待处理</span><strong>{{ counts.attention || 0 }}</strong><small>需商家尽快处理</small></div>
          <div><span>空闲</span><strong>{{ counts.available || 0 }}</strong><small>可接待新顾客扫码</small></div>
          <div><span>占用中</span><strong>{{ occupiedCount }}</strong><small>含点单、就餐与待清台</small></div>
          <div><span>本店已收 / 待处理</span><strong>{{ formatCents(boardReceivedAmount) }}</strong><small>待处理 {{ formatCents(boardPendingAmount) }}，未计入已收</small></div>
        </div>
      </section>

      <div class="status-legend" aria-label="桌台状态图例">
        <span v-for="item in TABLE_BOARD_LEGEND" :key="item.category" class="legend-item" :class="`tone-${item.tone}`">
          <i aria-hidden="true"></i>{{ item.category }}<small>{{ item.hint }}</small>
        </span>
      </div>
      <nav class="status-filters" aria-label="按桌台状态筛选">
        <button
          v-for="status in TABLE_BOARD_STATUSES"
          :key="status.value"
          type="button"
          class="status-filter"
          :class="[`tone-${statusTone(status.value)}`, { active: activeFilter === status.value }]"
          :aria-pressed="activeFilter === status.value"
          @click="activeFilter = status.value"
        >
          <span>{{ status.label }}</span>
          <strong>{{ counts[status.value] || 0 }}</strong>
        </button>
      </nav>

      <el-alert
        v-if="refreshError"
        class="refresh-error"
        type="warning"
        show-icon
        :closable="false"
        title="自动刷新失败，当前显示上一次成功读取的桌台状态。"
        :description="refreshError"
      />

      <el-empty
        v-if="!board.tables?.length"
        :description="pageActions.isStaff ? '当前门店尚未配置桌台，请联系商家管理员配置。' : '当前门店尚未配置桌台。请先设置桌台数量并打印桌码。'"
      >
        <el-button v-if="pageActions.tableBoard.configureTables" type="primary" @click="router.push('/merchant/stores')">去配置桌台</el-button>
      </el-empty>
      <el-empty
        v-else-if="!visibleTables.length"
        :description="`当前没有${activeFilterLabel}桌台`"
      />
      <section v-else class="table-grid" aria-label="桌台列表">
        <button
          v-for="(table, index) in visibleTables"
          :key="table.table_no"
          type="button"
          class="table-card motion-stagger-item"
          :class="[
            `tone-${tableBoardStatusMeta(table.status, table).tone}`,
            {
              attention: table.attention,
              'is-new-attention': newAttentionTables.has(table.table_no),
              selected: selectedTableNo === table.table_no
            }
          ]"
          :style="{ '--motion-i': Math.min(index, 8) }"
          :aria-label="`${table.table_label}，${table.status_label || tableBoardStatusMeta(table.status, table).label}`"
          @click="openTable(table)"
        >
          <span v-if="newAttentionTables.has(table.table_no)" class="new-badge">新待处理</span>
          <span class="table-card-head">
            <strong>{{ table.table_label || `${table.table_no}号桌` }}</strong>
            <span class="status-pill">{{ table.status_label || tableBoardStatusMeta(table.status, table).label }}</span>
          </span>
          <span class="table-next">{{ tableBoardStatusMeta(table.status, table).nextAction }}</span>
          <span class="table-meta">
            <span>{{ formatTableBoardDuration(table.occupied_since, now) }}</span>
            <span v-if="table.order_count">{{ table.order_count }} 单 · {{ table.item_count || 0 }} 件</span>
            <span v-else>{{ table.item_count || 0 }} 件</span>
            <strong>已收 {{ formatCents(table.received_amount ?? table.total_amount ?? 0) }}</strong>
          </span>
          <span v-if="table.pending_amount" class="table-pending">
            待处理 {{ formatCents(table.pending_amount) }} · 未计入已收
          </span>
          <span v-if="table.order" class="table-order">
            第{{ table.order.round || 1 }}轮 · {{ table.order.status_label }} · {{ table.order.payment_status_label }} · {{ table.order.order_no }}
          </span>
          <span v-else-if="table.cart_item_count" class="table-order">
            {{ table.order_count ? '加菜购物车' : '购物车' }} {{ table.cart_item_count }} 件 · {{ formatCents(table.cart_amount || 0) }}
          </span>
          <span v-else class="table-order muted">暂无关联订单</span>
        </button>
      </section>
    </template>

    <el-drawer
      v-model="drawerVisible"
      :title="selectedTable ? `${selectedTable.table_label} · ${selectedTable.status_label}` : '桌台详情'"
      size="min(520px, 100vw)"
      destroy-on-close
      @closed="closeDrawer"
    >
      <div v-if="selectedTable" class="drawer-content">
        <section class="drawer-status" :class="`tone-${tableBoardStatusMeta(selectedTable.status, selectedTable).tone}`">
          <div>
            <span>当前状态</span>
            <strong>{{ selectedTable.status_label }}</strong>
            <p>{{ tableBoardStatusMeta(selectedTable.status, selectedTable).nextAction }}</p>
          </div>
          <div class="drawer-duration">{{ formatTableBoardDuration(selectedTable.occupied_since, now) }}</div>
        </section>

        <section class="drawer-summary">
          <div><span>有效订单</span><strong>{{ selectedTable.order_count || 0 }} 单</strong></div>
          <div><span>累计件数</span><strong>{{ selectedTable.item_count || 0 }} 件</strong></div>
          <div><span>累计已收</span><strong>{{ formatCents(selectedTable.received_amount ?? selectedTable.total_amount ?? 0) }}</strong></div>
          <div><span>待处理金额</span><strong>{{ formatCents(selectedTable.pending_amount || 0) }}</strong></div>
          <div v-if="selectedTable.refunded_amount"><span>已记录退款</span><strong>-{{ formatCents(selectedTable.refunded_amount) }}</strong></div>
          <div v-if="selectedTable.cart_item_count"><span>{{ selectedTable.order_count ? '加菜购物车' : '购物车' }}</span><strong>{{ selectedTable.cart_item_count }} 件 · {{ formatCents(selectedTable.cart_amount || 0) }}</strong></div>
        </section>

        <section v-if="selectedOrders.length" class="order-rounds" aria-label="本桌订单轮次">
          <h3>本桌订单轮次</h3>
          <button
            v-for="roundOrder in selectedOrders"
            :key="roundOrder.id"
            type="button"
            class="order-round"
            :class="{ active: viewedOrder?.id === roundOrder.id, priority: priorityOrder?.id === roundOrder.id }"
            @click="selectRound(roundOrder)"
          >
            <span>
              <strong>第{{ roundOrder.round || 1 }}轮 · {{ roundOrder.status_label }}</strong>
              <small>{{ roundOrder.payment_status_label }} · {{ roundOrder.item_count || 0 }} 件 · {{ formatDateTime(roundOrder.created_at) }}</small>
              <small>{{ roundOrder.order_no }}</small>
            </span>
            <span class="round-amount">
              <strong>{{ formatCents(roundOrder.total_amount || 0) }}</strong>
              <small v-if="roundOrder.pending_amount">待处理 {{ formatCents(roundOrder.pending_amount) }}</small>
              <small v-else-if="roundOrder.received_amount">已收 {{ formatCents(roundOrder.received_amount) }}</small>
            </span>
          </button>
        </section>

        <template v-if="viewedOrder">
          <div v-if="detailLoading" class="detail-state" role="status">正在加载订单详情…</div>
          <el-alert
            v-else-if="detailError"
            type="error"
            show-icon
            :closable="false"
            title="订单详情加载失败"
            :description="detailError"
          >
            <template #default>
              <el-button size="small" plain @click="loadOrderDetail(viewedOrder.id)">重试</el-button>
            </template>
          </el-alert>
          <template v-else-if="orderDetail">
            <section class="order-meta">
              <div><span>订单号</span><strong>{{ orderDetail.order_no }}</strong></div>
              <div><span>订单状态</span><strong>第{{ viewedOrder.round || 1 }}轮 · {{ viewedOrder.status_label }}</strong></div>
              <div><span>收款状态</span><strong>{{ viewedOrder.payment_status_label }}</strong></div>
              <div><span>下单时间</span><strong>{{ formatDateTime(orderDetail.created_at) }}</strong></div>
              <div><span>顾客备注</span><strong>{{ orderDetail.customer_note || '无特殊备注' }}</strong></div>
            </section>

            <section class="order-items" aria-label="订单商品明细">
              <h3>商品明细</h3>
              <div v-if="!(orderDetail.items || []).length" class="empty-copy">暂无商品明细</div>
              <div v-for="(item, index) in orderDetail.items || []" :key="`${item.product_id || item.name}-${index}`" class="order-item">
                <div>
                  <strong>{{ item.name || item.product_name || '未命名商品' }}</strong>
                  <span>{{ formatCents(item.price || 0) }} × {{ item.quantity || 0 }}</span>
                </div>
                <strong>{{ formatCents(item.line_amount ?? ((item.price || 0) * (item.quantity || 0))) }}</strong>
              </div>
              <div class="order-total">
                <span>应收金额</span>
                <strong>{{ formatCents(orderDetail.total_amount ?? orderDetail.amount ?? 0) }}</strong>
              </div>
              <div v-if="Number(orderDetail.refunded_amount || 0) > 0" class="order-total refund">
                <span>已记录退款</span>
                <strong>-{{ formatCents(orderDetail.refunded_amount) }}</strong>
              </div>
            </section>

            <section v-if="(orderDetail.operation_logs || []).length" class="order-logs">
              <h3>处理记录</h3>
              <div v-for="(log, index) in orderDetail.operation_logs" :key="index" class="order-log">
                <span>{{ formatDateTime(log.time) }}</span>
                <p>{{ log.text || log.action }}</p>
              </div>
            </section>
          </template>
        </template>
        <el-empty v-else description="当前桌台暂无关联订单" :image-size="72" />

        <section class="drawer-actions" aria-label="桌台与订单操作">
          <el-button
            v-if="hasAction('confirm_payment')"
            type="warning"
            :disabled="!canWrite"
            :loading="actionSaving === 'confirm_payment'"
            @click="runOrderAction('confirm_payment')"
          >已核对到账，确认收款</el-button>
          <el-button
            v-if="hasAction('accept_order')"
            type="primary"
            :disabled="!canWrite"
            :loading="actionSaving === 'accept_order'"
            @click="runOrderAction('accept_order')"
          >接单</el-button>
          <el-button
            v-if="hasAction('complete_order')"
            type="success"
            :disabled="!canWrite"
            :loading="actionSaving === 'complete_order'"
            @click="runOrderAction('complete_order')"
          >出餐完成，转入就餐中</el-button>
          <el-button
            v-if="hasAction('mark_left')"
            type="primary"
            :disabled="!canWrite"
            :loading="actionSaving === 'mark_left'"
            @click="runTableAction('mark_left')"
          >顾客已离店，待清台</el-button>
          <el-button
            v-if="hasAction('finish_cleaning')"
            type="success"
            :disabled="!canWrite"
            :loading="actionSaving === 'finish_cleaning'"
            @click="runTableAction('finish_cleaning')"
          >清台完成，释放桌台</el-button>
          <el-button
            v-if="hasAction('release_table')"
            type="warning"
            plain
            :disabled="!canWrite"
            :loading="actionSaving === 'release_table'"
            @click="runTableAction('release_table')"
          >{{ selectedTable.order_count ? '清空加菜购物车（不释放桌台）' : '释放桌台并清空购物车' }}</el-button>
          <el-button
            v-if="viewedOrder"
            plain
            :loading="actionSaving === 'print_receipt'"
            @click="printReceipt"
          >打印第{{ viewedOrder.round || 1 }}轮小票</el-button>
          <el-button
            v-if="viewedOrder"
            plain
            @click="router.push(`/merchant/orders/${viewedOrder.id}`)"
          >打开第{{ viewedOrder.round || 1 }}轮完整详情</el-button>
        </section>
        <p v-if="selectedTable.status === 'awaiting_payment_confirmation'" class="drawer-note">
          顾客标记付款只代表通知门店核对，不代表平台已验证到账。请先在门店自己的收款账户核实实际到账。
        </p>
      </div>
    </el-drawer>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import PageHeader from '../../components/design/PageHeader.vue'
import {
  acceptMerchantOrder,
  completeMerchantOrder,
  confirmMerchantOrderPayment,
  fetchMerchantInfo,
  fetchMerchantOrderDetail,
  fetchMerchantStores,
  fetchMerchantTableBoard,
  transitionMerchantTableBoardAction
} from '../../api/modules'
import { formatCents } from '../../utils/productPricing'
import { orderReceiptPrintability, printStoreOrderReceipt } from '../../utils/orderReceipt'
import { merchantRoleFromToken, merchantSubscriptionAccessState } from '../../utils/merchantSubscriptionState'
import { merchantPcActionVisibility } from '../../utils/merchantStaff'
import { useMerchantAuthStore } from '../../stores/merchantAuth'
import {
  TABLE_BOARD_LEGEND,
  TABLE_BOARD_STATUSES,
  filterTableBoardTables,
  findNewTableBoardAttention,
  formatTableBoardDuration,
  tableBoardCounts,
  tableBoardOrders,
  tableBoardPriorityOrder,
  tableBoardStatusMeta
} from '../../utils/tableBoard'
import { readMerchantOrderAlertSoundPreference, writeMerchantOrderAlertSoundPreference } from '../../utils/merchantOrderAlerts'

const router = useRouter()
const stores = ref([])
const selectedStoreId = ref(null)
const storesLoading = ref(false)
const loading = ref(false)
const refreshing = ref(false)
const loadError = ref('')
const refreshError = ref('')
const board = ref({ tables: [], counts: {} })
const activeFilter = ref('all')
const now = ref(Date.now())
const documentHidden = ref(false)
const soundEnabled = ref(readMerchantOrderAlertSoundPreference(window.localStorage))
const newAttentionTables = ref(new Set())
const selectedTableNo = ref(null)
const selectedOrderId = ref(null)
const drawerVisible = ref(false)
const orderDetail = ref(null)
const detailLoading = ref(false)
const detailError = ref('')
const actionSaving = ref('')
const merchant = ref({})
let pollTimer = null
let clockTimer = null
let requestSequence = 0
let audioContext = null

const counts = computed(() => tableBoardCounts(board.value.tables || []))
const occupiedCount = computed(() => Math.max(0, (counts.value.all || 0) - (counts.value.available || 0)))
const boardReceivedAmount = computed(() => (board.value.tables || []).reduce((sum, table) => sum + Number(table.received_amount ?? table.total_amount ?? 0), 0))
const boardPendingAmount = computed(() => (board.value.tables || []).reduce((sum, table) => sum + Number(table.pending_amount || 0), 0))
const visibleTables = computed(() => filterTableBoardTables(board.value.tables || [], activeFilter.value))
const activeFilterLabel = computed(() => TABLE_BOARD_STATUSES.find((item) => item.value === activeFilter.value)?.label || '')
const selectedTable = computed(() => (board.value.tables || []).find((table) => table.table_no === selectedTableNo.value) || null)
const selectedOrders = computed(() => tableBoardOrders(selectedTable.value))
const priorityOrder = computed(() => tableBoardPriorityOrder(selectedTable.value))
const viewedOrder = computed(() => selectedOrders.value.find((order) => order.id === selectedOrderId.value) || priorityOrder.value)
const canWrite = computed(() => merchantSubscriptionAccessState(merchant.value) !== 'expired')
const authStore = useMerchantAuthStore()
const pageActions = computed(() => merchantPcActionVisibility(merchantRoleFromToken(authStore.token), canWrite.value))
const lastUpdatedText = computed(() => board.value.generated_at ? formatDateTime(board.value.generated_at) : '')

const statusTone = (status) => {
  if (status === 'all') return 'all'
  if (status === 'attention') return 'exception'
  return tableBoardStatusMeta(status).tone
}

const formatDateTime = (value) => {
  if (!value) return '-'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return '-'
  return date.toLocaleString('zh-CN', { hour12: false })
}

const errorMessage = (error, fallback) => error?.response?.data?.message || error?.message || fallback

const playAttentionSound = async () => {
  if (!soundEnabled.value) return
  try {
    const AudioContextClass = window.AudioContext || window.webkitAudioContext
    if (!AudioContextClass) return
    audioContext ||= new AudioContextClass()
    if (audioContext.state === 'suspended') await audioContext.resume()
    const oscillator = audioContext.createOscillator()
    const gain = audioContext.createGain()
    oscillator.type = 'sine'
    oscillator.frequency.value = 880
    gain.gain.setValueAtTime(0.0001, audioContext.currentTime)
    gain.gain.exponentialRampToValueAtTime(0.08, audioContext.currentTime + 0.02)
    gain.gain.exponentialRampToValueAtTime(0.0001, audioContext.currentTime + 0.22)
    oscillator.connect(gain).connect(audioContext.destination)
    oscillator.start()
    oscillator.stop(audioContext.currentTime + 0.24)
  } catch {
    // Sound is optional; visual attention remains authoritative.
  }
}

const handleSoundToggle = async (enabled) => {
  writeMerchantOrderAlertSoundPreference(window.localStorage, enabled)
  if (enabled) await playAttentionSound()
}

const applyBoard = (nextBoard, { initial = false } = {}) => {
  const previousTables = board.value.tables || []
  const newlyAttention = initial ? [] : findNewTableBoardAttention(previousTables, nextBoard.tables || [])
  board.value = nextBoard || { tables: [], counts: {} }
  if (newlyAttention.length) {
    newAttentionTables.value = new Set([
      ...newAttentionTables.value,
      ...newlyAttention.map((table) => table.table_no)
    ])
    ElMessage.warning(`有 ${newlyAttention.length} 张桌台出现新的待处理事项`)
    playAttentionSound()
  }
  if (selectedTableNo.value && !selectedTable.value) {
    drawerVisible.value = false
    selectedTableNo.value = null
  }
}

const loadBoard = async ({ initial = false, manual = false } = {}) => {
  if (!selectedStoreId.value || refreshing.value) return
  const sequence = ++requestSequence
  if (initial) loading.value = true
  else refreshing.value = true
  try {
    const response = await fetchMerchantTableBoard(selectedStoreId.value)
    if (sequence !== requestSequence) return
    applyBoard(response.data || { tables: [] }, { initial })
    loadError.value = ''
    refreshError.value = ''
    if (manual) ElMessage.success('桌台状态已刷新')
  } catch (error) {
    if (sequence !== requestSequence) return
    const message = errorMessage(error, '无法读取桌台状态，请稍后重试。')
    if (initial || !(board.value.tables || []).length) loadError.value = message
    else refreshError.value = message
  } finally {
    if (sequence === requestSequence) {
      loading.value = false
      refreshing.value = false
    }
  }
}

const loadInitial = async () => {
  storesLoading.value = true
  loadError.value = ''
  try {
    const [storeResponse, merchantResponse] = await Promise.all([
      fetchMerchantStores({ page: 1, page_size: 100 }),
      fetchMerchantInfo().catch(() => ({ data: {} }))
    ])
    stores.value = storeResponse.data?.list || []
    merchant.value = merchantResponse.data?.merchant || merchantResponse.data || {}
    if (!selectedStoreId.value || !stores.value.some((store) => store.id === selectedStoreId.value)) {
      selectedStoreId.value = stores.value[0]?.id || null
    }
    if (selectedStoreId.value) await loadBoard({ initial: true })
    else board.value = { tables: [], counts: {} }
  } catch (error) {
    loadError.value = errorMessage(error, '无法读取门店列表，请稍后重试。')
  } finally {
    storesLoading.value = false
  }
}

const handleStoreChange = async () => {
  requestSequence += 1
  board.value = { tables: [], counts: {} }
  activeFilter.value = 'all'
  newAttentionTables.value = new Set()
  drawerVisible.value = false
  selectedTableNo.value = null
  selectedOrderId.value = null
  await loadBoard({ initial: true })
}

const openTable = async (table) => {
  selectedTableNo.value = table.table_no
  selectedOrderId.value = tableBoardPriorityOrder(table)?.id || null
  drawerVisible.value = true
  const nextNew = new Set(newAttentionTables.value)
  nextNew.delete(table.table_no)
  newAttentionTables.value = nextNew
  orderDetail.value = null
  detailError.value = ''
  if (selectedOrderId.value) await loadOrderDetail(selectedOrderId.value)
}

const loadOrderDetail = async (orderId) => {
  detailLoading.value = true
  detailError.value = ''
  try {
    const response = await fetchMerchantOrderDetail(orderId)
    orderDetail.value = response.data?.order || response.data || null
  } catch (error) {
    detailError.value = errorMessage(error, '无法读取订单详情，请稍后重试。')
  } finally {
    detailLoading.value = false
  }
}

const selectRound = async (roundOrder) => {
  if (!roundOrder?.id || selectedOrderId.value === roundOrder.id) return
  selectedOrderId.value = roundOrder.id
  orderDetail.value = null
  await loadOrderDetail(roundOrder.id)
}

const closeDrawer = () => {
  selectedTableNo.value = null
  selectedOrderId.value = null
  orderDetail.value = null
  detailError.value = ''
}

const hasAction = (action) => (selectedTable.value?.actions || []).includes(action)

const refreshAfterAction = async () => {
  await loadBoard()
  if (priorityOrder.value?.id) selectedOrderId.value = priorityOrder.value.id
  if (viewedOrder.value?.id) await loadOrderDetail(viewedOrder.value.id)
}

const runOrderAction = async (action) => {
  const table = selectedTable.value
  const order = priorityOrder.value
  if (!table || !order?.id || actionSaving.value) return
  if (action === 'confirm_payment') {
    try {
      await ElMessageBox.confirm(
        `请先在门店自己的收款账户核对第${order.round || 1}轮 ${formatCents(order.total_amount)} 已实际到账。顾客标记付款不代表平台已验证到账。`,
        '确认收款核对',
        { type: 'warning', confirmButtonText: '已核对到账', cancelButtonText: '取消' }
      )
    } catch {
      return
    }
  }
  actionSaving.value = action
  try {
    if (action === 'confirm_payment') await confirmMerchantOrderPayment(order.id)
    if (action === 'accept_order') await acceptMerchantOrder(order.id)
    if (action === 'complete_order') await completeMerchantOrder(order.id)
    ElMessage.success({
      confirm_payment: '已按门店核对结果确认收款',
      accept_order: '订单已接单',
      complete_order: '出餐完成，桌台已转入就餐中'
    }[action])
    await refreshAfterAction()
  } catch (error) {
    ElMessage.error(errorMessage(error, '操作失败，请刷新后重试。'))
    await loadBoard()
  } finally {
    actionSaving.value = ''
  }
}

const runTableAction = async (action) => {
  const table = selectedTable.value
  if (!table || actionSaving.value) return
  if (action === 'release_table') {
    try {
      await ElMessageBox.confirm(
        table.order_count
          ? '只会清空尚未提交的加菜购物车，不会释放正在就餐的桌台，也不会删除已完成订单。'
          : '释放后会清空本桌共享购物车。若顾客仍在点单，购物车内容将丢失。请确认本桌已无人点单。',
        table.order_count ? '清空加菜购物车' : '释放点单桌台',
        { type: 'warning', confirmButtonText: table.order_count ? '确认清空' : '确认释放', cancelButtonText: '取消' }
      )
    } catch {
      return
    }
  }
  if (action === 'finish_cleaning' && table.status === 'exception') {
    try {
      await ElMessageBox.confirm(
        '该桌处于异常状态。释放后会清除购物车和当前桌台占用，旧订单记录仍保留。请确认异常已经处理。',
        '释放异常桌台',
        { type: 'warning', confirmButtonText: '确认释放', cancelButtonText: '取消' }
      )
    } catch {
      return
    }
  }
  actionSaving.value = action
  try {
    const response = await transitionMerchantTableBoardAction(selectedStoreId.value, table.table_no, action)
    applyBoard(response.data || { tables: [] })
    ElMessage.success(action === 'mark_left' ? '已标记顾客离店，桌台待清台' : action === 'release_table' ? (table.order_count ? '加菜购物车已清空，桌台仍在就餐中' : '桌台已释放，购物车已清空') : '清台完成，桌台已恢复空闲')
    if (priorityOrder.value?.id) selectedOrderId.value = priorityOrder.value.id
    if (viewedOrder.value?.id) await loadOrderDetail(viewedOrder.value.id)
    else orderDetail.value = null
  } catch (error) {
    ElMessage.error(errorMessage(error, '桌台操作失败，请刷新后重试。'))
    await loadBoard()
  } finally {
    actionSaving.value = ''
  }
}

const printReceipt = async () => {
  if (!viewedOrder.value?.id || actionSaving.value) return
  actionSaving.value = 'print_receipt'
  try {
    if (!orderDetail.value || orderDetail.value.id !== viewedOrder.value.id) await loadOrderDetail(viewedOrder.value.id)
    const printability = orderReceiptPrintability(orderDetail.value)
    if (!printability.ok) {
      ElMessage.warning(printability.message)
    } else if (!printStoreOrderReceipt(orderDetail.value)) {
      ElMessage.warning('打印窗口打开失败，可能是浏览器拦截弹窗，请允许弹窗后重试。')
    }
  } finally {
    actionSaving.value = ''
  }
}

const handleVisibilityChange = () => {
  documentHidden.value = document.hidden
  if (!document.hidden) {
    now.value = Date.now()
    loadBoard()
  }
}

onMounted(async () => {
  documentHidden.value = document.hidden
  document.addEventListener('visibilitychange', handleVisibilityChange)
  await loadInitial()
  pollTimer = window.setInterval(() => {
    if (!document.hidden) loadBoard()
  }, 5000)
  clockTimer = window.setInterval(() => {
    if (!document.hidden) now.value = Date.now()
  }, 30000)
})

onBeforeUnmount(() => {
  document.removeEventListener('visibilitychange', handleVisibilityChange)
  if (pollTimer) window.clearInterval(pollTimer)
  if (clockTimer) window.clearInterval(clockTimer)
  if (audioContext) audioContext.close().catch(() => {})
})
</script>

<style scoped>
.table-board-page { display: flex; flex-direction: column; gap: 16px; }
.sound-toggle-label { color: var(--muted); font-size: 13px; white-space: nowrap; }
.board-toolbar { display: flex; align-items: center; justify-content: space-between; gap: 16px; padding: 14px 16px; border: 1px solid var(--border); border-radius: 12px; background: var(--panel); }
.store-picker { display: flex; align-items: center; gap: 10px; }
.store-picker label { color: var(--muted); font-size: 13px; font-weight: 600; }
.store-select { width: 260px; }
.refresh-state { display: flex; align-items: center; gap: 6px; color: var(--muted); font-size: 13px; }
.refresh-dot { width: 8px; height: 8px; border-radius: 50%; background: var(--success); }
.refresh-dot.paused { background: var(--warning); }
.readonly-alert, .refresh-error { margin: 0; }
.board-state { display: grid; grid-template-columns: repeat(auto-fill, minmax(220px, 1fr)); gap: 14px; }
.skeleton-card { height: 150px; border-radius: 12px; }
.board-strip { display: grid; grid-template-columns: minmax(200px, .75fr) 2.6fr; background: #fff; border: 1px solid var(--border); border-radius: 12px; overflow: hidden; }
.strip-main { padding: 18px 22px; border-right: 1px solid var(--border); }
.strip-main span, .strip-metrics span { display: block; color: var(--muted); font-size: 13px; }
.strip-main strong { display: block; margin: 7px 0 5px; font-size: 30px; line-height: 1.1; color: #0f172a; }
.strip-main small, .strip-metrics small { display: block; color: var(--muted); font-size: 12px; line-height: 1.5; }
.strip-metrics { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); }
.strip-metrics > div { padding: 18px 20px; }
.strip-metrics > div + div { border-left: 1px solid #eef2f7; }
.strip-metrics strong { display: block; margin: 7px 0 5px; font-size: 20px; line-height: 1.15; color: #0f172a; white-space: nowrap; }
@media (max-width: 1180px) {
  .board-strip { grid-template-columns: 1fr; }
  .strip-main { border-right: 0; border-bottom: 1px solid var(--border); }
  .strip-metrics { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .strip-metrics > div:nth-child(odd) { border-left: 0; }
  .strip-metrics > div:nth-child(n+3) { border-top: 1px solid #eef2f7; }
}
@media (max-width: 640px) {
  .strip-metrics { grid-template-columns: 1fr; }
  .strip-metrics > div + div { border-left: 0; border-top: 1px solid #eef2f7; }
}
.status-filters { display: flex; flex-wrap: wrap; gap: 8px; }
.status-filter { display: inline-flex; align-items: center; gap: 8px; min-height: 36px; padding: 7px 12px; border: 1px solid var(--border); border-radius: 999px; background: var(--panel); color: var(--text); cursor: pointer; transition: border-color 150ms var(--motion-ease), background 150ms var(--motion-ease), transform 150ms var(--motion-ease); }
.status-filter:hover { border-color: #93c5fd; }
.status-filter:active { transform: scale(0.98); }
.status-filter.active { border-color: var(--brand); background: #eff6ff; color: #1d4ed8; }
.status-filter strong { min-width: 22px; padding: 1px 6px; border-radius: 999px; background: #eef2f7; text-align: center; }
.status-filter.active strong { background: #dbeafe; }
.table-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(230px, 1fr)); gap: 14px; }
.table-card { position: relative; display: flex; flex-direction: column; gap: 10px; min-height: 158px; padding: 16px; border: 1px solid var(--border); border-radius: 12px; background: #fff; color: var(--text); text-align: left; cursor: pointer; transition: border-color 150ms var(--motion-ease), transform 150ms var(--motion-ease); }
.table-card:hover { border-color: #93c5fd; }
.table-card:active { transform: scale(0.99); }
.table-card.selected { outline: 2px solid rgba(37, 99, 235, 0.35); outline-offset: 1px; }
.table-card.attention { border-color: #f59e0b; }
.table-card.is-new-attention { border-color: #dc2626; outline: 2px solid rgba(220, 38, 38, 0.18); outline-offset: 1px; }
.new-badge { position: absolute; top: -9px; right: 12px; padding: 2px 8px; border-radius: 999px; background: #dc2626; color: #fff; font-size: 12px; font-weight: 700; }
.table-card-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 10px; }
.table-card-head strong { font-size: 20px; line-height: 1.25; }
.status-pill { flex: none; padding: 3px 9px; border-radius: 999px; font-size: 12px; font-weight: 700; }
.table-next { min-height: 40px; color: var(--muted); font-size: 13px; line-height: 1.5; }
.table-meta { display: flex; align-items: center; flex-wrap: wrap; gap: 6px 10px; white-space: nowrap; color: var(--muted); font-size: 13px; }
.table-meta strong { margin-left: auto; color: var(--text); font-size: 16px; }
.table-pending { color: #b45309; font-size: 12px; font-weight: 700; }
.table-order { overflow: hidden; color: #475569; font-size: 12px; text-overflow: ellipsis; white-space: nowrap; }
.table-order.muted { color: #94a3b8; }
.tone-available .status-pill { background: #ecfdf5; color: #047857; }
.tone-ordering .status-pill { background: #eff6ff; color: #1d4ed8; }
.tone-payment .status-pill { background: #fff7ed; color: #c2410c; }
.tone-confirmation .status-pill { background: #fef3c7; color: #b45309; }
.tone-acceptance .status-pill { background: #e0e7ff; color: #4338ca; }
.tone-preparing .status-pill { background: #e0f2fe; color: #0369a1; }
.tone-dining .status-pill { background: #dcfce7; color: #15803d; }
.tone-cleaning .status-pill { background: #f1f5f9; color: #475569; }
.tone-exception .status-pill { background: #fee2e2; color: #b91c1c; }
.tone-reserved .status-pill { background: #dbeafe; color: #1e40af; }
.status-legend { display: flex; flex-wrap: wrap; gap: 8px 16px; padding: 10px 14px; border: 1px solid var(--border); border-radius: 12px; background: var(--panel); font-size: 13px; }
.legend-item { display: inline-flex; align-items: center; gap: 6px; font-weight: 600; }
.legend-item small { color: var(--muted); font-weight: 400; }
.legend-item i { width: 12px; height: 12px; border-radius: 4px; }
.legend-item.tone-available i { background: #10b981; }
.legend-item.tone-reserved i { background: #2563eb; }
.legend-item.tone-dining i { background: #f59e0b; }
.legend-item.tone-cleaning i { background: #94a3b8; }
.legend-item.tone-exception i { background: #dc2626; }
.table-card { border-left: 5px solid var(--border); }
.table-card.tone-available { background: #f7fef9; border-left-color: #10b981; }
.table-card.tone-reserved { background: #eff6ff; border-left-color: #2563eb; }
.table-card.tone-ordering, .table-card.tone-payment, .table-card.tone-confirmation, .table-card.tone-acceptance, .table-card.tone-preparing, .table-card.tone-dining { background: #fffaf0; border-left-color: #f59e0b; }
.table-card.tone-cleaning { background: #f8fafc; border-left-color: #94a3b8; }
.table-card.tone-exception { background: #fff5f5; border-left-color: #dc2626; }
.table-card.tone-payment, .drawer-content { display: flex; flex-direction: column; gap: 18px; }
.drawer-status { display: flex; justify-content: space-between; gap: 16px; padding: 16px; border: 1px solid var(--border); border-radius: 12px; background: #f8fafc; }
.drawer-status span { color: var(--muted); font-size: 12px; }
.drawer-status strong { display: block; margin-top: 4px; font-size: 22px; }
.drawer-status p { margin: 6px 0 0; color: var(--muted); line-height: 1.5; }
.drawer-duration { flex: none; color: #475569; font-size: 13px; font-weight: 600; }
.drawer-summary { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px; }
.drawer-summary div { padding: 12px; border-radius: 12px; background: #f8fafc; }
.drawer-summary span, .order-meta span { display: block; color: var(--muted); font-size: 12px; }
.drawer-summary strong, .order-meta strong { display: block; margin-top: 4px; overflow-wrap: anywhere; }
.order-rounds { display: flex; flex-direction: column; gap: 8px; }
.order-round { display: flex; justify-content: space-between; gap: 14px; width: 100%; padding: 12px; border: 1px solid var(--border); border-radius: 12px; background: #fff; color: var(--text); text-align: left; cursor: pointer; }
.order-round.active { border-color: var(--brand); background: #eff6ff; }
.order-round.priority { border-left: 3px solid #f59e0b; }
.order-round small { display: block; margin-top: 3px; color: var(--muted); line-height: 1.45; overflow-wrap: anywhere; }
.round-amount { flex: none; text-align: right; }
.order-meta { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; }
.order-rounds h3, .order-items h3, .order-logs h3 { margin: 0 0 10px; font-size: 15px; }
.order-item, .order-total { display: flex; justify-content: space-between; gap: 16px; padding: 10px 0; border-bottom: 1px solid #eef2f7; }
.order-item span { display: block; margin-top: 3px; color: var(--muted); font-size: 12px; }
.order-total { border-bottom: 0; font-weight: 700; }
.order-total.refund { color: #b91c1c; }
.order-log { display: grid; grid-template-columns: 150px 1fr; gap: 10px; padding: 8px 0; border-bottom: 1px solid #eef2f7; }
.order-log span { color: var(--muted); font-size: 12px; }
.order-log p { margin: 0; line-height: 1.5; }
.drawer-actions { display: flex; flex-wrap: wrap; gap: 10px; padding-top: 4px; }
.drawer-actions .el-button { margin-left: 0; }
.drawer-note { margin: 0; padding: 12px; border-radius: 12px; background: #fffbeb; color: #92400e; font-size: 13px; line-height: 1.6; }
.detail-state, .empty-copy { padding: 18px; color: var(--muted); text-align: center; }
@media (max-width: 760px) {
  .board-toolbar { align-items: stretch; flex-direction: column; }
  .store-select { width: 100%; }
  .table-grid { grid-template-columns: 1fr; }
  .order-meta, .drawer-summary { grid-template-columns: 1fr; }
  .order-log { grid-template-columns: 1fr; }
}
</style>
