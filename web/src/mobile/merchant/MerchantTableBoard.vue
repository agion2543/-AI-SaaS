<template>
  <div class="merchant-table-board">
    <van-nav-bar title="桌台看板" left-arrow fixed placeholder @click-left="router.push('/m/merchant/operations')">
      <template #right>
        <van-button size="small" plain type="primary" :loading="loading || refreshing" @click="loadBoard({ manual: true })">刷新</van-button>
      </template>
    </van-nav-bar>

    <section class="board-controls">
      <button type="button" class="control-store" :disabled="stores.length <= 1" @click="openStorePicker">
        <span class="control-label">门店</span><strong>{{ selectedStore?.name || '暂无门店' }}</strong><span v-if="stores.length > 1">›</span>
      </button>
      <span class="refresh-state"><i :class="{ paused: documentHidden }"></i>{{ documentHidden ? '已暂停' : '5秒刷新' }} · {{ lastUpdatedText || '尚未更新' }}</span>
      <van-button v-if="canWrite" size="small" type="primary" @click="openAddTable">+ 新增桌台</van-button>
      <label class="control-sound">提示音<van-switch v-model="soundEnabled" size="20" aria-label="新待处理桌提示音开关" @change="handleSoundToggle" /></label>
    </section>
    <div v-if="storesLoading || loading" class="board-state" role="status" aria-label="正在加载桌台看板">
      <div v-for="index in 6" :key="index" class="motion-skeleton skeleton-card"></div>
    </div>

    <section v-else-if="loadError" class="error-state" role="alert">
      <van-empty image="error" description="桌台看板加载失败">
        <p>{{ loadError }}</p>
        <van-button type="primary" plain @click="loadInitial">重试</van-button>
      </van-empty>
    </section>

    <van-empty v-else-if="!stores.length" description="暂无门店，请先创建门店并配置桌台">
      <van-button type="primary" @click="router.push('/m/merchant/stores')">去门店管理</van-button>
    </van-empty>

    <template v-else>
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
          <span>{{ status.label }}</span><strong>{{ counts[status.value] || 0 }}</strong>
        </button>
      </nav>

      <div v-if="refreshError" class="refresh-error" role="alert">
        自动刷新失败，当前显示上一次成功读取的状态：{{ refreshError }}
      </div>

      <van-empty v-if="!board.tables?.length" description="当前门店尚未配置桌台">
        <van-button v-if="canWrite" type="primary" @click="openAddTable">新增桌台</van-button>
        <van-button plain type="primary" @click="router.push('/m/merchant/stores')">去门店管理</van-button>
      </van-empty>
      <van-empty v-else-if="!visibleTables.length" :description="`当前没有${activeFilterLabel}桌台`" />
      <section v-else class="table-grid" aria-label="桌台列表">
        <button
          v-for="(table, index) in visibleTables"
          :key="table.table_no"
          type="button"
          class="table-card motion-stagger-item"
          :class="[
            `tone-${tableBoardStatusMeta(table.status, table).tone}`,
            { attention: table.attention, 'is-new-attention': newAttentionTables.has(table.table_no) }
          ]"
          :style="{ '--motion-i': Math.min(index, 8) }"
          :aria-label="`${table.table_label}，${table.status_label}`"
          @click="openTable(table)"
        >
          <span v-if="newAttentionTables.has(table.table_no)" class="new-badge">新待处理</span>
          <span class="table-head">
            <strong>{{ table.table_label || `${table.table_no}号桌` }}</strong>
            <span class="status-pill">{{ table.status_label }}</span>
          </span>
          <span class="table-next">{{ tableBoardStatusMeta(table.status, table).nextAction }}</span>
          <span class="table-meta">
            <span>{{ formatTableBoardDuration(table.occupied_since, now) }}</span>
            <span v-if="table.order_count">{{ table.order_count }} 单 · {{ table.item_count || 0 }} 件</span>
            <span v-else>{{ table.item_count || 0 }} 件</span>
            <strong>已收 {{ formatCents(table.received_amount ?? table.total_amount ?? 0) }}</strong>
          </span>
          <span v-if="table.pending_amount" class="table-pending">待处理 {{ formatCents(table.pending_amount) }} · 未计入已收</span>
          <span v-if="table.order" class="table-order">第{{ table.order.round || 1 }}轮 · {{ table.order.status_label }} · {{ table.order.payment_status_label }}</span>
          <span v-else-if="table.cart_item_count" class="table-order">{{ table.order_count ? '加菜购物车' : '购物车' }} {{ table.cart_item_count }} 件</span>
          <span v-else class="table-order muted">暂无关联订单</span>
        </button>
      </section>
    </template>

    <van-dialog v-model:show="addTableVisible" title="新增桌台" show-cancel-button confirm-button-text="确认新增" :confirm-loading="addingTable" @confirm="confirmAddTable">
      <div class="add-table-body">
        <p>当前 {{ board.tables?.length || 0 }} 张桌台，本次新增后桌码自动生成，桌牌需重新打印新桌码。</p>
        <van-stepper v-model="addTableCount" integer :min="1" :max="50" aria-label="新增桌台数量" />
        <span>张</span>
      </div>
    </van-dialog>

    <van-popup v-model:show="storePickerVisible" position="bottom" round>
      <van-picker
        title="选择门店"
        :columns="storeColumns"
        @confirm="confirmStore"
        @cancel="storePickerVisible = false"
      />
    </van-popup>

    <van-popup
      v-model:show="detailVisible"
      position="bottom"
      round
      closeable
      :style="{ maxHeight: '88vh' }"
      @closed="closeDetail"
    >
      <div v-if="selectedTable" class="detail-sheet">
        <header class="detail-head" :class="`tone-${tableBoardStatusMeta(selectedTable.status, selectedTable).tone}`">
          <div>
            <h2>{{ selectedTable.table_label }}</h2>
            <p>{{ tableBoardStatusMeta(selectedTable.status, selectedTable).nextAction }}</p>
          </div>
          <span class="status-pill">{{ selectedTable.status_label }}</span>
        </header>

        <van-cell-group inset>
          <van-cell title="占用时长" :value="formatTableBoardDuration(selectedTable.occupied_since, now)" />
          <van-cell title="有效订单" :value="`${selectedTable.order_count || 0} 单`" />
          <van-cell title="累计件数" :value="`${selectedTable.item_count || 0} 件`" />
          <van-cell title="累计已收" :value="formatCents(selectedTable.received_amount ?? selectedTable.total_amount ?? 0)" />
          <van-cell title="待处理金额" :value="formatCents(selectedTable.pending_amount || 0)" />
          <van-cell v-if="selectedTable.refunded_amount" title="已记录退款" :value="`- ${formatCents(selectedTable.refunded_amount)}`" />
          <van-cell v-if="selectedTable.cart_item_count" :title="selectedTable.order_count ? '加菜购物车' : '购物车'" :value="`${selectedTable.cart_item_count} 件 · ${formatCents(selectedTable.cart_amount || 0)}`" />
        </van-cell-group>

        <van-cell-group v-if="selectedOrders.length" inset title="本桌订单轮次">
          <van-cell
            v-for="roundOrder in selectedOrders"
            :key="roundOrder.id"
            :title="`第${roundOrder.round || 1}轮 · ${roundOrder.status_label}`"
            :label="`${roundOrder.payment_status_label} · ${roundOrder.item_count || 0} 件 · ${formatDateTime(roundOrder.created_at)}\n${roundOrder.order_no}`"
            :value="formatCents(roundOrder.total_amount || 0)"
            is-link
            @click="router.push(`/m/merchant/orders/${roundOrder.id}`)"
          />
        </van-cell-group>

        <p v-if="selectedTable.status === 'awaiting_payment_confirmation'" class="payment-note">
          顾客标记付款只代表通知门店核对，不代表平台已验证到账。请先在门店自己的收款账户核实实际到账。
        </p>

        <div class="detail-actions">
          <SqOrderActions layout="stack" :actions="tableActions" @action="onTableAction" />
        </div>
      </div>
    </van-popup>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { showConfirmDialog, showFailToast, showSuccessToast, showToast } from 'vant'
