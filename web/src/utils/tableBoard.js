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
  available: { label: '空闲', tone: 'available', nextAction: '可接待新顾客扫码点单' },
  ordering: { label: '点单中', tone: 'ordering', nextAction: '顾客正在选购，等待提交订单' },
  awaiting_payment: { label: '待付款', tone: 'payment', nextAction: '等待顾客完成付款' },
  awaiting_payment_confirmation: { label: '待核对收款', tone: 'confirmation', nextAction: '先核对实际到账，再确认收款' },
  awaiting_acceptance: { label: '待接单', tone: 'acceptance', nextAction: '尽快接单并安排出餐' },
  preparing: { label: '制作中 / 待出餐', tone: 'preparing', nextAction: '出餐后标记完成，桌台转入就餐中' },
  dining: { label: '就餐中', tone: 'dining', nextAction: '顾客离店后标记待清台' },
  cleaning: { label: '待清台', tone: 'cleaning', nextAction: '清理完成后释放桌台' },
  exception: { label: '异常', tone: 'exception', nextAction: '查看订单并处理异常，确认后释放桌台' }
}

export const tableBoardStatusMeta = (status) => STATUS_META[status] || {
  label: '异常',
  tone: 'exception',
  nextAction: '状态无法识别，请查看订单并联系门店处理'
}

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
    table.order?.refund_status || ''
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

export const tableBoardActionLabel = (action) => ({
  view_order: '查看订单',
  confirm_payment: '核对收款',
  accept_order: '接单',
  complete_order: '出餐完成',
  print_receipt: '打印小票',
  mark_left: '顾客已离店',
  finish_cleaning: '清台完成',
  release_table: '释放桌台'
}[action] || '处理')
