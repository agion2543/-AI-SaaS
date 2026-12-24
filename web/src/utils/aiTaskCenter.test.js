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
