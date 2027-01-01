// 种草卡奖励前端工具：状态文案、幂等键生命周期（rev4.1 §3/§4）。
export const REWARD_STATUS = {
  pending: '待商家交付', completed: '商家已确认交付', rejected: '商家已拒绝',
  cancelled: '已取消', expired: '已过期',
}
export const rewardStatusLabel = s => REWARD_STATUS[s] || '状态未知'
export const formatRewardTime = v => {
  if (!v) return '—'
  const d = new Date(v)
  return Number.isNaN(d.getTime()) ? '—' : d.toLocaleString('zh-CN', { hour12: false })
}
// 未完成申请记录：sessionStorage 保存幂等键+参数，刷新/重进原键重试；
// 确定结果后清理。手机号仅随未完成请求临时保存，不进 URL/日志。
const pendingKey = storeId => `sq_reward_pending_${storeId}`
const tokenKey = storeId => `sq_reward_token_${storeId}`
export function loadPendingClaim(storeId, storage = sessionStorage) {
  try { return JSON.parse(storage.getItem(pendingKey(storeId)) || 'null') } catch { return null }
}
export function savePendingClaim(storeId, record, storage = sessionStorage) {
  try { storage.setItem(pendingKey(storeId), JSON.stringify(record)) } catch { /* 降级：仅内存防连点 */ }
}
export function clearPendingClaim(storeId, storage = sessionStorage) {
  try { storage.removeItem(pendingKey(storeId)) } catch { /* noop */ }
}
export function saveClaimToken(storeId, token, storage = sessionStorage) {
  try { storage.setItem(tokenKey(storeId), token) } catch { /* noop */ }
}
export function loadClaimToken(storeId, storage = sessionStorage) {
  try { return storage.getItem(tokenKey(storeId)) || '' } catch { return '' }
}
export const newIdempotencyKey = () =>
  (globalThis.crypto?.randomUUID ? crypto.randomUUID() : `rk-${Date.now()}-${Math.random().toString(16).slice(2)}`)
// 确定性失败（4xx 业务拒绝）清理未完成记录；网络/超时/5xx 保留原键重试。
export const isDeterministicFailure = err => {
  const s = err?.response?.status
  return s >= 400 && s < 500 && s !== 408 && s !== 429
}
