// 入驻审核页展示标签：原始状态码不直接展示，未知码中文兜底。
const merchantReviewStatusLabels = {
  pending: '待处理',
  active: '已开通',
  paused: '已暂停',
  suspended: '已停用'
}

export function merchantReviewStatusLabel(status) {
  return merchantReviewStatusLabels[status] || '其他状态'
}
