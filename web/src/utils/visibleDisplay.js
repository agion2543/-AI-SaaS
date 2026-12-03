// Shared display helpers for merchant/customer-visible values. Keep raw API
// timestamps and zero badges out of the UI without changing business data.

const pad = (value) => String(value).padStart(2, '0')

function parseDisplayDate(value) {
  if (value === null || value === undefined || value === '') return null
  const text = String(value).trim()
  if (!text) return null

  // Date-only values are calendar dates, not instants. Parse them as local
  // dates so Asia/Shanghai browsers do not shift them to the previous day.
  const dateOnly = text.match(/^(\d{4})-(\d{2})-(\d{2})$/)
  if (dateOnly) {
    const date = new Date(Number(dateOnly[1]), Number(dateOnly[2]) - 1, Number(dateOnly[3]))
    return Number.isNaN(date.getTime()) ? null : date
  }

  const date = new Date(text)
  return Number.isNaN(date.getTime()) ? null : date
}

export function formatLocalDateTime(value, fallback = '-') {
  const date = parseDisplayDate(value)
  if (!date) return fallback
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`
}

export function formatLocalDate(value, fallback = '-') {
  const date = parseDisplayDate(value)
  if (!date) return fallback
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`
}

export function positiveBadgeValue(value) {
  const count = Number(value)
  return Number.isFinite(count) && count > 0 ? count : undefined
}
