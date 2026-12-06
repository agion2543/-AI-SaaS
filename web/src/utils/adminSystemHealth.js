// 超管系统健康页的纯展示格式化：只消费后端白名单字段，
// 不拼接密钥、DSN、文件名或个人信息。
export const formatHealthPercent = (value) => {
  const n = Number(value)
  if (!Number.isFinite(n)) return '—'
  return `${(n * 100).toFixed(2)}%`
}

export const formatHealthMs = (value) => {
  const n = Number(value)
  if (!Number.isFinite(n)) return '—'
  return `${n.toFixed(n >= 100 ? 0 : 1)} ms`
}

export const formatHealthBytes = (value) => {
  const n = Number(value)
  if (!Number.isFinite(n) || n <= 0) return '—'
  if (n < 1024) return `${n} B`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
  return `${(n / 1024 / 1024).toFixed(1)} MB`
}

export const formatHealthAge = (hours) => {
  const n = Number(hours)
  if (!Number.isFinite(n)) return '—'
  if (n < 1) return `${Math.max(0, Math.round(n * 60))} 分钟前`
  if (n < 48) return `${n.toFixed(1)} 小时前`
  return `${(n / 24).toFixed(1)} 天前`
}

export const formatHealthTime = (value) => {
  if (!value) return '—'
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? '—' : date.toLocaleString('zh-CN', { hour12: false })
}

export const healthStatusLabel = (status) => ({
  ready: '正常',
  available: '可用',
  passed: '通过',
  ok: '正常',
  failed: '失败',
  unavailable: '不可用',
  unknown: '未知'
}[status] || status || '未知')

export const healthStatusType = (status) => {
  if (['ready', 'available', 'passed', 'ok'].includes(status)) return 'success'
  if (status === 'failed') return 'danger'
  if (['unavailable', 'unknown'].includes(status)) return 'warning'
  return 'info'
}

export const severityLabel = (severity) => ({ high: '高', medium: '中', low: '低' }[severity] || severity || '—')
export const severityType = (severity) => ({ high: 'danger', medium: 'warning', low: 'info' }[severity] || 'info')

export const summarizeDataQuality = (report) => {
  const checks = Array.isArray(report?.checks) ? report.checks : []
  return {
    totalChecks: Number(report?.total_checks ?? checks.length) || 0,
    checksWithAnomalies: Number(report?.checks_with_anomalies ?? checks.filter(c => Number(c.count) > 0).length) || 0,
    totalAnomalies: Number(report?.total_anomalies ?? checks.reduce((sum, c) => sum + (Number(c.count) || 0), 0)) || 0,
    anomalousChecks: checks.filter(c => Number(c.count) > 0)
  }
}
