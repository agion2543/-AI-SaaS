// P3 经营看板纯函数：偏差、标签、状态流转。金额格式化复用
// aiCostControl.js 的 formatCents（分转元），本文件不另造口径。
import { formatCents } from './aiCostControl.js'

// opsDeviationPercent returns the completion rate of actual vs target as a
// rounded integer percent, or null when no target was set. Over 100 is
// allowed (over-achieved) and shown as-is.
export function opsDeviationPercent(actual, target) {
  const a = Number(actual) || 0
  const t = Number(target) || 0
  if (t <= 0) return null
  return Math.round((a * 100) / t)
}

// opsDeviationText renders the completion rate for the postmortem table.
export function opsDeviationText(actual, target) {
  const pct = opsDeviationPercent(actual, target)
  if (pct === null) return '未设目标'
  return `完成率 ${pct}%`
}

// opsDeviationType maps the rate to an Element Plus tag type: green when
// the target is met, orange when close (60-99%), red when far below.
export function opsDeviationType(actual, target) {
  const pct = opsDeviationPercent(actual, target)
  if (pct === null) return 'info'
  if (pct >= 100) return 'success'
  if (pct >= 60) return 'warning'
  return 'danger'
}

// opsPeriodComparisonText renders a backend-computed equal-period change.
// A zero previous period never becomes a percentage: positive current data
// is 新增, and two empty periods are 暂无可比数据.
export function opsPeriodComparisonText(metric) {
  const current = Number(metric?.current || 0)
  const previous = Number(metric?.previous || 0)
  if (metric?.comparison_state === 'no_data' || (previous === 0 && current === 0)) return '暂无可比数据'
  if (metric?.comparison_state === 'new' || previous === 0) return '新增'
  const percent = Number(metric?.change_percent)
  if (!Number.isFinite(percent)) return '暂无可比数据'
  if (percent === 0) return '与上一周期持平'
  return `${percent > 0 ? '较上一周期增长' : '较上一周期下降'} ${Math.abs(percent).toFixed(1)}%`
}

export function opsPeriodComparisonTone(metric, { lowerIsBetter = false } = {}) {
  const delta = Number(metric?.delta || 0)
  if (!delta || metric?.comparison_state === 'no_data') return 'muted'
  const improved = lowerIsBetter ? delta < 0 : delta > 0
  return improved ? 'positive' : 'negative'
}

// opsProductStatusLabel maps a product-health status to its display name.
export function opsProductStatusLabel(status) {
  switch (status) {
    case 'bestseller':
      return '畅销'
    case 'normal':
      return '正常'
    case 'slow':
      return '滞销'
    case 'unsold':
      return '未动销'
    default:
      return '未知'
  }
}

// opsProductStatusType maps a product-health status to a tag type.
export function opsProductStatusType(status) {
  switch (status) {
    case 'bestseller':
      return 'success'
    case 'normal':
      return ''
    case 'slow':
      return 'warning'
    case 'unsold':
      return 'danger'
    default:
      return 'info'
  }
}

// opsSuggestionStatusLabel maps a suggestion-execution status to its name.
export function opsSuggestionStatusLabel(status) {
  switch (status) {
    case 'pending':
      return '待处理'
    case 'adopted':
      return '已采纳'
    case 'ignored':
      return '已忽略'
    case 'executed':
      return '已执行'
    default:
      return '未知'
  }
}

// opsNextSuggestionActions returns the legal next actions for a suggestion
// in this status (pending → adopt/ignore, adopted → execute, terminal
// states → none), mirroring the backend state machine.
export function opsNextSuggestionActions(status) {
  switch (status) {
    case 'pending':
      return [
        { status: 'adopted', label: '采纳' },
        { status: 'ignored', label: '忽略' },
      ]
    case 'adopted':
      return [{ status: 'executed', label: '标记已执行' }]
    default:
      return []
  }
}

// opsDormantTierLabel maps a dormant tier key to its display name.
export function opsDormantTierLabel(tier) {
  switch (tier) {
    case 'light':
      return '轻度沉睡'
    case 'medium':
      return '中度沉睡'
    case 'deep':
      return '深度沉睡'
    default:
      return '未知'
  }
}

// opsDormantTierName maps a dormant tier key to its full display name with
// the day range, matching OpsDormantCustomers tier_name on the backend
// (internal/service/ops_dashboard_service.go). The tier itself is always
// backend-computed from last_paid_at in Beijing calendar days; the frontend
// never recomputes it.
export function opsDormantTierName(tier) {
  switch (tier) {
    case 'light':
      return '轻度沉睡（31–60 天未到店）'
    case 'medium':
      return '中度沉睡（61–90 天未到店）'
    case 'deep':
      return '深度沉睡（91 天以上未到店）'
    default:
      return ''
  }
}

