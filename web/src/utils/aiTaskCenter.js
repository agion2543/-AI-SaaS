// Minimal task centre presentation over ai_suggestion_executions.
// Status machine mirrors the backend: pending -> adopted/ignored/rejected,
// adopted -> in_progress/completed, in_progress -> completed. Terminal
// states never reopen.
export const AI_TASK_STATUS_LABELS = {
  pending: '待处理',
  adopted: '已采纳',
  in_progress: '进行中',
  completed: '已完成',
  executed: '已执行',
  ignored: '已忽略',
  rejected: '已拒绝',
}

export const AI_TASK_FILTERS = [
  { key: '', label: '全部' },
  { key: 'pending', label: '待处理' },
  { key: 'adopted', label: '已采纳' },
  { key: 'in_progress', label: '进行中' },
  { key: 'completed', label: '已完成' },
  { key: 'ignored', label: '已忽略' },
]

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
