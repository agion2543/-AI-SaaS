export const MERCHANT_ORDER_ALERT_SOUND_STORAGE_KEY = 'merchant_order_alert_sound_enabled'
export const MERCHANT_ORDER_ALERT_SOUND_EVENT = 'merchant-order-alert-sound-changed'
export const MERCHANT_ORDER_ALERT_VISIBLE_POLL_MS = 8000
export const MERCHANT_ORDER_ALERT_HIDDEN_POLL_MS = 60000
export const MERCHANT_ORDER_ALERT_FAILURE_RETRY_MS = 15000

const nonNegativeInteger = (value) => {
  const number = Number(value || 0)
  return Number.isFinite(number) && number > 0 ? Math.floor(number) : 0
}

// API envelope is {code,message,data:{summary}}; the http interceptor
// unwraps one level, but accept every nesting so a wrapper change can
// never silently turn a 200 into 订单提醒读取失败.
export const extractMerchantOrderAlertSummary = (payload) =>
  payload?.data?.summary || payload?.summary || payload?.data || payload || {}

export const normalizeMerchantOrderAlertSummary = (payload) => {
  const summary = extractMerchantOrderAlertSummary(payload)
  const alerts = Array.isArray(summary.alerts) ? summary.alerts.filter((item) => item?.id && item?.status) : []
  const paymentConfirmation = nonNegativeInteger(summary.payment_confirmation)
  const acceptance = nonNegativeInteger(summary.acceptance)
  const fulfillment = nonNegativeInteger(summary.fulfillment)
  const countedTotal = paymentConfirmation + acceptance + fulfillment
  return {
    total: Math.max(nonNegativeInteger(summary.total), countedTotal),
    payment_confirmation: paymentConfirmation,
    acceptance,
    fulfillment,
    earliest: summary.earliest || null,
    latest: summary.latest || alerts[0] || null,
    alerts,
    generated_at: summary.generated_at || null
  }
}

export const merchantOrderAlertBadgeText = (total) => {
  const count = nonNegativeInteger(total)
  if (!count) return ''
  return count > 99 ? '99+' : String(count)
}

export const merchantOrderAlertCategoryLabel = (category) => ({
  payment_confirmation: '待核对收款',
  acceptance: '待接单',
  fulfillment: '制作中 / 待出餐'
}[category] || '待处理')

export const merchantOrderAlertSummaryText = (summary, { expired = false } = {}) => {
  const normalized = normalizeMerchantOrderAlertSummary(summary)
  if (!normalized.total) return ''
  const parts = []
  if (normalized.payment_confirmation) parts.push(`待核对收款 ${normalized.payment_confirmation} 单`)
  if (normalized.acceptance) parts.push(`待接单 ${normalized.acceptance} 单`)
  if (normalized.fulfillment) parts.push(`制作中 / 待出餐 ${normalized.fulfillment} 单`)
  const prefix = expired ? '只读提醒：' : '有待处理订单：'
  const suffix = expired ? '。订阅到期后不能处理，请续费后恢复。' : '。点击查看并处理。'
  return `${prefix}${parts.join('，')}${suffix}`
}

export const merchantOrderAlertKey = (alert) => {
  if (!alert?.id || !alert?.status) return ''
  return `${alert.id}:${alert.status}`
}

export const findNewMerchantOrderSoundAlerts = (previousKeys, previousOrderIds, alerts = [], { initialized = true } = {}) => {
  if (!initialized) return []
  const seenKeys = previousKeys instanceof Set ? previousKeys : new Set(previousKeys || [])
  const seenOrderIds = previousOrderIds instanceof Set ? previousOrderIds : new Set(previousOrderIds || [])
  return (Array.isArray(alerts) ? alerts : []).filter((alert) => {
    const key = merchantOrderAlertKey(alert)
    if (!key || seenKeys.has(key)) return false
    if (alert.category === 'payment_confirmation' || alert.category === 'acceptance') return true
    // A directly auto-accepted order first appears in fulfillment and should
    // still alert once. Moving an already-seen order from acceptance to
    // fulfillment must not sound again.
    return alert.category === 'fulfillment' && !seenOrderIds.has(String(alert.id))
  })
}

export const merchantOrderAlertPollDelay = (hidden) =>
  hidden ? MERCHANT_ORDER_ALERT_HIDDEN_POLL_MS : MERCHANT_ORDER_ALERT_VISIBLE_POLL_MS

export const merchantOrderAlertRetryDelay = (failed, hidden) =>
  failed ? MERCHANT_ORDER_ALERT_FAILURE_RETRY_MS : merchantOrderAlertPollDelay(hidden)

export const readMerchantOrderAlertSoundPreference = (storage) => {
  try {
    return storage?.getItem(MERCHANT_ORDER_ALERT_SOUND_STORAGE_KEY) === '1'
  } catch {
    return false
  }
}

export const writeMerchantOrderAlertSoundPreference = (storage, enabled) => {
  try {
    storage?.setItem(MERCHANT_ORDER_ALERT_SOUND_STORAGE_KEY, enabled ? '1' : '0')
    if (typeof window !== 'undefined' && typeof window.dispatchEvent === 'function' && typeof CustomEvent !== 'undefined') {
      window.dispatchEvent(new CustomEvent(MERCHANT_ORDER_ALERT_SOUND_EVENT, { detail: { enabled: Boolean(enabled) } }))
    }
    return true
  } catch {
    return false
  }
}

export const shouldPollMerchantOrderAlerts = ({ hasToken = false, accessState = '', pendingOnboarding = false } = {}) =>
  Boolean(hasToken && !pendingOnboarding && (['active', 'free', 'expired'].includes(accessState)))