// opsDormantDraft returns the wake-up draft template for a dormant tier,
// verbatim from OpsDormantCustomers (internal/service/ops_dashboard_service.go).
// It is a template only: the benefit after “可享” is deliberately left blank
// for the merchant to fill in. Never edit this text to promise a concrete
// benefit, and never use it to write a customer review.
export function opsDormantDraft(tier) {
  switch (tier) {
    case 'light':
      return '好久不见！最近店里上了新品，凭这条消息到店可享，欢迎回来尝尝。'
    case 'medium':
      return '好久没见你啦，最近店里换了新菜单，凭这条消息到店可享，等你回来。'
    case 'deep':
      return '很久没见了，不知道你最近怎么样。店里最近，凭这条消息到店可享，有空回来坐坐。'
    default:
      return ''
  }
}

// opsCustomerSegmentLabel is the display label for one customer-list row.
// Dormant tier (backend field) wins; only non-dormant rows split into
// 新客 (exactly 1 paid order) / 常客 (>= 2 paid orders).
export function opsCustomerSegmentLabel(row) {
  const tierName = opsDormantTierName(row?.dormant_tier)
  if (tierName) return tierName
  return Number(row?.order_count) >= 2 ? '常客' : '新客'
}

// opsCustomerSegmentType maps a customer row to an Element Plus tag type.
export function opsCustomerSegmentType(row) {
  switch (row?.dormant_tier) {
    case 'light':
      return 'warning'
    case 'medium':
      return 'warning'
    case 'deep':
      return 'danger'
    default:
      return Number(row?.order_count) >= 2 ? 'success' : ''
  }
}

// opsSourceLabel translates internal suggestion sources into merchant-facing
// language. Unknown non-empty sources are preserved rather than invented.
export function opsSourceLabel(source) {
  switch (String(source || '').trim()) {
    case 'system':
      return '系统根据经营数据生成'
    case 'daily_summary':
      return '每日经营总结'
    case 'product_health':
      return '商品体检'
    case 'dormant_customers':
      return '沉睡顾客分层'
    case 'campaign_postmortem':
      return '活动复盘'
    case 'customer_wake_light':
    case 'customer_wake_medium':
    case 'customer_wake_deep':
      return '沉睡顾客唤醒记录'
    default:
      return String(source || '').trim() || '系统记录'
  }
}

// opsVisibleText cleans known internal table names from suggestion snapshots
// already stored in the database, without rewriting the merchant's meaning.
export function opsVisibleText(value) {
  return String(value || '')
    .replaceAll('order_items 明细', '订单商品明细')
    .replaceAll('order_items', '订单商品明细')
    .replaceAll('复盘快照', '活动复盘记录')
}

export function opsCouponRedemptionText(coupons) {
  if (!coupons || !Number(coupons.issued)) return '暂无发放记录'
  const rate = Number(coupons.redemption_rate)
  return Number.isFinite(rate) ? `核销率 ${rate.toFixed(1)}%` : '暂无可比数据'
}

export function opsWakeStatusLabel(status) {
  switch (status) {
    case 'pending': return '待确认'
    case 'adopted': return '商家已确认'
    case 'executed': return '商家已自行联系'
    case 'ignored': return '本轮忽略'
    default: return '未知'
  }
}

// opsTodayDate returns today's date (Asia/Shanghai) as YYYY-MM-DD for the
// daily summary date input default.
export function opsTodayDate() {
  return new Date().toLocaleDateString('en-CA', { timeZone: 'Asia/Shanghai' })
}

// opsAnomalySeverityType maps a rule-stats severity to an Element Plus /
// Vant tag type. Severity itself is backend rule statistics, never a model
// judgement.
export function opsAnomalySeverityType(severity) {
  switch (severity) {
    case 'high': return 'danger'
    case 'medium': return 'warning'
    case 'low': return 'info'
    default: return 'success'
  }
}

// opsExplanationLabel keeps model explanation and template fallback visibly
// distinct; a template must never be presented as model output.
export function opsExplanationLabel(explanation) {
  if (explanation?.generated_by === 'ai' && !explanation?.fallback) return '模型解释'
  return '模板兜底'
}

// opsHealthTop3 builds the first-screen 本店体检 conclusion from the two
// existing own-store payloads only: anomaly-review (rule statistics over
// the last 30 days) and period-comparisons (equal-length own-history
// periods). It never compares against other merchants or any external
// average, never pads the list to three when fewer real problems exist,
// and never calls an empty store healthy: with no comparable trade data
// the conclusion is 数据不足. Period declines below 10% are treated as
// noise and left to the 同环比 detail below; a zero previous period
// (新增/暂无可比数据) is never turned into a decline.
const OPS_HEALTH_SEVERITY_BASE = { high: 300, medium: 200, low: 100 }

