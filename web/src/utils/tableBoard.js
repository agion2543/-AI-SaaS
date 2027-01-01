export const TABLE_BOARD_STATUSES = [
  { value: 'all', label: '全部桌台' },
  { value: 'attention', label: '待处理' },
  { value: 'available', label: '空闲' },
  { value: 'ordering', label: '点单中' },
  { value: 'awaiting_payment', label: '待付款' },
  { value: 'awaiting_payment_confirmation', label: '待核对收款' },
  { value: 'awaiting_acceptance', label: '待接单' },
  { value: 'preparing', label: '制作中 / 待出餐' },
  { value: 'dining', label: '就餐中' },
  { value: 'cleaning', label: '待清台' },
  { value: 'exception', label: '异常' }
]

const STATUS_META = {
  available: { label: '空闲', tone: 'available', category: '空闲', nextAction: '可接待新顾客扫码点单' },
  reserved: { label: '已预订', tone: 'reserved', category: '已预订', nextAction: '顾客到店后开台点单' },
  ordering: { label: '点单中', tone: 'ordering', category: '用餐中', nextAction: '顾客正在选购，等待提交订单' },
  awaiting_payment: { label: '待付款', tone: 'payment', category: '用餐中', nextAction: '等待顾客完成付款' },
  awaiting_payment_confirmation: { label: '待核对收款', tone: 'confirmation', category: '用餐中', nextAction: '先核对实际到账，再确认收款' },
  awaiting_acceptance: { label: '待接单', tone: 'acceptance', category: '用餐中', nextAction: '尽快接单并安排出餐' },
  preparing: { label: '制作中 / 待出餐', tone: 'preparing', category: '用餐中', nextAction: '出餐后标记完成，桌台转入就餐中' },
  dining: { label: '就餐中', tone: 'dining', category: '用餐中', nextAction: '顾客离店后标记待清台' },
  cleaning: { label: '待清台', tone: 'cleaning', category: '待清台', nextAction: '清理完成后释放桌台' },
  exception: { label: '异常', tone: 'exception', category: '异常', nextAction: '查看订单并处理异常，确认后释放桌台' }
}

export const tableBoardStatusMeta = (status, table = null) => {
  const meta = STATUS_META[status]
  if (!meta) {
    return {
      label: '异常',
      tone: 'exception',
      category: '异常',
      nextAction: '状态无法识别，请查看订单并联系门店处理'
    }
  }
  if (status === 'ordering' && Number(table?.order_count || 0) > 0) {
    return {
      ...meta,
      label: table?.status_label || '加菜中',
      nextAction: '顾客正在就餐中加菜，等待提交新的加菜订单'
    }
  }
  if (status === 'dining' && Number(table?.order_count || 0) > 1) {
    return { ...meta, nextAction: '多轮订单已完成；顾客可继续加菜，离店后标记待清台' }
  }
  return meta
}

export const tableBoardOrders = (table) => {
  const orders = Array.isArray(table?.orders) && table.orders.length
    ? table.orders
    : (table?.order ? [table.order] : [])
  return [...orders].sort((a, b) => {
    const roundDelta = Number(a?.round || 0) - Number(b?.round || 0)
    if (roundDelta) return roundDelta
    return new Date(a?.created_at || 0) - new Date(b?.created_at || 0)
  })
}

const ACTIONABLE_ORDER_STATUSES = new Set([
  'pending', 'failed', 'payment_confirming', 'submitted', 'received', 'paid', 'accepted', 'preparing'
])

export const tableBoardPriorityOrder = (table) => {
  const orders = tableBoardOrders(table)
  if (table?.order && ACTIONABLE_ORDER_STATUSES.has(table.order.status)) return table.order
  const actionable = [...orders].reverse().find((order) => ACTIONABLE_ORDER_STATUSES.has(order?.status))
  if (actionable) return actionable
  if (table?.order) return table.order
  return [...orders].reverse().find((order) => order?.status === 'completed') || orders[orders.length - 1] || null
}

