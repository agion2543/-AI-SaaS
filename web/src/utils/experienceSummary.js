// 种草卡商家端闭环摘要：只展示系统记录次数，平台跳转是点击记录，
// 不称已发布或成交；领券登记与核销确认分开。
const n = (v) => Math.max(0, Number(v) || 0)

export function normalizeExperienceSummary(data) {
  if (!data || typeof data !== 'object') return null
  const day = (d) => ({
    viewed: n(d?.entry_viewed), drafted: n(d?.draft_prepared),
    jumped: n(d?.platform_clicked), claimed: n(d?.coupon_claimed),
    redeemed: n(d?.coupon_redeemed), feedback: n(d?.feedback_submitted),
  })
  return {
    enabled: Boolean(data.enabled),
    yesterday: day(data.yesterday), today: day(data.today),
    pendingFeedback: n(data.pending_feedback), pendingCoupons: n(data.pending_coupons),
  }
}

export function experienceYesterdayLine(s) {
  if (!s?.enabled) return ''
  const y = s.yesterday
  return `种草卡昨日：扫码 ${y.viewed} · 分享整理 ${y.drafted} · 平台跳转 ${y.jumped}（点击记录，不代表已发布）· 领券 ${y.claimed} · 核销 ${y.redeemed}`
}

export function experienceTodayLine(s) {
  if (!s?.enabled) return '尚未开启种草卡'
  const t = s.today
  return `今日扫码 ${t.viewed} · 整理 ${t.drafted} · 跳转 ${t.jumped} · 领券 ${t.claimed} · 核销 ${t.redeemed}`
}

export function experiencePendingItems(s) {
  if (!s?.enabled) return []
  const items = []
  if (s.pendingFeedback > 0) items.push({
    key: 'feedback', title: `私下反馈待处理 ${s.pendingFeedback} 条`,
    detail: '顾客留言先跟店里沟通，点击去处理', to: '/m/merchant/experience-share?tab=feedback',
  })
  if (s.pendingCoupons > 0) items.push({
    key: 'coupons', title: `已领未核销券 ${s.pendingCoupons} 张`,
    detail: '顾客到店出示券码后核销确认', to: '/m/merchant/experience-share?tab=stats',
  })
  return items
}