import {
  acceptMerchantOrder,
  completeMerchantOrder,
  confirmMerchantOrderPayment,
  fetchMerchantStores,
  configureMerchantStoreTables,
  fetchMerchantStoreTables,
  fetchMerchantTableBoard,
  transitionMerchantTableBoardAction
} from '../../api/modules'
import { formatCents } from '../../utils/productPricing'
import { mobileSubscriptionState } from '../../utils/mobileMerchantSubscription'
import { merchantMobileActionVisibility, merchantMobileRole } from '../../utils/merchantStaff'
import {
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
import SqOrderActions from '@/components/mobile/SqOrderActions.vue'

const router = useRouter()
const canWrite = computed(() => merchantMobileActionVisibility(merchantMobileRole(window.localStorage), mobileSubscriptionState.value).tableBoard.actions)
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
const storePickerVisible = ref(false)
const selectedTableNo = ref(null)
const detailVisible = ref(false)
const actionSaving = ref('')
const addTableVisible = ref(false)
const addTableCount = ref(1)
const addingTable = ref(false)
let pollTimer = null
let clockTimer = null
let requestSequence = 0
let audioContext = null

const selectedStore = computed(() => stores.value.find((store) => store.id === selectedStoreId.value) || null)
const storeColumns = computed(() => stores.value.map((store) => ({ text: store.name, value: store.id })))
const counts = computed(() => tableBoardCounts(board.value.tables || []))
const visibleTables = computed(() => filterTableBoardTables(board.value.tables || [], activeFilter.value))
const activeFilterLabel = computed(() => TABLE_BOARD_STATUSES.find((item) => item.value === activeFilter.value)?.label || '')
const selectedTable = computed(() => (board.value.tables || []).find((table) => table.table_no === selectedTableNo.value) || null)
const selectedOrders = computed(() => tableBoardOrders(selectedTable.value))
const priorityOrder = computed(() => tableBoardPriorityOrder(selectedTable.value))
const lastUpdatedText = computed(() => board.value.generated_at ? formatDateTime(board.value.generated_at) : '')

const statusTone = (status) => status === 'all' ? 'all' : status === 'attention' ? 'exception' : tableBoardStatusMeta(status).tone
const formatDateTime = (value) => {
  if (!value) return '-'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return '-'
  return date.toLocaleString('zh-CN', { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false })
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
    // Visual attention remains available when audio is unavailable.
  }
}
const handleSoundToggle = async (enabled) => {
  writeMerchantOrderAlertSoundPreference(window.localStorage, enabled)
  if (enabled) await playAttentionSound()
}

