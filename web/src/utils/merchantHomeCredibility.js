// H5-2C 首页数据可信度纯逻辑：桌台完整性、门店截断、范围标识、问候与去重文案。
// 只做诚实标注，不改变任何业务数据定义。

export const TABLE_STORE_CAP = 20

// 门店数量口径：接口 total 含 disabled，不能称启用总数；
// enabled 仅为已加载记录中过滤 disabled 后的数量。
export function storeScopeCompleteness({ total = null, loaded = 0, enabled = 0, participating = 0 } = {}) {
  const totalKnown = typeof total === 'number' && Number.isFinite(total) && total >= 0
  const unloaded = totalKnown && total > loaded
  const truncatedByCap = enabled > participating
  return {
    totalKnown,
    total: totalKnown ? total : null,
    loaded,
    enabled,
    participating,
    unloaded,
    truncatedByCap,
    // 下拉可选范围与桌台统计同源（前 20 家启用门店），任一截断即不完整。
    dropdownIncomplete: unloaded || truncatedByCap,
    incomplete: unloaded || truncatedByCap
  }
}

// 桌台四状态判定。partial 含部分门店失败与统计范围截断两种不完整；
// 刷新全失败且有旧数据时保留旧统计并标 stale，不清空成普通 error。
export function decideTableOverview({ participating = 0, succeeded = 0, failed = 0, scopeIncomplete = false, hasPrevious = false } = {}) {
  if (participating > 0 && succeeded === 0) {
    return hasPrevious
      ? { status: 'partial', keepPrevious: true, stale: true, complete: false }
      : { status: 'error', keepPrevious: false, stale: false, complete: false }
  }
  if (failed > 0 || scopeIncomplete) {
    return { status: 'partial', keepPrevious: false, stale: false, complete: false }
  }
  return { status: 'ready', keepPrevious: false, stale: false, complete: true }
}

// partial 文案：分母只用参与统计门店数（可靠），不编造启用总数。
export function tablePartialText({ succeeded = 0, failed = 0, participating = 0 } = {}) {
  if (failed > 0) return `桌台统计不完整：${succeeded}/${participating} 家门店读取成功，${failed} 家失败`
  return '桌台统计范围不完整，见下方说明'
}

export function storeTruncationText(scope) {
  if (!scope) return ''
  const parts = []
  if (scope.truncatedByCap) parts.push(`桌台仅统计前 ${scope.participating} 家启用门店（已加载启用 ${scope.enabled} 家）`)
  if (scope.unloaded) parts.push(`门店记录未全部加载（接口共 ${scope.total} 条，已加载 ${scope.loaded} 条，含停用门店）`)
  return parts.join('；')
}

const PERIOD_LABELS = { today: '今日', yesterday: '昨日', custom: '自定义日期' }

export function overviewScopeLabel({ storeId = 0, storeName = '', period = 'today', startDate = '', endDate = '' } = {}) {
  const store = storeId ? (storeName || `门店 ${storeId}`) : '全部门店'
  const range = period === 'custom' && startDate && endDate ? `${startDate} 至 ${endDate}` : (PERIOD_LABELS[period] || period)
  return `${store} · ${range}`
}

export function greetingForHour(hour) {
  if (hour >= 5 && hour < 12) return '早上好'
  if (hour >= 12 && hour < 18) return '下午好'
  if (hour >= 18 && hour < 23) return '晚上好'
  return '夜深了'
}

// 简报只给结论，待处理数字只在横条与角标出现。
export function briefPendingText(alertTotal) {
  return alertTotal > 0 ? '今日已有经营记录，有待处理订单，先处理待办再看建议。' : '今日经营记录已更新，当前没有待处理订单。'
}
