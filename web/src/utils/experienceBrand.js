// Brand colour helpers for the experience-share storefront. The merchant
// colour only themes the welcome area and primary buttons; it is darkened
// until white text keeps readable contrast, and invalid values fall back
// to the default deep blue.
export const DEFAULT_BRAND_COLOR = '#102b66'

// 预设色板（收紧品牌色范围）：均为深色，白字对比度达标，
// 顾客页欢迎区/主按钮与桌牌物料共用；自定义色仍经 safeBrandColor 加深。
export const BRAND_PRESETS = [
  { key: 'navy', label: '深蓝', value: '#0f2747' },
  { key: 'indigo', label: '靛蓝', value: '#3730a3' },
  { key: 'teal', label: '深青', value: '#0f766e' },
  { key: 'forest', label: '墨绿', value: '#14532d' },
  { key: 'burgundy', label: '酒红', value: '#7f1d1d' },
  { key: 'terracotta', label: '陶土', value: '#9a3412' },
  { key: 'plum', label: '紫棠', value: '#581c87' },
  { key: 'charcoal', label: '炭灰', value: '#1f2937' },
]

export function normalizeBrandColor(value) {
  const text = String(value || '').trim().toLowerCase()
  return /^#[0-9a-f]{6}$/.test(text) ? text : ''
}

function channels(hex) {
  return [1, 3, 5].map(i => parseInt(hex.slice(i, i + 2), 16))
}

export function relativeLuminance(hex) {
  const [r, g, b] = channels(hex).map(v => {
    const c = v / 255
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
  })
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}

export function contrastWithWhite(hex) {
  return 1.05 / (relativeLuminance(hex) + 0.05)
}

export function safeBrandColor(value) {
  let color = normalizeBrandColor(value)
  if (!color) return DEFAULT_BRAND_COLOR
  for (let i = 0; i < 12 && contrastWithWhite(color) < 4.5; i++) {
    color = '#' + channels(color).map(v => Math.round(v * 0.82).toString(16).padStart(2, '0')).join('')
  }
  return contrastWithWhite(color) >= 4.5 ? color : DEFAULT_BRAND_COLOR
}
