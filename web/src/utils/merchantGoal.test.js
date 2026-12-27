import test from 'node:test'
import assert from 'node:assert/strict'
import { parseGoalYuanToCents, goalYuanText, validatedMonthlyGoal, goalProgressBarWidth } from './merchantGoal.js'

test('yuan input parses to integer cents without float drift', () => {
  assert.equal(parseGoalYuanToCents('5000'), 500000)
  assert.equal(parseGoalYuanToCents('5000.5'), 500050)
  assert.equal(parseGoalYuanToCents('0.01'), 1)
  assert.equal(parseGoalYuanToCents('0'), null)
  assert.equal(parseGoalYuanToCents('-5'), null)
  assert.equal(parseGoalYuanToCents('1.234'), null)
  assert.equal(parseGoalYuanToCents('abc'), null)
  assert.equal(goalYuanText(500050), '5000.50')
  assert.equal(goalYuanText(500000), '5000')
})

test('goal view validation never invents a goal or percent', () => {
  const noGoal = validatedMonthlyGoal({ goal: { month: '2026-12', has_goal: false, month_net_cents: 250000, month_order_count: 3, target_amount_cents: 999, progress_percent: 88 } })
  assert.equal(noGoal.target_amount_cents, null)
  assert.equal(noGoal.progress_percent, null)
  const goal = validatedMonthlyGoal({ goal: { month: '2026-12', has_goal: true, month_net_cents: 250000, month_order_count: 3, target_amount_cents: 500000, progress_percent: 50, remaining_cents: 250000 } })
  assert.equal(goal.progress_percent, 50)
  assert.equal(validatedMonthlyGoal({ goal: { month: '2026-12', has_goal: true, month_net_cents: 1, month_order_count: 1, target_amount_cents: 0, progress_percent: 0, remaining_cents: 0 } }), null)
  assert.equal(validatedMonthlyGoal(null), null)
  assert.equal(goalProgressBarWidth(150), 100)
  assert.equal(goalProgressBarWidth(-5), 0)
})