export const tableBoardSummary = (table) => ({
  orderCount: Number(table?.order_count || 0),
  itemCount: Number(table?.item_count || 0),
  receivedAmount: Number(table?.received_amount ?? table?.total_amount ?? 0),
  pendingAmount: Number(table?.pending_amount || 0),
  refundedAmount: Number(table?.refunded_amount || 0),
  cartItemCount: Number(table?.cart_item_count || 0),
  cartAmount: Number(table?.cart_amount || 0),
  isAddDishes: table?.status === 'ordering' && Number(table?.order_count || 0) > 0
})

export const filterTableBoardTables = (tables = [], filter = 'all') => {
  const rows = Array.isArray(tables) ? tables : []
  if (filter === 'all') return rows
  if (filter === 'attention') return rows.filter((table) => table?.attention)
  return rows.filter((table) => table?.status === filter)
}

export const tableBoardCounts = (tables = []) => {
  const rows = Array.isArray(tables) ? tables : []
  const counts = { all: rows.length, attention: 0 }
  for (const { value } of TABLE_BOARD_STATUSES) {
    if (value !== 'all' && value !== 'attention') counts[value] = 0
  }
  for (const table of rows) {
    if (table?.attention) counts.attention += 1
    if (Object.prototype.hasOwnProperty.call(counts, table?.status)) counts[table.status] += 1
    else counts.exception += 1
  }
  return counts
}

export const formatTableBoardDuration = (occupiedSince, now = Date.now()) => {
  if (!occupiedSince) return '未占用'
  const startedAt = new Date(occupiedSince).getTime()
  const current = now instanceof Date ? now.getTime() : Number(now)
  if (!Number.isFinite(startedAt) || !Number.isFinite(current)) return '时长未知'
  const minutes = Math.max(0, Math.floor((current - startedAt) / 60000))
  if (minutes < 1) return '刚刚占用'
  if (minutes < 60) return `已占用 ${minutes} 分钟`
  const hours = Math.floor(minutes / 60)
  const rest = minutes % 60
  return rest ? `已占用 ${hours} 小时 ${rest} 分钟` : `已占用 ${hours} 小时`
}

export const tableBoardAttentionKey = (table) => {
  if (!table?.attention) return ''
  return [
    table.table_no,
    table.status,
    table.order?.id || '',
    table.order?.status || '',
    table.order?.payment_status || '',
    table.order?.refund_status || '',
    table.order_count || 0,
    table.pending_amount || 0
  ].join(':')
}

export const findNewTableBoardAttention = (previousTables = [], nextTables = []) => {
  const previous = new Set((Array.isArray(previousTables) ? previousTables : [])
    .map(tableBoardAttentionKey)
    .filter(Boolean))
  return (Array.isArray(nextTables) ? nextTables : [])
    .filter((table) => {
      const key = tableBoardAttentionKey(table)
      return key && !previous.has(key)
    })
}

export const tableBoardActionLabel = (action, table = null) => {
  if (action === 'release_table' && Number(table?.order_count || 0) > 0) return '清空加菜购物车'
  return {
    view_order: '查看订单',
    confirm_payment: '核对收款',
    accept_order: '接单',
    complete_order: '出餐完成',
    print_receipt: '打印小票',
    mark_left: '顾客已离店',
    finish_cleaning: '清台完成',
    release_table: '释放桌台'
  }[action] || '处理'
}

// 五类桌台状态图例:颜色+文字双表达,不只靠颜色。已预订为视觉映射预留,
// 当前无预约业务状态时不会有桌台落入该类,不伪造预约功能。
export const TABLE_BOARD_LEGEND = [
  { category: '空闲', tone: 'available', hint: '可接待扫码' },
  { category: '已预订', tone: 'reserved', hint: '到店后开台' },
  { category: '用餐中', tone: 'dining', hint: '含点单/待付款/制作' },
  { category: '待清台', tone: 'cleaning', hint: '清理后释放' },
  { category: '异常', tone: 'exception', hint: '需商家处理' }
]
