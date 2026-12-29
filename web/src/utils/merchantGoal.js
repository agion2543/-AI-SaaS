// Batch C monthly-goal helpers. Money stays in integer cents end to
// end; yuan text input is parsed without float multiplication drift.
export function parseGoalYuanToCents(text) {
  const raw = String(text ?? '').trim()
  if (!/^\d+(\.\d{1,2})?$/.test(raw)) return null
  const [yuan, frac = ''] = raw.split('.')
  const cents = Number(yuan) * 100 + Number(frac.padEnd(2, '0'))
  if (!Number.isSafeInteger(cents) || cents <= 0 || cents > 100000000000) return null
  return cents
}

export function goalYuanText(cents) {
  if (!Number.isInteger(cents) || cents <= 0) return ''
  const yuan = Math.trunc(cents / 100)
  const rest = cents % 100
  return rest ? `${yuan}.${String(rest).padStart(2, '0')}` : String(yuan)
}

// validatedMonthlyGoal accepts only the backend goal view shape; a
// malformed payload renders as unavailable instead of inventing a goal.
export function validatedMonthlyGoal(data) {
  const goal = data?.goal
  if (!goal || typeof goal !== 'object') return null
  if (typeof goal.month !== 'string' || !/^\d{4}-\d{2}$/.test(goal.month)) return null
  if (!Number.isInteger(goal.month_net_cents) || !Number.isInteger(goal.month_order_count) || goal.month_order_count < 0) return null
  if (goal.has_goal !== true) {
    return goal.has_goal === false ? { ...goal, target_amount_cents: null, progress_percent: null, remaining_cents: null } : null
  }
  if (!Number.isInteger(goal.target_amount_cents) || goal.target_amount_cents <= 0) return null
  if (typeof goal.progress_percent !== 'number' || !Number.isFinite(goal.progress_percent)) return null
  if (!Number.isInteger(goal.remaining_cents) || goal.remaining_cents < 0) return null
  return goal
}

export function goalProgressBarWidth(percent) {
  if (typeof percent !== 'number' || !Number.isFinite(percent)) return 0
  return Math.min(100, Math.max(0, percent))
}