export function opsHealthTop3({ anomalyReview, periodComparisons } = {}) {
  const candidates = []

  const anomalies = Array.isArray(anomalyReview?.anomalies) ? anomalyReview.anomalies : []
  anomalies.forEach((item, index) => {
    const base = OPS_HEALTH_SEVERITY_BASE[item?.severity]
    if (!base || !item.title) return
    const windowDays = Number(anomalyReview.window_days) || 30
    const asOf = anomalyReview.as_of_date ? `，截至 ${anomalyReview.as_of_date}` : ''
    candidates.push({
      key: `anomaly-${item.key || index}`,
      title: item.title,
      severity: item.severity,
      severityName: item.severity_name || '',
      evidence: item.evidence || '',
      action: item.next_action || '',
      scope: `本店近${windowDays}天${asOf} · ${item.source || '系统记录'} · ${item.analysis_source || '规则统计'}`,
      tab: 'anomaly',
      score: base - index,
    })
  })

  const periods = Array.isArray(periodComparisons?.periods) ? periodComparisons.periods : []
  const period = periods.find((row) => row?.key === 'last_30_days')
    || periods.find((row) => row?.key === 'last_7_days')
    || periods[0]
    || null
  if (period) {
    const days = Number(period.days) || 0
    const currentLabel = period.label || (days > 1 ? `近${days}日` : '今日')
    const previousLabel = days > 1 ? `前${days}日` : '昨日'
    const scope = `本店历史对比 · ${period.current_start_date || ''} 至 ${period.current_end_date || ''} 对比 ${period.previous_start_date || ''} 至 ${period.previous_end_date || ''} · ${periodComparisons.source || '系统记录'}`
    const metrics = [
      {
        key: 'net-amount-down', metric: period.net_amount_cents, weight: 3,
        title: '净额下降',
        evidence: (m, pct) => `${currentLabel}净额 ${formatCents(m.current)}，${previousLabel} ${formatCents(m.previous)}，下降 ${pct}%。`,
        action: '逐日核对订单与退款记录，找出下降集中的日期，再决定是否调整活动。',
      },
      {
        key: 'order-count-down', metric: period.order_count, weight: 2,
        title: '订单量下降',
        evidence: (m, pct) => `${currentLabel} ${Number(m.current) || 0} 单，${previousLabel} ${Number(m.previous) || 0} 单，下降 ${pct}%。`,
        action: '核对扫码入口与营业状态，逐日看订单下降集中在哪些日期。',
      },
      {
        key: 'new-customers-down', metric: period.new_customers, weight: 1,
        title: '新顾客减少',
        evidence: (m, pct) => `${currentLabel}新顾客 ${Number(m.current) || 0} 人，${previousLabel} ${Number(m.previous) || 0} 人，下降 ${pct}%。`,
        action: '检查扫码牌与分享入口是否可用，并看老客复购是否同步下降。',
      },
    ]
    for (const { key, metric, weight, title, evidence, action } of metrics) {
      const percent = Number(metric?.change_percent)
      if (metric?.comparison_state !== 'comparable' || !Number.isFinite(percent) || percent > -10) continue
      const severity = percent <= -30 ? 'high' : 'medium'
      candidates.push({
        key: `period-${key}`,
        title,
        severity,
        severityName: severity === 'high' ? '需尽快处理' : '建议关注',
        evidence: evidence(metric, Math.abs(percent).toFixed(1)),
        action,
        scope,
        tab: 'daily',
        // Just below a same-severity anomaly: an operational backlog the
        // merchant can clear today outranks a period decline.
        score: OPS_HEALTH_SEVERITY_BASE[severity] - 10 + Math.min(Math.abs(percent), 40) / 10 + weight / 100,
      })
    }
  }

  candidates.sort((a, b) => b.score - a.score)
  const items = candidates.slice(0, 3).map(({ score, ...item }) => item)
  const total = candidates.length

  const hasAnomaly = Boolean(anomalyReview)
  const hasPeriod = Boolean(period)
  const periodHasTrade = hasPeriod && (
    Number(period.order_count?.current || 0) + Number(period.order_count?.previous || 0) > 0
    || Number(period.net_amount_cents?.current || 0) !== 0
    || Number(period.net_amount_cents?.previous || 0) !== 0
  )

  let state
  let conclusion
  if (total > 0) {
    state = 'problems'
    conclusion = total > items.length
      ? `发现 ${total} 项需关注，先处理前 ${items.length} 项。`
      : `发现 ${total} 项需关注。`
  } else if (!hasAnomaly && !hasPeriod) {
    state = 'unavailable'
    conclusion = '体检数据暂未加载。'
  } else if (hasAnomaly && hasPeriod && !periodHasTrade) {
    state = 'insufficient'
    conclusion = '本店数据还不够，暂不能下结论。先积累有效交易后再看。'
  } else if (!hasAnomaly || !hasPeriod) {
    state = 'partial'
    conclusion = '已加载部分未发现需优先处理的问题，另一部分数据未加载。'
  } else {
    state = 'clear'
    conclusion = '本店近30天未发现需优先处理的问题，继续日常核对即可。'
  }

  return {
    items,
    total,
    state,
    conclusion,
    scopeNote: '口径：只和本店历史对比。异常为近30天系统记录的规则统计；同环比为本店等长周期对比，交易按确认收款时间、退款按成功退款记录时间，净额=交易额-退款。未接入或未登记的数据不在内。',
  }
}
