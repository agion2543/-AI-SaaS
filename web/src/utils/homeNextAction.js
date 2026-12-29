// Select one next step from confirmed home data. This does not call AI or
// infer sales growth. The caller supplies the most recently loaded task.
export function homeNextAction({ alertsConfirmed, alertTotal, alertText, taskStatus, openTask, metricsReady }) {
  if (!alertsConfirmed) {
    return { kind: 'orders', label: '先核对订单', reason: '订单提醒暂不可确认，请到订单页核对当前情况。', action: '查看订单' }
  }
  if (alertTotal > 0) {
    return { kind: 'orders', label: '处理待办订单', reason: alertText || `当前有 ${alertTotal} 项订单事项待处理。`, action: '去订单页' }
  }
  if (taskStatus === 'ready' && openTask?.title) {
    return { kind: 'tasks', label: '跟进经营任务', reason: openTask.title, action: '查看任务' }
  }
  if (!metricsReady) {
    return { kind: 'orders', label: '查看经营记录', reason: '今日经营数据暂不可用，可先核对订单记录。', action: '查看订单' }
  }
  return { kind: 'assistant', label: '分析下一步经营行动', reason: '当前无待处理订单，可结合已有记录查看商品和顾客分析。', action: '询问 AI 助手' }
}
