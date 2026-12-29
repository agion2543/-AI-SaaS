// Minimal task centre presentation over ai_suggestion_executions.
// Status machine mirrors the backend: pending -> adopted/ignored/rejected,
// adopted -> in_progress/completed, in_progress -> completed. Terminal
// states never reopen.
export const AI_TASK_STATUS_LABELS = {
  pending: '待处理',
  adopted: '已采纳待执行',
  in_progress: '进行中',
  completed: '已完成',
  executed: '已执行',
  ignored: '已忽略',
  rejected: '已拒绝',
}

// Three tabs by merchant meaning, backend statuses untouched:
// 待处理 = problem found / suggestion adopted but execution not started
// (pending, adopted); 进行中 = actually being worked on (in_progress);
// 已完成 = closed out (completed/executed/ignored/rejected).
export const AI_TASK_TABS = [
  { key: 'pending', label: '待处理', statuses: ['pending', 'adopted'] },
  { key: 'processing', label: '进行中', statuses: ['in_progress'] },
  { key: 'done', label: '已完成', statuses: ['completed', 'executed', 'ignored', 'rejected'] },
]

export const aiTaskTabKey = (status) =>
  AI_TASK_TABS.find((tab) => tab.statuses.includes(status))?.key || 'pending'

export const aiTaskInTab = (task, tabKey) => aiTaskTabKey(task?.status) === tabKey

export const aiTaskStatusLabel = (status) => AI_TASK_STATUS_LABELS[status] || '待处理'

export const aiTaskActions = (status) => {
  if (status === 'pending') {
    return [
      { status: 'adopted', label: '采纳', type: 'primary' },
      { status: 'ignored', label: '忽略', type: 'default' },
    ]
  }
  if (status === 'adopted') {
    return [
      { status: 'in_progress', label: '开始执行', type: 'primary' },
      { status: 'completed', label: '标记完成', type: 'default' },
    ]
  }
  if (status === 'in_progress') {
    return [{ status: 'completed', label: '标记完成', type: 'primary' }]
  }
  return []
}

export const aiTaskSourceLabel = (source) => {
  if (source === 'ai_chat') return 'AI 对话建议'
  if (source === 'task_manual') return '手动添加'
  return '经营建议'
}

// Title for saving an assistant answer as a task: first meaningful line,
// stripped of markdown markers, capped so the backend limit is respected.
export const aiTaskTitleFromAnswer = (answer) => {
  const line = String(answer || '')
    .split('\n')
    .map((item) => item.replace(/^[#>*\-\d.、\s]+/, '').replace(/[*_`]/g, '').trim())
    .find((item) => item.length >= 4) || '跟进 AI 建议'
  return line.length > 60 ? `${line.slice(0, 60)}…` : line
}

// Batch D deadline display. Overdue is a display fact only; the backend
// never auto-changes task status when a deadline passes.
export const aiTaskIsOpen = (status) => ['pending', 'adopted', 'in_progress'].includes(status)

export const aiTaskDueLabel = (task, now = new Date()) => {
  if (!task?.due_at) return ''
  const due = new Date(task.due_at)
  if (Number.isNaN(due.getTime())) return ''
  const text = String(task.due_at).replace('T', ' ').slice(5, 16)
  if (aiTaskIsOpen(task.status) && due.getTime() < now.getTime()) return `已过期 · 截止 ${text}`
  return `截止 ${text}`
}

export const aiTaskIsOverdue = (task, now = new Date()) => {
  if (!task?.due_at || !aiTaskIsOpen(task.status)) return false
  const due = new Date(task.due_at)
  return !Number.isNaN(due.getTime()) && due.getTime() < now.getTime()
}

// Bottom-tab badge for the boss task tab: unfinished task count only.
// Order alerts belong to the staff order tab, never the task badge.
export const aiTaskBadgeText = (unfinishedCount) => {
  const n = Number(unfinishedCount)
  if (!Number.isFinite(n) || n <= 0) return ''
  return n > 99 ? '99+' : String(Math.floor(n))
}
