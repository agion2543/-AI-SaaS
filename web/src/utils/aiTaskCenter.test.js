import assert from 'node:assert/strict'
import test from 'node:test'
import { aiTaskActions, aiTaskSourceLabel, aiTaskStatusLabel, aiTaskTitleFromAnswer } from './aiTaskCenter.js'

test('task status labels and allowed actions mirror backend machine', () => {
  assert.equal(aiTaskStatusLabel('pending'), '待处理')
  assert.deepEqual(aiTaskActions('pending').map((a) => a.status), ['adopted', 'ignored'])
  assert.deepEqual(aiTaskActions('adopted').map((a) => a.status), ['in_progress', 'completed'])
  assert.deepEqual(aiTaskActions('in_progress').map((a) => a.status), ['completed'])
  assert.deepEqual(aiTaskActions('completed'), [])
  assert.deepEqual(aiTaskActions('ignored'), [])
})

test('task title from answer strips markdown and caps length', () => {
  assert.equal(aiTaskTitleFromAnswer('## 结论\n先核对待确认订单'), '先核对待确认订单')
  assert.equal(aiTaskTitleFromAnswer(''), '跟进 AI 建议')
  assert.ok(aiTaskTitleFromAnswer('长'.repeat(100)).length <= 61)
  assert.equal(aiTaskSourceLabel('ai_chat'), 'AI 对话建议')
  assert.equal(aiTaskSourceLabel('task_manual'), '手动添加')
})

import { aiTaskBadgeText, aiTaskDueLabel, aiTaskIsOverdue } from './aiTaskCenter.js'

test('task due label marks overdue only for open tasks', () => {
  const now = new Date('2026-12-27T12:00:00+08:00')
  assert.equal(aiTaskDueLabel({ status: 'pending', due_at: '2026-12-27T10:00:00+08:00' }, now), '已过期 · 截止 12-27 10:00')
  assert.equal(aiTaskDueLabel({ status: 'completed', due_at: '2026-12-27T10:00:00+08:00' }, now), '截止 12-27 10:00')
  assert.equal(aiTaskDueLabel({ status: 'pending', due_at: '2026-12-28T10:00:00+08:00' }, now), '截止 12-28 10:00')
  assert.equal(aiTaskDueLabel({ status: 'pending' }, now), '')
  assert.equal(aiTaskIsOverdue({ status: 'in_progress', due_at: '2026-12-27T10:00:00+08:00' }, now), true)
  assert.equal(aiTaskIsOverdue({ status: 'completed', due_at: '2026-12-27T10:00:00+08:00' }, now), false)
})

test('task badge text is unfinished count, capped', () => {
  assert.equal(aiTaskBadgeText(0), '')
  assert.equal(aiTaskBadgeText(3), '3')
  assert.equal(aiTaskBadgeText(150), '99+')
  assert.equal(aiTaskBadgeText(undefined), '')
})

import { AI_TASK_TABS, aiTaskInTab, aiTaskTabKey } from './aiTaskCenter.js'

test('three tabs follow merchant meaning: adopted-not-started is pending', () => {
  assert.deepEqual(AI_TASK_TABS.map((t) => t.label), ['待处理', '进行中', '已完成'])
  assert.equal(aiTaskTabKey('pending'), 'pending')
  assert.equal(aiTaskTabKey('adopted'), 'pending')
  assert.equal(aiTaskTabKey('in_progress'), 'processing')
  for (const s of ['completed', 'executed', 'ignored', 'rejected']) assert.equal(aiTaskTabKey(s), 'done')
  assert.equal(aiTaskInTab({ status: 'ignored' }, 'done'), true)
  assert.equal(aiTaskInTab({ status: 'adopted' }, 'pending'), true)
  assert.equal(aiTaskInTab({ status: 'adopted' }, 'processing'), false)
})
