export function previousExperiencePeriod(start, end) {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(start || '') || !/^\d{4}-\d{2}-\d{2}$/.test(end || '')) return null
  const day = 86400000
  const first = Date.parse(start + 'T00:00:00Z')
  const last = Date.parse(end + 'T00:00:00Z')
  if (!Number.isFinite(first) || !Number.isFinite(last) || last < first) return null
  if (new Date(first).toISOString().slice(0, 10) !== start || new Date(last).toISOString().slice(0, 10) !== end) return null
  const length = Math.round((last - first) / day) + 1
  if (length > 366) return null
  const iso = time => new Date(time).toISOString().slice(0, 10)
  return { start: iso(first - length * day), end: iso(first - day) }
}

export function experienceEventCount(rows, type) {
  return (Array.isArray(rows) ? rows : []).filter(row => row.event_type === type)
    .reduce((sum, row) => sum + (Number.isFinite(Number(row.count)) ? Number(row.count) : 0), 0)
}

export function experienceCountChange(current, previous) {
  const delta = current - previous
  return delta === 0 ? '与前期持平' : `较前期${delta > 0 ? '增加' : '减少'} ${Math.abs(delta)} 次`
}
