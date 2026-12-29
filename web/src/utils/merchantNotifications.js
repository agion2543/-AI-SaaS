export const merchantNotificationKindLabel = (kind) => ({
  announcement: '平台公告', order: '订单提醒', ticket: '工单进展', subscription: '订阅提醒'
}[kind] || '通知')

export const merchantNotificationReadKey = (storage) => {
  let identity = ''
  try { identity = JSON.parse(storage?.getItem('merchant_profile') || 'null')?.id || '' } catch {}
  return `merchant_notifications_read:${identity || 'current'}`
}
export const readMerchantNotificationIds = (storage) => {
  try {
    const rows = JSON.parse(storage?.getItem(merchantNotificationReadKey(storage)) || '[]')
    return new Set(Array.isArray(rows) ? rows.filter(Boolean) : [])
  } catch { return new Set() }
}
export const unreadMerchantNotificationCount = (items, storage) => {
  const read = readMerchantNotificationIds(storage)
  return (items || []).filter((item) => item?.id && !read.has(item.id)).length
}
export const markMerchantNotificationsRead = (items, storage) => {
  const ids = [...new Set((items || []).map((item) => item?.id).filter(Boolean))].slice(0, 200)
  try { storage?.setItem(merchantNotificationReadKey(storage), JSON.stringify(ids)) } catch {}
  return ids
}
export const merchantNotificationBadge = (count) => count > 99 ? '99+' : count > 0 ? String(count) : ''

// No mobile_path = informational only; never navigate to undefined.
export const merchantNotificationMobilePath = (row) =>
  typeof row?.mobile_path === 'string' && row.mobile_path.startsWith('/m/') ? row.mobile_path : ''
