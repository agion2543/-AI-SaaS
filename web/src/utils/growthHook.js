export const growthHookFromDiagnostics = (d) => {
  if (!d) return null
  if (Number(d.dormant_customer_count) > 0) return { source: 'dormant_customers', title: `${d.dormant_customer_count} 位顾客已 31 天未复购`, text: '基础版只显示人数；增长版可查看名单与唤醒草稿。' }
  if (Number(d.product_issue_count) > 0) return { source: 'product_issue', title: `${d.product_issue_count} 件商品近30天销量偏低`, text: '增长版可查看商品体检与处理建议，基础订单不受影响。' }
  if (Number(d.accumulated_customer_count) >= 5) return { source: 'accumulated_customers', title: `已积累 ${d.accumulated_customer_count} 位顾客`, text: '增长版可查看顾客名单、复购与沉睡分层。' }
  if (Number(d.history_order_count) > 0) return { source: 'history', title: `30天前已有 ${d.history_order_count} 单历史订单`, text: '基础版查看近30天；增长版可查看更长历史与同环比。' }
  if (Number(d.recent_30d_order_count) >= 10) return { source: 'recent_orders', title: `近30天已有 ${d.recent_30d_order_count} 单`, text: '增长版可查看商品体检、每日总结与同环比。' }
  return null
}
export const hookDismissedRecently = (storage, source, now = Date.now(), days = 7) => {
  try { return now - Number(storage.getItem(`growth-hook-dismissed:${source}`) || 0) < days * 864e5 } catch { return false }
}
// Paid renewal reminder stages: one light banner only, each stage can be
// dismissed for 3 days; entering the next stage reminds again. Expired
// explains read-only scope without blocking core viewing.
export const renewalHookFromMerchant = (merchant = {}, now = Date.now()) => {
  if (merchant.subscription_status !== 'active') return null
  const expiry = merchant.subscription_expire_at || merchant.subscription_expired_at
  const expiresAt = expiry ? new Date(expiry).getTime() : NaN
  if (!Number.isFinite(expiresAt)) return null
  const days = Math.ceil((expiresAt - now) / 864e5)
  if (days <= 0) return { source: 'renewal_expired', days, title: '订阅已到期，当前只读查看', text: '历史订单、顾客、优惠券与经营系统记录可查看；经营处理续费后恢复。' }
  if (days > 14) return null
  const stage = days > 7 ? 14 : days > 3 ? 7 : days > 1 ? 3 : 1
  return { source: `renewal_${stage}d`, days, title: `增长版还有 ${days} 天到期`, text: '提前续费可避免到期后进入只读；当前经营操作不受影响。' }
}
export const dismissGrowthHook = (storage, source, now = Date.now()) => {
  try { storage.setItem(`growth-hook-dismissed:${source}`, String(now)) } catch {}
}
export const subscriptionSourceCopy = (source) => ({
  dormant_customers: '解锁沉睡顾客名单与唤醒草稿，只显示系统记录，不自动发送消息。',
  accumulated_customers: '解锁顾客名单、复购与沉睡分层，手机号按规则脱敏展示。',
  recent_orders: '解锁商品体检、每日经营总结与更长历史同环比。',
  second_store: '基础版包含 1 家门店；增长版可开通多门店。',
  history: '基础版查看近30天；增长版解锁更长历史与同环比。',
  product_issue: '解锁商品体检，查看滞销与未动销商品及处理建议。',
  renewal_14d: '增长版即将到期，提前续费避免进入只读。', renewal_7d: '增长版即将到期，提前续费避免进入只读。',
  renewal_3d: '增长版即将到期，提前续费避免进入只读。', renewal_1d: '增长版即将到期，提前续费避免进入只读。',
  renewal_expired: '订阅已到期，续费后恢复经营处理。'
}[source] || '增长版包含顾客经营、活动效果、经营分析与多门店。')
export const paymentConfigStatus = (config = {}) => {
  const hasQr = Boolean(config.alipay_qr_code || config.wechat_qr_code)
  if (!config.id || !hasQr) return { key: 'missing', label: '未配置', next: '上传商家自己的收款码并保存提交审核。' }
  if (config.audit_status === 'rejected') return { key: 'rejected', label: '审核被拒绝', next: config.audit_remark || '按审核备注修改后重新提交。' }
  if (config.audit_status === 'approved' && config.status === 'enabled') return { key: 'enabled', label: '已启用', next: '顾客付款页会展示商家收款码，商家仍须核对实际到账。' }
  return { key: 'pending', label: '待审核', next: '等待平台审核启用；启用前顾客端不会展示收款码。' }
}
