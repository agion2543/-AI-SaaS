export const growthHookFromDiagnostics = (d) => {
  if (!d) return null
  if (Number(d.dormant_customer_count) > 0) return { source: 'dormant_customers', title: `${d.dormant_customer_count} 位顾客已 31 天未复购`, text: '基础版只显示人数；增长版可查看名单与唤醒草稿。' }
  if (Number(d.accumulated_customer_count) > 0) return { source: 'accumulated_customers', title: `已积累 ${d.accumulated_customer_count} 位顾客`, text: '增长版可查看顾客名单、复购与沉睡分层。' }
  if (Number(d.recent_30d_order_count) >= 10) return { source: 'recent_orders', title: `近30天已有 ${d.recent_30d_order_count} 单`, text: '增长版可查看商品体检、每日总结与同环比。' }
  return null
}
export const hookDismissedRecently = (storage, source, now = Date.now()) => {
  try { return now - Number(storage.getItem(`growth-hook-dismissed:${source}`) || 0) < 7 * 864e5 } catch { return false }
}
export const dismissGrowthHook = (storage, source, now = Date.now()) => {
  try { storage.setItem(`growth-hook-dismissed:${source}`, String(now)) } catch {}
}
export const subscriptionSourceCopy = (source) => ({
  dormant_customers: '解锁沉睡顾客名单与唤醒草稿，只显示系统记录，不自动发送消息。',
  accumulated_customers: '解锁顾客名单、复购与沉睡分层，手机号按规则脱敏展示。',
  recent_orders: '解锁商品体检、每日经营总结与更长历史同环比。',
  second_store: '基础版包含 1 家门店；增长版可开通多门店。',
  history: '基础版查看近30天；增长版解锁更长历史与同环比。'
}[source] || '增长版包含顾客经营、活动效果、经营分析与多门店。')
export const paymentConfigStatus = (config = {}) => {
  const hasQr = Boolean(config.alipay_qr_code || config.wechat_qr_code)
  if (!config.id || !hasQr) return { key: 'missing', label: '未配置', next: '上传商家自己的收款码并保存提交审核。' }
  if (config.audit_status === 'rejected') return { key: 'rejected', label: '审核被拒绝', next: config.audit_remark || '按审核备注修改后重新提交。' }
  if (config.audit_status === 'approved' && config.status === 'enabled') return { key: 'enabled', label: '已启用', next: '顾客付款页会展示商家收款码，商家仍须核对实际到账。' }
  return { key: 'pending', label: '待审核', next: '等待平台审核启用；启用前顾客端不会展示收款码。' }
}
