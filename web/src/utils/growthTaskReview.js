// Optional merchant-entered review facts. Empty fields remain unknown.
export function buildGrowthTaskReview(note, fields) {
  const lines = []
  const money = [
    ['cost', '实际活动投入'],
    ['revenue', '关联订单金额']
  ]
  for (const [key, label] of money) {
    const raw = String(fields[key] ?? '').trim()
    if (!raw) continue
    if (!/^\d{1,10}(\.\d{1,2})?$/.test(raw)) {
      return { error: label + '请填写非负金额，最多两位小数' }
    }
    lines.push(label + '：¥' + Number(raw).toFixed(2))
  }
  const counts = [
    ['orders', '关联订单数'],
    ['newCustomers', '有来源记录的新客数']
  ]
  for (const [key, label] of counts) {
    const raw = String(fields[key] ?? '').trim()
    if (!raw) continue
    if (!/^\d{1,9}$/.test(raw)) return { error: label + '请填写非负整数' }
    lines.push(label + '：' + Number(raw))
  }
  const source = String(fields.source ?? '').trim()
  if (source) lines.push('数据来源：' + source)
  const text = [String(note ?? '').trim(), lines.length ? '商家记录的活动数据\n' + lines.join('\n') : ''].filter(Boolean).join('\n\n')
  if (text.length > 1000) return { error: '完成说明和活动数据合计不能超过 1000 字' }
  return { text }
}

// Read the optional block written by buildGrowthTaskReview. Older free-text
// notes remain visible even when they have no recognized fields.
export function parseGrowthTaskReview(note) {
  const text = String(note ?? '').trim()
  const marker = '商家记录的活动数据'
  const index = text.lastIndexOf('\n\n' + marker + '\n')
  const startsWithMarker = text.startsWith(marker + '\n')
  if (index < 0 && !startsWithMarker) return { note: text, metrics: [] }
  const start = index >= 0 ? index + 2 : 0
  const lines = text.slice(start + marker.length + 1).split('\n')
  const labels = new Set(['实际活动投入', '关联订单金额', '关联订单数', '有来源记录的新客数', '数据来源'])
  const metrics = []
  for (const line of lines) {
    const separator = line.indexOf('：')
    if (separator < 0 || !labels.has(line.slice(0, separator)) || !line.slice(separator + 1)) {
      return { note: text, metrics: [] }
    }
    metrics.push({ label: line.slice(0, separator), value: line.slice(separator + 1) })
  }
  return { note: text.slice(0, start).trim(), metrics }
}

export function editGrowthTaskReview(note) {
  const parsed = parseGrowthTaskReview(note)
  const fields = { cost: '', revenue: '', orders: '', newCustomers: '', source: '' }
  const keys = {
    '实际活动投入': 'cost',
    '关联订单金额': 'revenue',
    '关联订单数': 'orders',
    '有来源记录的新客数': 'newCustomers',
    '数据来源': 'source',
  }
  for (const metric of parsed.metrics) {
    fields[keys[metric.label]] = metric.value.replace(/^¥/, '')
  }
  return { note: parsed.note, fields }
}