const applyBoard = (nextBoard, { initial = false } = {}) => {
  const newlyAttention = initial ? [] : findNewTableBoardAttention(board.value.tables || [], nextBoard.tables || [])
  board.value = nextBoard || { tables: [], counts: {} }
  if (newlyAttention.length) {
    newAttentionTables.value = new Set([...newAttentionTables.value, ...newlyAttention.map((table) => table.table_no)])
    showToast(`有 ${newlyAttention.length} 张桌台出现新的待处理事项`)
    playAttentionSound()
  }
  if (selectedTableNo.value && !selectedTable.value) {
    detailVisible.value = false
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
    if (manual) showSuccessToast('桌台状态已刷新')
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
    const response = await fetchMerchantStores({ page: 1, page_size: 100 })
    stores.value = response.data?.list || []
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

const openStorePicker = () => {
  if (stores.value.length > 1) storePickerVisible.value = true
}
const confirmStore = async ({ selectedValues }) => {
  const nextStoreId = selectedValues?.[0]
  storePickerVisible.value = false
  if (!nextStoreId || nextStoreId === selectedStoreId.value) return
  selectedStoreId.value = nextStoreId
  requestSequence += 1
  board.value = { tables: [], counts: {} }
  activeFilter.value = 'all'
  newAttentionTables.value = new Set()
  detailVisible.value = false
  selectedTableNo.value = null
  await loadBoard({ initial: true })
}

const openTable = (table) => {
  selectedTableNo.value = table.table_no
  detailVisible.value = true
  const nextNew = new Set(newAttentionTables.value)
  nextNew.delete(table.table_no)
  newAttentionTables.value = nextNew
}
const closeDetail = () => {
  selectedTableNo.value = null
}
const hasAction = (action) => (selectedTable.value?.actions || []).includes(action)

// UI批4：桌台抽屉动作条件/文案与原模板一致。
const tableActions = computed(() => {
  const list = []
  const add = (key, label, tone) => { if (hasAction(key)) list.push({ key, label, tone, disabled: !canWrite.value, loading: actionSaving.value === key }) }
  add('confirm_payment', '已核对到账，确认收款', 'warning')
  add('accept_order', '接单', 'primary')
  add('complete_order', '出餐完成，转入就餐中', 'success')
  add('mark_left', '顾客已离店，待清台', 'primary')
  add('finish_cleaning', '清台完成，释放桌台', 'success')
  if (hasAction('release_table')) list.push({ key: 'release_table', label: selectedTable.value.order_count ? '清空加菜购物车（不释放桌台）' : '释放桌台并清空购物车', tone: 'plain', disabled: !canWrite.value, loading: actionSaving.value === 'release_table' })
  if (priorityOrder.value) list.push({ key: 'detail', label: `查看第${priorityOrder.value.round || 1}轮完整详情`, tone: 'plain' })
  return list
})
function onTableAction(key) {
  if (key === 'detail') return router.push(`/m/merchant/orders/${priorityOrder.value.id}`)
  if (['confirm_payment', 'accept_order', 'complete_order'].includes(key)) return runOrderAction(key)
  return runTableAction(key)
}

const runOrderAction = async (action) => {
  const table = selectedTable.value
  const order = priorityOrder.value
  if (!table || !order?.id || actionSaving.value) return
  if (action === 'confirm_payment') {
    try {
      await showConfirmDialog({
        title: '确认收款核对',
        message: `请先在门店自己的收款账户核对第${order.round || 1}轮 ${formatCents(order.total_amount)} 已实际到账。顾客标记付款不代表平台已验证到账。`,
        confirmButtonText: '已核对到账'
      })
    } catch {
      return
    }
  }
  actionSaving.value = action
  try {
    if (action === 'confirm_payment') await confirmMerchantOrderPayment(order.id)
    if (action === 'accept_order') await acceptMerchantOrder(order.id)
    if (action === 'complete_order') await completeMerchantOrder(order.id)
    showSuccessToast({
      confirm_payment: '已按门店核对结果确认收款',
      accept_order: '订单已接单',
      complete_order: '出餐完成，桌台已转入就餐中'
    }[action])
    await loadBoard()
  } catch (error) {
    showFailToast(errorMessage(error, '操作失败，请刷新后重试。'))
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
      await showConfirmDialog({
        title: table.order_count ? '清空加菜购物车' : '释放点单桌台',
        message: table.order_count
          ? '只会清空尚未提交的加菜购物车，不会释放正在就餐的桌台，也不会删除已完成订单。'
          : '释放后会清空本桌共享购物车。若顾客仍在点单，购物车内容将丢失。请确认本桌已无人点单。',
        confirmButtonText: table.order_count ? '确认清空' : '确认释放'
      })
    } catch {
      return
    }
  }
  if (action === 'finish_cleaning' && table.status === 'exception') {
    try {
      await showConfirmDialog({
        title: '释放异常桌台',
        message: '释放后会清除购物车和当前桌台占用，旧订单记录仍保留。请确认异常已经处理。',
        confirmButtonText: '确认释放'
      })
    } catch {
      return
    }
  }
  actionSaving.value = action
  try {
    const response = await transitionMerchantTableBoardAction(selectedStoreId.value, table.table_no, action)
    applyBoard(response.data || { tables: [] })
    showSuccessToast(action === 'mark_left' ? '已标记顾客离店，桌台待清台' : action === 'release_table' ? (table.order_count ? '加菜购物车已清空，桌台仍在就餐中' : '桌台已释放，购物车已清空') : '清台完成，桌台已恢复空闲')
  } catch (error) {
    showFailToast(errorMessage(error, '桌台操作失败，请刷新后重试。'))
    await loadBoard()
  } finally {
    actionSaving.value = ''
  }
}

const openAddTable = () => { addTableCount.value = 1; addTableVisible.value = true }
const confirmAddTable = async () => {
  if (!selectedStoreId.value || addingTable.value) return
  addingTable.value = true
  try {
    const current = await fetchMerchantStoreTables(selectedStoreId.value)
    const count = Number(current.data?.table_count) || 0
    const next = count + addTableCount.value
    if (next > 300) { showFailToast('桌台总数不能超过 300 张'); return }
    await configureMerchantStoreTables(selectedStoreId.value, { table_count: next, tables: [] })
    addTableVisible.value = false
    showSuccessToast(`已新增 ${addTableCount.value} 张桌台`)
    await loadBoard()
  } catch (error) {
    showFailToast(errorMessage(error, '新增桌台失败，请重试。'))
  } finally { addingTable.value = false }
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
.merchant-table-board { min-height: 100vh; padding-bottom: 16px; background: #f5f7fa; color: #0f172a; }
.board-controls { display: flex; align-items: center; gap: 12px; margin: 12px 12px 0; padding: 8px 12px; border: 1px solid var(--sq-border); border-radius: var(--sq-radius-card); background: var(--sq-card-bg); font-size: var(--sq-text-sm); }
.control-store { display: inline-flex; align-items: center; gap: 8px; min-height: var(--sq-touch-min); padding: 0; border: 0; background: none; color: var(--sq-text); font-size: var(--sq-text-base); }
.control-label { color: var(--sq-text-weak); font-size: var(--sq-text-sm); }
.control-sound { margin-left: auto; display: inline-flex; align-items: center; gap: 8px; color: var(--sq-text-secondary); }
.merchant-table-board :deep(.van-cell-group--inset) { margin: 0 12px; border-radius: 12px; overflow: hidden; }
.merchant-table-board :deep(.van-cell-group__title) { padding: 12px 12px 8px; }
.merchant-table-board :deep(.van-cell) { padding: 12px 12px; }
.refresh-state { display: inline-flex; align-items: center; gap: 8px; color: var(--sq-text-secondary); font-size: var(--sq-text-sm); white-space: nowrap; }
.refresh-state i { width: 8px; height: 8px; border-radius: 50%; background: var(--sq-success); }
.refresh-state i.paused { background: var(--sq-tone-orange); }
.board-state { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 8px; padding: 12px; }
.skeleton-card { height: 132px; border-radius: 12px; }
.error-state p { max-width: 280px; margin: 0 0 16px; color: #64748b; line-height: 1.6; }
.status-filters { display: flex; gap: 8px; overflow-x: auto; padding: 12px 12px 4px; scrollbar-width: none; }
.status-filters::-webkit-scrollbar { display: none; }
.status-filter { display: inline-flex; flex: none; align-items: center; gap: 8px; min-height: 34px; padding: 8px 12px; border: 1px solid #dce8f5; border-radius: 999px; background: #fff; color: #0f172a; font-size: 14px; }
.status-filter.active { border-color: #2563eb; background: #eff6ff; color: #1d4ed8; }
.status-filter strong { min-width: 20px; padding: 4px 4px; border-radius: 999px; background: #eef2f7; text-align: center; }
.status-filter.active strong { background: #dbeafe; }
.refresh-error { margin: 8px 12px 0; padding: 8px 12px; border-radius: 12px; background: #fffbeb; color: #92400e; font-size: 12px; line-height: 1.6; }
.table-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 8px; padding: 12px; }
.table-card { position: relative; display: flex; flex-direction: column; gap: 8px; min-height: 138px; padding: 12px; border: 1px solid #dce8f5; border-radius: 12px; background: #fff; color: #0f172a; text-align: left; }
.table-card:active { transform: scale(0.99); }
.table-card.attention { border-color: #f59e0b; }
.table-card.is-new-attention { border-color: #dc2626; outline: 2px solid rgba(220, 38, 38, 0.18); outline-offset: -1px; }
.new-badge { position: absolute; top: -8px; right: 10px; padding: 4px 8px; border-radius: 999px; background: #dc2626; color: #fff; font-size: 12px; font-weight: 700; }
.table-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 8px; }
.table-head strong { font-size: 17px; line-height: 1.3; overflow-wrap: anywhere; }
.status-pill { flex: none; padding: 4px 8px; border-radius: 999px; font-size: 12px; font-weight: 700; }
.table-next { min-height: 34px; color: #64748b; font-size: 12px; line-height: 1.45; }
.table-meta { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; color: #64748b; font-size: 12px; }
.table-meta strong { margin-left: auto; color: #0f172a; font-size: 15px; }
.table-pending { color: #b45309; font-size: 12px; font-weight: 700; }
.table-order { overflow: hidden; color: #475569; font-size: 12px; text-overflow: ellipsis; white-space: nowrap; }
.table-order.muted { color: #94a3b8; }
.status-pill { color: #fff; }
.tone-available .status-pill { background: #059669; }
.tone-ordering .status-pill { background: #2563eb; }
.tone-payment .status-pill { background: #ea580c; }
.tone-confirmation .status-pill { background: #d97706; }
.tone-acceptance .status-pill { background: #4f46e5; }
.tone-preparing .status-pill { background: #0284c7; }
.tone-dining .status-pill { background: #16a34a; }
.tone-cleaning .status-pill { background: #64748b; }
.tone-exception .status-pill { background: #dc2626; }
.table-card { border-left: 6px solid #cbd5e1; }
.table-card.tone-available { background: #ecfdf5; border-color: #6ee7b7; border-left-color: #059669; }
.table-card.tone-ordering { background: #eff6ff; border-color: #93c5fd; border-left-color: #2563eb; }
.table-card.tone-payment { background: #fff7ed; border-color: #fdba74; border-left-color: #ea580c; }
.table-card.tone-confirmation { background: #fffbeb; border-color: #fcd34d; border-left-color: #d97706; }
.table-card.tone-acceptance { background: #eef2ff; border-color: #a5b4fc; border-left-color: #4f46e5; }
.table-card.tone-preparing { background: #f0f9ff; border-color: #7dd3fc; border-left-color: #0284c7; }
.table-card.tone-dining { background: #f0fdf4; border-color: #86efac; border-left-color: #16a34a; }
.table-card.tone-cleaning { background: #f1f5f9; border-color: #cbd5e1; border-left-color: #64748b; }
.table-card.tone-exception { background: #fef2f2; border-color: #fca5a5; border-left-color: #dc2626; }
.status-filter.active.tone-available { border-color: #059669; background: #ecfdf5; color: #047857; }
.status-filter.active.tone-dining { border-color: #16a34a; background: #f0fdf4; color: #15803d; }
.status-filter.active.tone-payment, .status-filter.active.tone-confirmation { border-color: #ea580c; background: #fff7ed; color: #c2410c; }
.status-filter.active.tone-exception { border-color: #dc2626; background: #fef2f2; color: #b91c1c; }
.add-table-body { display: flex; align-items: center; gap: 8px; padding: 12px 16px 16px; }
.add-table-body p { flex: 1; margin: 0; color: #64748b; font-size: 12px; line-height: 1.6; }
.detail-sheet { max-height: 88vh; overflow-y: auto; padding: 16px 0 calc(16px + env(safe-area-inset-bottom)); }
.detail-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; padding: 0 48px 12px 12px; }
.detail-head h2 { margin: 0; font-size: 20px; }
.detail-head p { margin: 4px 0 0; color: #64748b; font-size: 14px; line-height: 1.5; }
.payment-note { margin: 12px; padding: 12px 12px; border-radius: 12px; background: #fffbeb; color: #92400e; font-size: 12px; line-height: 1.6; }
.detail-actions { display: flex; flex-direction: column; gap: 8px; padding: 12px 12px 0; }
@media (max-width: 360px) {
  .table-grid, .board-state { grid-template-columns: 1fr; }
}
</style>
