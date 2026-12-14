<template>
  <div class="merchant-table-board">
    <van-nav-bar title="桌台看板" left-arrow fixed placeholder @click-left="router.back()">
      <template #right>
        <van-button size="small" plain type="primary" :loading="loading || refreshing" @click="loadBoard({ manual: true })">刷新</van-button>
      </template>
    </van-nav-bar>

    <section class="board-controls">
      <van-cell-group inset>
        <van-cell
          title="门店"
          :value="selectedStore?.name || '暂无门店'"
          is-link
          :clickable="stores.length > 1"
          @click="openStorePicker"
        />
        <van-cell title="自动刷新" :label="documentHidden ? '页面隐藏时暂停，返回后立即刷新' : '每 5 秒刷新一次'">
          <template #value>
            <span class="refresh-state"><i :class="{ paused: documentHidden }"></i>{{ lastUpdatedText || '尚未更新' }}</span>
          </template>
        </van-cell>
        <van-cell title="新待处理提示音" label="默认关闭，与全局订单提示音共用开关">
          <template #value>
            <van-switch v-model="soundEnabled" size="20" aria-label="新待处理桌提示音开关" @change="handleSoundToggle" />
          </template>
        </van-cell>
      </van-cell-group>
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
        <van-button type="primary" @click="router.push('/m/merchant/stores')">去配置桌台</van-button>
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
          <van-button
            v-if="hasAction('confirm_payment')"
            type="warning"
            block
            :disabled="!canWrite"
            :loading="actionSaving === 'confirm_payment'"
            @click="runOrderAction('confirm_payment')"
          >已核对到账，确认收款</van-button>
          <van-button
            v-if="hasAction('accept_order')"
            type="primary"
            block
            :disabled="!canWrite"
            :loading="actionSaving === 'accept_order'"
            @click="runOrderAction('accept_order')"
          >接单</van-button>
          <van-button
            v-if="hasAction('complete_order')"
            type="success"
            block
            :disabled="!canWrite"
            :loading="actionSaving === 'complete_order'"
            @click="runOrderAction('complete_order')"
          >出餐完成，转入就餐中</van-button>
          <van-button
            v-if="hasAction('mark_left')"
            type="primary"
            block
            :disabled="!canWrite"
            :loading="actionSaving === 'mark_left'"
            @click="runTableAction('mark_left')"
          >顾客已离店，待清台</van-button>
          <van-button
            v-if="hasAction('finish_cleaning')"
            type="success"
            block
            :disabled="!canWrite"
            :loading="actionSaving === 'finish_cleaning'"
            @click="runTableAction('finish_cleaning')"
          >清台完成，释放桌台</van-button>
          <van-button
            v-if="hasAction('release_table')"
            type="warning"
            plain
            block
            :disabled="!canWrite"
            :loading="actionSaving === 'release_table'"
            @click="runTableAction('release_table')"
          >{{ selectedTable.order_count ? '清空加菜购物车（不释放桌台）' : '释放桌台并清空购物车' }}</van-button>
          <van-button
            v-if="priorityOrder"
            plain
            block
            @click="router.push(`/m/merchant/orders/${priorityOrder.id}`)"
          >查看第{{ priorityOrder.round || 1 }}轮完整详情</van-button>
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
.merchant-table-board { min-height: 100vh; padding-bottom: 14px; background: #f5f7fa; color: #0f172a; }
.board-controls { margin-top: 10px; }
.merchant-table-board :deep(.van-cell-group--inset) { margin: 0 10px; border-radius: 12px; overflow: hidden; }
.merchant-table-board :deep(.van-cell-group__title) { padding: 12px 12px 6px; }
.merchant-table-board :deep(.van-cell) { padding: 10px 12px; }
.refresh-state { display: inline-flex; align-items: center; gap: 6px; color: #64748b; font-size: 12px; }
.refresh-state i { width: 8px; height: 8px; border-radius: 50%; background: #22c55e; }
.refresh-state i.paused { background: #f97316; }
.board-state { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 8px; padding: 10px; }
.skeleton-card { height: 132px; border-radius: 12px; }
.error-state p { max-width: 280px; margin: 0 0 14px; color: #64748b; line-height: 1.6; }
.status-filters { display: flex; gap: 6px; overflow-x: auto; padding: 10px 10px 2px; scrollbar-width: none; }
.status-filters::-webkit-scrollbar { display: none; }
.status-filter { display: inline-flex; flex: none; align-items: center; gap: 7px; min-height: 34px; padding: 6px 11px; border: 1px solid #dce8f5; border-radius: 999px; background: #fff; color: #0f172a; font-size: 13px; }
.status-filter.active { border-color: #2563eb; background: #eff6ff; color: #1d4ed8; }
.status-filter strong { min-width: 20px; padding: 1px 5px; border-radius: 999px; background: #eef2f7; text-align: center; }
.status-filter.active strong { background: #dbeafe; }
.refresh-error { margin: 8px 10px 0; padding: 9px 12px; border-radius: 12px; background: #fffbeb; color: #92400e; font-size: 12px; line-height: 1.6; }
.table-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 8px; padding: 10px; }
.table-card { position: relative; display: flex; flex-direction: column; gap: 6px; min-height: 138px; padding: 11px; border: 1px solid #dce8f5; border-radius: 12px; background: #fff; color: #0f172a; text-align: left; }
.table-card:active { transform: scale(0.99); }
.table-card.attention { border-color: #f59e0b; }
.table-card.is-new-attention { border-color: #dc2626; outline: 2px solid rgba(220, 38, 38, 0.18); outline-offset: -1px; }
.new-badge { position: absolute; top: -8px; right: 10px; padding: 2px 7px; border-radius: 999px; background: #dc2626; color: #fff; font-size: 11px; font-weight: 700; }
.table-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 8px; }
.table-head strong { font-size: 16px; line-height: 1.3; overflow-wrap: anywhere; }
.status-pill { flex: none; padding: 3px 8px; border-radius: 999px; font-size: 11px; font-weight: 700; }
.table-next { min-height: 34px; color: #64748b; font-size: 12px; line-height: 1.45; }
.table-meta { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; color: #64748b; font-size: 12px; }
.table-meta strong { margin-left: auto; color: #0f172a; font-size: 15px; }
.table-pending { color: #b45309; font-size: 11px; font-weight: 700; }
.table-order { overflow: hidden; color: #475569; font-size: 11px; text-overflow: ellipsis; white-space: nowrap; }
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
.table-card.tone-available { background: #f7fef9; }
.table-card.tone-ordering { background: #f5f9ff; }
.table-card.tone-payment, .table-card.tone-confirmation { background: #fffaf0; }
.table-card.tone-acceptance { background: #f5f7ff; }
.table-card.tone-preparing { background: #f0f9ff; }
.table-card.tone-dining { background: #f2fdf5; }
.table-card.tone-cleaning { background: #f8fafc; }
.table-card.tone-exception { background: #fff5f5; }
.detail-sheet { max-height: 88vh; overflow-y: auto; padding: 14px 0 calc(14px + env(safe-area-inset-bottom)); }
.detail-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; padding: 0 44px 12px 12px; }
.detail-head h2 { margin: 0; font-size: 20px; }
.detail-head p { margin: 4px 0 0; color: #64748b; font-size: 13px; line-height: 1.5; }
.payment-note { margin: 10px; padding: 10px 12px; border-radius: 12px; background: #fffbeb; color: #92400e; font-size: 12px; line-height: 1.6; }
.detail-actions { display: flex; flex-direction: column; gap: 8px; padding: 12px 10px 0; }
@media (max-width: 360px) {
  .table-grid, .board-state { grid-template-columns: 1fr; }
}
</style>
