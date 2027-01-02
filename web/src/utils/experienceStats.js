// Aggregation helpers for merchant experience-share statistics.
// Event types may carry a source prefix: order_*, external_*, plain = table manual.
export const EXPERIENCE_SOURCES = [
  { key: 'table', label: '桌牌手动' },
  { key: 'order', label: '商擎订单' },
  { key: 'external', label: '外部订单' },
]
export const EXPERIENCE_METRICS = [
  { key: 'entry_viewed', label: '入口打开' },
  { key: 'draft_prepared', label: '草稿整理' },
  { key: 'platform_clicked', label: '平台跳转' },
  { key: 'flow_finished', label: '流程结束' },
  { key: 'entry_clicked', label: '入口点击' },
  { key: 'coupon_claimed', label: '领券登记' },
  { key: 'coupon_redeemed', label: '手动核销确认' },
  { key: 'feedback_submitted', label: '私下反馈' },
]
// Coupon claim/redeem belong to the Shangqing coupon system; the
// zhongcaoka standalone plan has no coupon config or redemption
// (backend rejects both), so its overview/stats must not show them.
export const EXPERIENCE_COUPON_METRIC_KEYS = ['coupon_claimed', 'coupon_redeemed']
export function visibleExperienceMetrics(zhongcaokaOnly = false) {
  return zhongcaokaOnly
    ? EXPERIENCE_METRICS.filter(m => !EXPERIENCE_COUPON_METRIC_KEYS.includes(m.key))
    : EXPERIENCE_METRICS
}
export function splitEventType(eventType) {
  const t = String(eventType || '')
  if (t.startsWith('order_')) return { source: 'order', type: t.slice(6) }
  if (t.startsWith('external_')) return { source: 'external', type: t.slice(9) }
  return { source: 'table', type: t }
}
export function metricTotal(rows, metric) {
  return (rows || []).reduce((sum, r) => sum + (splitEventType(r.event_type).type === metric ? Number(r.count) || 0 : 0), 0)
}
export function sourceTotals(rows) {
  return EXPERIENCE_SOURCES.map(s => {
    const mine = (rows || []).filter(r => splitEventType(r.event_type).source === s.key)
    return { ...s, entry: metricTotal(mine, 'entry_viewed'), draft: metricTotal(mine, 'draft_prepared'), click: metricTotal(mine, 'platform_clicked') }
  })
}
// Build last-N-days series (oldest first) for one metric from daily rows.
export function dailySeries(daily, metric, days, today = new Date()) {
  const byDay = {}
  for (const r of daily || []) {
    if (splitEventType(r.event_type).type !== metric) continue
    const day = String(r.day || '').slice(0, 10)
    byDay[day] = (byDay[day] || 0) + (Number(r.count) || 0)
  }
  const out = []
  for (let i = days - 1; i >= 0; i--) {
    const d = new Date(today); d.setDate(d.getDate() - i)
    const key = [d.getFullYear(), String(d.getMonth() + 1).padStart(2, '0'), String(d.getDate()).padStart(2, '0')].join('-')
    out.push({ day: key, label: (d.getMonth() + 1) + '/' + d.getDate(), count: byDay[key] || 0 })
  }
  return out
}
export function configCompleteness({ enabled, platformCount, hasDeskUrl }) {
  const items = [
    { key: 'enabled', label: '已开启种草卡', done: Boolean(enabled) },
    { key: 'platform', label: '已配置平台链接', done: platformCount > 0 },
    { key: 'desk', label: '桌牌入口已生成', done: Boolean(hasDeskUrl) },
  ]
  return { items, percent: Math.round(items.filter(i => i.done).length / items.length * 100) }
}

// Funnel stages in customer-journey order. Counts are recorded actions
// only; platform jump never means publication or a sale.
export const EXPERIENCE_FUNNEL_STAGES = [
  { key: 'entry_viewed', label: '扫码打开' },
  { key: 'entry_clicked', label: '入口点击' },
  { key: 'draft_prepared', label: '分享整理' },
  { key: 'platform_clicked', label: '平台跳转' },
  { key: 'coupon_claimed', label: '领券登记' },
  { key: 'coupon_redeemed', label: '核销确认' },
  { key: 'feedback_submitted', label: '私下反馈' },
]
export function funnelStages(rows, source = '', zhongcaokaOnly = false) {
  const mine = source ? (rows || []).filter(r => splitEventType(r.event_type).source === source) : (rows || [])
  const stages = zhongcaokaOnly
    ? EXPERIENCE_FUNNEL_STAGES.filter(s => !EXPERIENCE_COUPON_METRIC_KEYS.includes(s.key))
    : EXPERIENCE_FUNNEL_STAGES
  let first = 0; let prev = 0
  return stages.map((stage, i) => {
    const count = metricTotal(mine, stage.key)
    if (i === 0) first = count
    const out = { ...stage, count,
      rateFromPrevious: prev > 0 ? count / prev * 100 : 0,
      rateFromEntry: first > 0 ? count / first * 100 : 0 }
    prev = count
    return out
  })
}
export function formatRate(rate) {
  const n = Number(rate) || 0
  return (n >= 100 ? Math.round(n) : n.toFixed(1)) + '%'
}

// One-sentence rule conclusion for the stats tab. Counts are recorded
// actions only: a platform jump never means a published review or a sale.
export function experienceConclusion(rows, previousRows = null) {
  const entry = metricTotal(rows, 'entry_viewed')
  const draft = metricTotal(rows, 'draft_prepared')
  const click = metricTotal(rows, 'platform_clicked')
  const feedback = metricTotal(rows, 'feedback_submitted')
  if (!entry && !draft && !click && !feedback) {
    return '所选周期暂无已记录操作，先确认桌牌已摆放且种草卡已开启，再观察顾客是否扫码。'
  }
  let main
  if (entry > 0 && draft === 0) {
    main = `所选周期有 ${entry} 次入口打开、尚无草稿整理记录，顾客多停在第一步，可先检查菜品是否齐全、入口是否好找`
  } else if (draft > 0 && click === 0) {
    main = `所选周期有 ${draft} 次草稿整理、尚无平台跳转记录，可先检查平台链接是否配置正确`
  } else if (entry > 0) {
    main = `所选周期 ${entry} 次入口打开、${draft} 次草稿整理、${click} 次平台跳转（跳转不代表已发布），打开到跳转为 ${formatRate(click / entry * 100)}`
  } else {
    main = `所选周期有 ${draft} 次草稿整理、${click} 次平台跳转（跳转不代表已发布），入口打开记录不足，暂不计算转化率`
  }
  if (Array.isArray(previousRows)) {
    const prevEntry = metricTotal(previousRows, 'entry_viewed')
    if (prevEntry > 0 && entry !== prevEntry) {
      main += `，入口打开较前一等长周期${entry > prevEntry ? '增加' : '减少'} ${Math.abs(entry - prevEntry)} 次`
    }
  }
  if (feedback > 0) main += `；另有 ${feedback} 次私下反馈记录，建议先处理未处理项`
  return main + '。'
}
